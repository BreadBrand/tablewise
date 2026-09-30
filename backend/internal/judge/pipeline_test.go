package judge

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"tablewise/backend/internal/identity"
	"tablewise/backend/internal/identity/identitytest"
)

// fakeJudge lets tests script verdicts without a network call.
type fakeJudge struct {
	reply  func(pairs []Pair) []Verdict
	mu     sync.Mutex
	calls  [][]Pair
	called chan struct{}
}

func (f *fakeJudge) JudgePairs(ctx context.Context, pairs []Pair) ([]Verdict, error) {
	f.mu.Lock()
	f.calls = append(f.calls, pairs)
	f.mu.Unlock()
	if f.called != nil {
		select {
		case f.called <- struct{}{}:
		default:
		}
	}
	return f.reply(pairs), nil
}

func (f *fakeJudge) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

type fakeReapplier struct {
	calledWith [][]uuid.UUID
}

func (f *fakeReapplier) ReapplyVerdictsForIngredients(ctx context.Context, ids []uuid.UUID) error {
	f.calledWith = append(f.calledWith, ids)
	return nil
}

func newPipelineFixture(t *testing.T) (tx identity.DB, saltID, kosherID uuid.UUID) {
	t.Helper()
	realTx := identitytest.TxForTest(t)
	u := uuid.New().String()
	saltID = identitytest.NewIngredient(t, realTx, "pipe-"+u+" salt")
	kosherID = identitytest.NewIngredient(t, realTx, "pipe-"+u+" kosher salt")
	return realTx, saltID, kosherID
}

func TestPipeline_JudgeOne_StoresVerdictsAndReapplies(t *testing.T) {
	db, saltID, kosherID := newPipelineFixture(t)
	saltName, kosherName := ingredientNameOrFail(t, db, saltID), ingredientNameOrFail(t, db, kosherID)
	fj := &fakeJudge{reply: func(pairs []Pair) []Verdict {
		out := make([]Verdict, len(pairs))
		for i, p := range pairs {
			out[i] = Verdict{ID: p.ID, Verdict: "different", Reason: "table vs kosher"}
		}
		return out
	}}
	reapplier := &fakeReapplier{}
	p := NewPipeline(db, fj, NewStatusTracker(true, 10), "test-model", reapplier)

	if err := p.judgeOne(context.Background(), saltID); err != nil {
		t.Fatalf("judgeOne: %v", err)
	}

	if got := fj.callCount(); got != 1 {
		t.Fatalf("judge calls = %d, want 1", got)
	}
	var sentKosherPair bool
	for _, pair := range fj.calls[0] {
		if pair.A == saltName && pair.B == kosherName {
			sentKosherPair = true
		}
	}
	if !sentKosherPair {
		t.Errorf("pairs sent to the judge = %+v, want one asking about %q vs %q", fj.calls[0], saltName, kosherName)
	}

	lo, hi := identity.OrderedPair(saltID, kosherID)
	var verdict, source, reason, model string
	var promptVersion int
	rows, err := db.Query(context.Background(),
		`SELECT verdict, source, reason, model, prompt_version FROM ingredient_pair_verdicts WHERE ingredient_a_id = $1 AND ingredient_b_id = $2`, lo, hi)
	if err != nil {
		t.Fatalf("reading the stored verdict: %v", err)
	}
	if !rows.Next() {
		rows.Close()
		t.Fatal("no verdict row was stored for the salt / kosher salt pair")
	}
	if err := rows.Scan(&verdict, &source, &reason, &model, &promptVersion); err != nil {
		t.Fatalf("scanning: %v", err)
	}
	rows.Close()
	if verdict != "different" || source != "llm" || reason != "table vs kosher" || model != "test-model" || promptVersion != PromptVersion {
		t.Errorf("stored row = (%s, %s, %q, %s, v%d), want (different, llm, %q, test-model, v%d)",
			verdict, source, reason, model, promptVersion, "table vs kosher", PromptVersion)
	}

	if len(reapplier.calledWith) != 1 {
		t.Fatalf("reapplier called %d times, want 1", len(reapplier.calledWith))
	}
	got := map[uuid.UUID]bool{}
	for _, id := range reapplier.calledWith[0] {
		got[id] = true
	}
	if !got[saltID] || !got[kosherID] {
		t.Errorf("reapplied ids = %v, want both the new ingredient and the one it was compared with", reapplier.calledWith[0])
	}
}

func TestPipeline_JudgeOne_UnauthorizedReportsAndReturnsTheError(t *testing.T) {
	db, saltID, _ := newPipelineFixture(t)
	tracker := NewStatusTracker(true, 10)
	reapplier := &fakeReapplier{}
	p := NewPipeline(db, errJudge{ErrUnauthorized}, tracker, "test-model", reapplier)

	err := p.judgeOne(context.Background(), saltID)
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("judgeOne error = %v, want ErrUnauthorized", err)
	}
	if tracker.Status().Healthy {
		t.Error("tracker still reports healthy after the API key was rejected")
	}
	if len(reapplier.calledWith) != 0 {
		t.Errorf("reapplier ran %d time(s) after a failed judge call", len(reapplier.calledWith))
	}
}

