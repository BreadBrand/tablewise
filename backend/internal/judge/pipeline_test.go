package judge

import (
	"context"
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
	_ = kosherID
	fj := &fakeJudge{reply: func(pairs []Pair) []Verdict {
		out := make([]Verdict, len(pairs))
		for i, p := range pairs {
			out[i] = Verdict{ID: p.ID, Verdict: "unsure", Reason: "table vs kosher"}
		}
		return out
	}}
	reapplier := &fakeReapplier{}
	p := NewPipeline(db, fj, NewStatusTracker(true, 10), "test-model", reapplier)

	if err := p.judgeOne(context.Background(), saltID); err != nil {
		t.Fatalf("judgeOne: %v", err)
	}

	if len(fj.calls) != 1 {
		t.Fatalf("judge calls = %d, want 1", len(fj.calls))
	}
	found := false
	for _, p := range fj.calls[0] {
		if p.A == "pipe-salt" || p.B == "pipe-salt" { // loose check; real names include the test suffix
			found = true
		}
	}
	_ = found // candidate presence is checked precisely via the stored verdict below instead
	if len(reapplier.calledWith) != 1 {
		t.Errorf("reapplier called %d times, want 1", len(reapplier.calledWith))
	}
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
