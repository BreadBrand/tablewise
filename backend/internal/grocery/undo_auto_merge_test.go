package grocery

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestUndoAutoMerge_SplitsTheListAndSticksForEveryHouseholdMember(t *testing.T) {
	f := newVerdictFixture(t)
	partner := createTestUser(t, f.pool)
	joinHousehold(t, f.pool, f.userID, partner)
	a := f.planned(t, "eggs", 1)
	b := f.planned(t, "large eggs", 1)
	f.verdict(t, a, b, "same", "rules")
	merged := f.generate(t)
	if len(merged.AutoMerges) != 1 {
		t.Fatal("setup: expected one automatic merge")
	}

	undone, err := f.svc.UndoAutoMerge(context.Background(), f.userID, merged.ID, b)
	if err != nil {
		t.Fatalf("UndoAutoMerge: %v", err)
	}
	if len(undone.Items) != 2 || len(undone.AutoMerges) != 0 {
		t.Errorf("items = %v, AutoMerges = %+v, want the two lines back and nothing combined", names(undone.Items), undone.AutoMerges)
	}

	// It sticks: regenerating as either member keeps the lines apart.
	for _, who := range []uuid.UUID{f.userID, partner} {
		list, err := f.svc.Generate(context.Background(), who, f.planID)
		if err != nil {
			t.Fatalf("Generate as %v: %v", who, err)
		}
		if len(list.Items) != 2 || len(list.AutoMerges) != 0 {
			t.Errorf("regenerated as %v: items = %v, AutoMerges = %+v, want 2 lines", who, names(list.Items), list.AutoMerges)
		}
	}
}

func TestUndoAutoMerge_UnknownFoldedIngredientIsNotFound(t *testing.T) {
	f := newVerdictFixture(t)
	f.planned(t, "eggs", 1)
	list := f.generate(t)

	_, err := f.svc.UndoAutoMerge(context.Background(), f.userID, list.ID, uuid.New())
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestUndoAutoMerge_ForbiddenForSomeoneOutsideTheHousehold(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "eggs", 1)
	b := f.planned(t, "large eggs", 1)
	f.verdict(t, a, b, "same", "rules")
	list := f.generate(t)
	outsider := createTestUser(t, f.pool)

	_, err := f.svc.UndoAutoMerge(context.Background(), outsider, list.ID, b)
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("err = %v, want ErrForbidden", err)
	}
}