func TestPipeline_JudgeOne_OtherJudgeErrorsLeaveTheTrackerHealthy(t *testing.T) {
	db, saltID, _ := newPipelineFixture(t)
	tracker := NewStatusTracker(true, 10)
	boom := errors.New("upstream 503")
	p := NewPipeline(db, errJudge{boom}, tracker, "test-model", &fakeReapplier{})

	if err := p.judgeOne(context.Background(), saltID); !errors.Is(err, boom) {
		t.Fatalf("judgeOne error = %v, want the judge's error", err)
	}
	if !tracker.Status().Healthy {
		t.Error("a transient judge error must not mark the key as rejected")
	}
}

func TestPipeline_JudgeOne_IgnoresVerdictsForPairsItDidNotAsk(t *testing.T) {
	db, saltID, _ := newPipelineFixture(t)
	fj := &fakeJudge{reply: func(pairs []Pair) []Verdict {
		return []Verdict{{ID: 9999, Verdict: "same", Reason: "made up"}}
	}}
	reapplier := &fakeReapplier{}
	p := NewPipeline(db, fj, NewStatusTracker(true, 10), "test-model", reapplier)

	if err := p.judgeOne(context.Background(), saltID); err != nil {
		t.Fatalf("judgeOne: %v", err)
	}
	if len(reapplier.calledWith) == 1 && len(reapplier.calledWith[0]) != 1 {
		t.Errorf("reapplied %v, want only the ingredient itself since no asked-for pair got a verdict", reapplier.calledWith[0])
	}
}

type errJudge struct{ err error }

func (e errJudge) JudgePairs(context.Context, []Pair) ([]Verdict, error) { return nil, e.err }

func ingredientNameOrFail(t *testing.T, db identity.DB, id uuid.UUID) string {
	t.Helper()
	name, err := ingredientName(context.Background(), db, id)
	if err != nil {
		t.Fatalf("ingredientName: %v", err)
	}
	return name
}

func TestPipeline_JudgeOne_NoCandidatesMakesNoCall(t *testing.T) {
	realTx := identitytest.TxForTest(t)
	u := uuid.New().String()
	lonely := identitytest.NewIngredient(t, realTx, "pipe-lonely-"+u+" xyzzyqux")
	fj := &fakeJudge{reply: func(pairs []Pair) []Verdict { return nil }}
	reapplier := &fakeReapplier{}
	p := NewPipeline(realTx, fj, NewStatusTracker(true, 10), "test-model", reapplier)

	if err := p.judgeOne(context.Background(), lonely); err != nil {
		t.Fatalf("judgeOne: %v", err)
	}
	if len(fj.calls) != 0 {
		t.Errorf("judge calls = %d, want 0 (no similar candidates)", len(fj.calls))
	}
	if len(reapplier.calledWith) != 0 {
		t.Errorf("reapplier called %d times, want 0", len(reapplier.calledWith))
	}
}

func TestPipeline_JudgeOne_RespectsTheDailyCap(t *testing.T) {
	db, saltID, _ := newPipelineFixture(t)
	fj := &fakeJudge{reply: func(pairs []Pair) []Verdict { return nil }}
	tracker := NewStatusTracker(true, 0) // cap already exhausted
	p := NewPipeline(db, fj, tracker, "test-model", &fakeReapplier{})

	if err := p.judgeOne(context.Background(), saltID); err != nil {
		t.Fatalf("judgeOne: %v", err)
	}
	if len(fj.calls) != 0 {
		t.Errorf("judge calls = %d, want 0 (daily cap is 0)", len(fj.calls))
	}
}

func TestPipeline_Enqueue_ProcessesThroughTheWorker(t *testing.T) {
	db, saltID, _ := newPipelineFixture(t)
	fj := &fakeJudge{reply: func(pairs []Pair) []Verdict { return nil }, called: make(chan struct{}, 1)}
	reapplier := &fakeReapplier{}
	p := NewPipeline(db, fj, NewStatusTracker(true, 10), "test-model", reapplier)

	ctx, cancel := context.WithCancel(context.Background())
	done := p.Start(ctx)
	// The worker shares the test's transaction, so it must have stopped before
	// cleanup rolls that transaction back.
	t.Cleanup(func() { cancel(); <-done })
	p.Enqueue([]uuid.UUID{saltID})

	select {
	case <-fj.called:
	case <-time.After(5 * time.Second):
		t.Fatal("the worker never called the judge for the enqueued batch")
	}
	if got := fj.callCount(); got != 1 {
		t.Errorf("judge calls = %d, want 1", got)
	}
}
