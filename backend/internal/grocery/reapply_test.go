package grocery

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestReapplyVerdictsForIngredients_MergesAnAlreadyGeneratedList(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "eggs", 1)
	b := f.planned(t, "large eggs", 1)
	list := f.generate(t)
	if len(list.AutoMerges) != 0 {
		t.Fatal("setup: expected no automatic merge before a verdict exists")
	}

	f.verdict(t, a, b, "same", "llm")
	if err := f.svc.ReapplyVerdictsForIngredients(context.Background(), []uuid.UUID{a, b}); err != nil {
		t.Fatalf("ReapplyVerdictsForIngredients: %v", err)
	}

	updated, err := f.svc.GetForPlan(context.Background(), f.userID, f.planID)
	if err != nil {
		t.Fatalf("GetForPlan: %v", err)
	}
	if len(updated.AutoMerges) != 1 {
		t.Errorf("AutoMerges = %+v, want one merge after the late verdict was applied", updated.AutoMerges)
	}
}

func TestReapplyVerdictsForIngredients_IgnoresListsThatDoNotHaveTheIngredients(t *testing.T) {
	f := newVerdictFixture(t)
	f.planned(t, "eggs", 1)
	f.generate(t)

	// Neither of these ids is on any list -- this must be a no-op, not an error.
	if err := f.svc.ReapplyVerdictsForIngredients(context.Background(), []uuid.UUID{uuid.New(), uuid.New()}); err != nil {
		t.Errorf("ReapplyVerdictsForIngredients with unrelated ids: %v", err)
	}
}
