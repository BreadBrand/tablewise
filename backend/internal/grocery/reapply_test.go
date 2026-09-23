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

// TestReapplyVerdictsForIngredients_ASecondUnrelatedReapplyDoesNotDropAnEarlierMerge
// is the regression test for the reapplyOne fix: reapplyOne used to only run
// applyExistingMergeDecisions + applyVerdictMerges, skipping applyDiff.
// applyVerdictMerges wipes and rebuilds grocery_list_auto_merges from the
// list's *current* items every time it runs; since mergeItemsForIngredients
// deletes a folded ingredient's item row, a second reapply (triggered by an
// unrelated verdict on the same list) could no longer see the earlier fold's
// target and would drop its auto-merge record -- even though the ingredient
// was still folded in, just no longer visibly or undoably so.
func TestReapplyVerdictsForIngredients_ASecondUnrelatedReapplyDoesNotDropAnEarlierMerge(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "eggs", 1)
	b := f.planned(t, "large eggs", 1)
	c := f.planned(t, "onion", 1)
	d := f.planned(t, "red onion", 1)
	f.generate(t)

	f.verdict(t, a, b, "same", "llm")
	if err := f.svc.ReapplyVerdictsForIngredients(context.Background(), []uuid.UUID{a, b}); err != nil {
		t.Fatalf("ReapplyVerdictsForIngredients (a, b): %v", err)
	}

	list, err := f.svc.GetForPlan(context.Background(), f.userID, f.planID)
	if err != nil {
		t.Fatalf("GetForPlan: %v", err)
	}
	if len(list.AutoMerges) != 1 {
		t.Fatalf("setup: AutoMerges = %+v, want 1 after the first verdict", list.AutoMerges)
	}
	first := list.AutoMerges[0]

	// A second, unrelated verdict on the same list must not disturb the
	// first merge's visibility or undoability.
	f.verdict(t, c, d, "same", "llm")
	if err := f.svc.ReapplyVerdictsForIngredients(context.Background(), []uuid.UUID{c, d}); err != nil {
		t.Fatalf("ReapplyVerdictsForIngredients (c, d): %v", err)
	}

	list, err = f.svc.GetForPlan(context.Background(), f.userID, f.planID)
	if err != nil {
		t.Fatalf("GetForPlan after second reapply: %v", err)
	}
	if len(list.AutoMerges) != 2 {
		t.Fatalf("AutoMerges = %+v, want 2 (both merges still present)", list.AutoMerges)
	}
	found := false
	for _, m := range list.AutoMerges {
		if m.FoldedIngredientID == first.FoldedIngredientID {
			found = true
			if m.KeptName != first.KeptName {
				t.Errorf("first merge's kept name changed: got %q, want %q", m.KeptName, first.KeptName)
			}
		}
	}
	if !found {
		t.Fatalf("AutoMerges = %+v, want the first merge (folded %s) still present", list.AutoMerges, first.FoldedIngredientID)
	}

	if _, err := f.svc.UndoAutoMerge(context.Background(), f.userID, list.ID, first.FoldedIngredientID); err != nil {
		t.Errorf("UndoAutoMerge on the first merge after a second, unrelated reapply: %v", err)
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
