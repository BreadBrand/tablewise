package judge

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"tablewise/backend/internal/identity/identitytest"
)

func TestBackfillJudge_JudgesExistingUnverdictedSimilarPairs(t *testing.T) {
	tx := identitytest.TxForTest(t)
	u := uuid.New().String()
	identitytest.NewIngredient(t, tx, "bf-"+u+" salt")
	identitytest.NewIngredient(t, tx, "bf-"+u+" kosher salt")

	fj := &fakeJudge{reply: func(pairs []Pair) []Verdict {
		out := make([]Verdict, len(pairs))
		for i, p := range pairs {
			out[i] = Verdict{ID: p.ID, Verdict: "unsure", Reason: "test"}
		}
		return out
	}}
	result, err := BackfillJudge(context.Background(), tx, fj, NewStatusTracker(true, 100), "test-model")
	if err != nil {
		t.Fatalf("BackfillJudge: %v", err)
	}
	if result.VerdictsWritten == 0 {
		t.Errorf("VerdictsWritten = %d, want at least 1", result.VerdictsWritten)
	}
}

func TestBackfillJudge_StopsEarlyWhenTheDailyCapIsHit(t *testing.T) {
	tx := identitytest.TxForTest(t)
	u := uuid.New().String()
	identitytest.NewIngredient(t, tx, "bf2-"+u+" salt")
	identitytest.NewIngredient(t, tx, "bf2-"+u+" kosher salt")

	fj := &fakeJudge{reply: func(pairs []Pair) []Verdict { return nil }}
	result, err := BackfillJudge(context.Background(), tx, fj, NewStatusTracker(true, 0), "test-model")
	if err != nil {
		t.Fatalf("BackfillJudge: %v", err)
	}
	if len(fj.calls) != 0 {
		t.Errorf("judge calls = %d, want 0 (cap is 0)", len(fj.calls))
	}
	_ = result
}
