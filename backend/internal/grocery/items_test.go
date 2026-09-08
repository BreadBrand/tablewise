package grocery

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestSetItemChecked_PersistsCheckedState(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	ingredientID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	recipe := createTestRecipeWithIngredient(t, pool, userID, ingredientID, cupID, 1)
	addPlanSlot(t, pool, planID, recipe, 0, "breakfast", 1)
	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	updated, err := svc.SetItemChecked(context.Background(), userID, list.Items[0].ID, true)
	if err != nil {
		t.Fatalf("SetItemChecked returned error: %v", err)
	}
	if !updated.IsChecked {
		t.Error("IsChecked = false, want true")
	}

	reloaded, err := svc.GetForPlan(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("GetForPlan returned error: %v", err)
	}
	if !reloaded.Items[0].IsChecked {
		t.Error("checked state did not persist across reload")
	}
}

func TestSetItemChecked_ForbiddenForNonOwner(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userA)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	ingredientID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	recipe := createTestRecipeWithIngredient(t, pool, userA, ingredientID, cupID, 1)
	addPlanSlot(t, pool, planID, recipe, 0, "breakfast", 1)
	list, err := svc.Generate(context.Background(), userA, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	_, err = svc.SetItemChecked(context.Background(), userB, list.Items[0].ID, true)
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("SetItemChecked error = %v, want ErrForbidden", err)
	}
}

func TestAddManualItem_CreatesUncheckedManualItem(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	// Generate an empty-but-existing list first (AddManualItem needs a
	// grocery_lists row to attach to).
	if _, err := svc.Generate(context.Background(), userID, planID); err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	list, err := svc.GetForPlan(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("GetForPlan returned error: %v", err)
	}

	item, err := svc.AddManualItem(context.Background(), userID, list.ID, "Paper Towels", 2, "piece")
	if err != nil {
		t.Fatalf("AddManualItem returned error: %v", err)
	}
	if item.IngredientName != "Paper Towels" || item.Quantity != 2 || item.Unit != "piece" {
		t.Errorf("item = %+v, want Paper Towels/2/piece", item)
	}
	if item.IsChecked {
		t.Error("IsChecked = true, want false for a new item")
	}
	if !item.IsManual {
		t.Error("IsManual = false, want true")
	}
}

func TestAddManualItem_AllowsNoUnit(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	if _, err := svc.Generate(context.Background(), userID, planID); err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	list, _ := svc.GetForPlan(context.Background(), userID, planID)

	item, err := svc.AddManualItem(context.Background(), userID, list.ID, "Napkins", 1, "")
	if err != nil {
		t.Fatalf("AddManualItem returned error: %v", err)
	}
	if item.Unit != "" {
		t.Errorf("Unit = %q, want empty", item.Unit)
	}
}

func TestAddManualItem_MissingCustomNameReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	if _, err := svc.Generate(context.Background(), userID, planID); err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	list, _ := svc.GetForPlan(context.Background(), userID, planID)

	_, err := svc.AddManualItem(context.Background(), userID, list.ID, "", 1, "piece")
	if !errors.Is(err, ErrValidation) {
		t.Errorf("AddManualItem error = %v, want ErrValidation", err)
	}
}

func TestAddManualItem_UnknownUnitReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	if _, err := svc.Generate(context.Background(), userID, planID); err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	list, _ := svc.GetForPlan(context.Background(), userID, planID)

	_, err := svc.AddManualItem(context.Background(), userID, list.ID, "Something", 1, "smidgen-"+uuid.New().String())
	if !errors.Is(err, ErrValidation) {
		t.Errorf("AddManualItem error = %v, want ErrValidation", err)
	}
}

func TestRemoveItem_DeletesManualItem(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	if _, err := svc.Generate(context.Background(), userID, planID); err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	list, _ := svc.GetForPlan(context.Background(), userID, planID)
	item, err := svc.AddManualItem(context.Background(), userID, list.ID, "Napkins", 1, "")
	if err != nil {
		t.Fatalf("AddManualItem returned error: %v", err)
	}

	if err := svc.RemoveItem(context.Background(), userID, item.ID); err != nil {
		t.Fatalf("RemoveItem returned error: %v", err)
	}

	reloaded, err := svc.GetForPlan(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("GetForPlan returned error: %v", err)
	}
	for _, i := range reloaded.Items {
		if i.ID == item.ID {
			t.Error("item should have been removed")
		}
	}
}

func TestRemoveItem_ForbiddenForNonOwner(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userA)
	if _, err := svc.Generate(context.Background(), userA, planID); err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	list, _ := svc.GetForPlan(context.Background(), userA, planID)
	item, err := svc.AddManualItem(context.Background(), userA, list.ID, "Napkins", 1, "")
	if err != nil {
		t.Fatalf("AddManualItem returned error: %v", err)
	}

	err = svc.RemoveItem(context.Background(), userB, item.ID)
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("RemoveItem error = %v, want ErrForbidden", err)
	}
}
