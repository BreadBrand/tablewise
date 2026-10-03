package grocery

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestGenerate_ExactUnitMatchSumsAcrossRecipes(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	flourID := createTestIngredient(t, pool, "flour-"+uuid.New().String())

	recipeA := createTestRecipeWithIngredient(t, pool, userID, flourID, cupID, 2)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, flourID, cupID, 1)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	if len(list.Items) != 1 {
		t.Fatalf("Items = %+v, want 1 line", list.Items)
	}
	if list.Items[0].Quantity != 3 || list.Items[0].Unit != "cup" {
		t.Errorf("item = %+v, want 3 cup", list.Items[0])
	}
}

func TestGenerate_AppliesServingsMultiplier(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	ingredientID := createTestIngredient(t, pool, "flour-"+uuid.New().String())

	recipe := createTestRecipeWithIngredient(t, pool, userID, ingredientID, cupID, 2)
	addPlanSlot(t, pool, planID, recipe, 0, "breakfast", 1.5)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	if len(list.Items) != 1 || list.Items[0].Quantity != 3 {
		t.Fatalf("Items = %+v, want quantity 3 (2 * 1.5)", list.Items)
	}
}

func TestGenerate_CrossTypeMergesViaDensity_DefaultsToVolume(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	gramID := ensureUnit(t, pool, "gram", "g", "weight", 1)
	ensureUnit(t, pool, "milliliter", "ml", "volume", 1)
	ingredientID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	setIngredientDensity(t, pool, ingredientID, 0.5072)

	recipeA := createTestRecipeWithIngredient(t, pool, userID, ingredientID, cupID, 2)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, ingredientID, gramID, 100)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	if len(list.Items) != 1 {
		t.Fatalf("Items = %+v, want 1 merged line (density available)", list.Items)
	}
	if list.Items[0].Unit != "cup" {
		t.Errorf("Unit = %q, want cup (the recipe's own volume unit; no preferred unit was set)", list.Items[0].Unit)
	}
	wantCups := 2 + 100/0.5072/236.588
	if diff := list.Items[0].Quantity - wantCups; diff > 0.001 || diff < -0.001 {
		t.Errorf("Quantity = %v, want ~%v cups", list.Items[0].Quantity, wantCups)
	}
}

func TestGenerate_NoDensityKeepsSeparateLines(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	gramID := ensureUnit(t, pool, "gram", "g", "weight", 1)
	ingredientID := createTestIngredient(t, pool, "milk-"+uuid.New().String())

	recipeA := createTestRecipeWithIngredient(t, pool, userID, ingredientID, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, ingredientID, gramID, 50)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	if len(list.Items) != 2 {
		t.Fatalf("Items = %+v, want 2 separate lines (no density)", list.Items)
	}
}

func TestGenerate_DifferentCountUnitsPersistAsSeparateItemsAcrossRegenerate(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	sliceID := ensureUnit(t, pool, "slice", "slice", "count", 1)
	pieceID := ensureUnit(t, pool, "piece", "piece", "count", 1)
	ingredientID := createTestIngredient(t, pool, "bread-"+uuid.New().String())

	recipeA := createTestRecipeWithIngredient(t, pool, userID, ingredientID, sliceID, 2)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, ingredientID, pieceID, 1)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	if len(list.Items) != 2 {
		t.Fatalf("Items = %+v, want 2 separate lines (slice and piece aren't interconvertible)", list.Items)
	}

	checked, err := svc.SetItemChecked(context.Background(), userID, list.Items[0].ID, true)
	if err != nil {
		t.Fatalf("SetItemChecked returned error: %v", err)
	}

	regenerated, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate (regenerate) returned error: %v", err)
	}
	if len(regenerated.Items) != 2 {
		t.Fatalf("Items after regenerate = %+v, want still 2 separate lines", regenerated.Items)
	}

	var stillChecked *Item
	for i := range regenerated.Items {
		if regenerated.Items[i].ID == checked.ID {
			stillChecked = &regenerated.Items[i]
		}
	}
	if stillChecked == nil {
		t.Fatalf("checked-off item %v no longer present after regenerate: %+v", checked.ID, regenerated.Items)
	}
	if !stillChecked.IsChecked || stillChecked.Quantity != checked.Quantity || stillChecked.Unit != checked.Unit {
		t.Errorf("checked-off item after regenerate = %+v, want unchanged from %+v", stillChecked, checked)
	}
}

func TestGenerate_ForbiddenForNonOwner(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userA)

	_, err := svc.Generate(context.Background(), userB, planID)
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("Generate() error = %v, want ErrForbidden", err)
	}
}

func TestGetForPlan_ReturnsNotFoundBeforeFirstGenerate(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)

	_, err := svc.GetForPlan(context.Background(), userID, planID)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetForPlan() error = %v, want ErrNotFound", err)
	}
}

func TestGetForPlan_ReturnsGeneratedList(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	ingredientID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	recipe := createTestRecipeWithIngredient(t, pool, userID, ingredientID, cupID, 1)
	addPlanSlot(t, pool, planID, recipe, 0, "breakfast", 1)

	generated, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	fetched, err := svc.GetForPlan(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("GetForPlan returned error: %v", err)
	}
	if fetched.ID != generated.ID {
		t.Errorf("GetForPlan().ID = %v, want %v", fetched.ID, generated.ID)
	}
}

func TestDeleteList_RemovesListAndItsItems(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	ingredientID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	recipe := createTestRecipeWithIngredient(t, pool, userID, ingredientID, cupID, 1)
	addPlanSlot(t, pool, planID, recipe, 0, "breakfast", 1)

	generated, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	if err := svc.DeleteList(context.Background(), userID, generated.ID); err != nil {
		t.Fatalf("DeleteList returned error: %v", err)
	}

	if _, err := svc.GetForPlan(context.Background(), userID, planID); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetForPlan after delete: err = %v, want ErrNotFound", err)
	}

	var itemCount int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM grocery_list_items WHERE grocery_list_id = $1`, generated.ID).Scan(&itemCount); err != nil {
		t.Fatalf("counting leftover items: %v", err)
	}
	if itemCount != 0 {
		t.Errorf("leftover grocery_list_items = %d, want 0 (should cascade)", itemCount)
	}

	if _, err := svc.Generate(context.Background(), userID, planID); err != nil {
		t.Errorf("Generate after delete returned error: %v, want a fresh list to be created", err)
	}
}

func TestDeleteList_ForbiddenForNonOwner(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userA)

	generated, err := svc.Generate(context.Background(), userA, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	if err := svc.DeleteList(context.Background(), userB, generated.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("DeleteList() err = %v, want ErrForbidden", err)
	}
}

func TestDeleteList_NotFoundForUnknownList(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)

	if err := svc.DeleteList(context.Background(), userID, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteList() err = %v, want ErrNotFound", err)
	}
}

func TestRegenerate_ReflectsRecipeIngredientQuantityEditedAfterPlanning(t *testing.T) {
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
	if list.Items[0].Quantity != 1 {
		t.Fatalf("initial Quantity = %v, want 1", list.Items[0].Quantity)
	}

	if _, err := pool.Exec(context.Background(), `DELETE FROM recipe_ingredients WHERE recipe_id = $1`, recipe); err != nil {
		t.Fatalf("clearing recipe ingredients: %v", err)
	}
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO recipe_ingredients (recipe_id, ingredient_id, quantity, unit_id, display_order, raw_text)
		 SELECT $1, $2, $3, $4, 0, i.name FROM ingredients i WHERE i.id = $2`,
		recipe, ingredientID, 5.0, cupID,
	); err != nil {
		t.Fatalf("re-inserting edited recipe ingredient: %v", err)
	}

	regenerated, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate (regenerate) returned error: %v", err)
	}
	if len(regenerated.Items) != 1 {
		t.Fatalf("Items = %+v, want 1 (updated in place, not duplicated)", regenerated.Items)
	}
	if regenerated.Items[0].ID != list.Items[0].ID {
		t.Error("regenerate should update the existing row, not create a new one")
	}
	if regenerated.Items[0].Quantity != 5 {
		t.Errorf("Quantity = %v, want 5 to reflect the recipe edit", regenerated.Items[0].Quantity)
	}
}

func TestRegenerate_UpdatesQuantityInPlaceAndKeepsCheckedState(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	ingredientID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	recipe := createTestRecipeWithIngredient(t, pool, userID, ingredientID, cupID, 1)
	slotID := addPlanSlot(t, pool, planID, recipe, 0, "breakfast", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	if _, err := svc.SetItemChecked(context.Background(), userID, list.Items[0].ID, true); err != nil {
		t.Fatalf("SetItemChecked returned error: %v", err)
	}

	_, err = pool.Exec(context.Background(), `UPDATE plan_slots SET servings_multiplier = 3 WHERE id = $1`, slotID)
	if err != nil {
		t.Fatalf("bumping servings multiplier: %v", err)
	}

	regenerated, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate (regenerate) returned error: %v", err)
	}

	if len(regenerated.Items) != 1 {
		t.Fatalf("Items = %+v, want 1 (updated in place, not duplicated)", regenerated.Items)
	}
	if regenerated.Items[0].ID != list.Items[0].ID {
		t.Error("regenerate should update the existing row, not create a new one")
	}
	if regenerated.Items[0].Quantity != 3 {
		t.Errorf("Quantity = %v, want 3", regenerated.Items[0].Quantity)
	}
	if !regenerated.Items[0].IsChecked {
		t.Error("a quantity change should not un-check an already-checked item")
	}
}

func TestRegenerate_FlagsQuantityChangeOnCheckedItemWithoutUnchecking(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	ingredientID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	recipe := createTestRecipeWithIngredient(t, pool, userID, ingredientID, cupID, 1)
	slotID := addPlanSlot(t, pool, planID, recipe, 0, "breakfast", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	if list.Items[0].QuantityUpdatedSinceChecked {
		t.Fatal("a freshly generated item should not start flagged")
	}
	checked, err := svc.SetItemChecked(context.Background(), userID, list.Items[0].ID, true)
	if err != nil {
		t.Fatalf("SetItemChecked returned error: %v", err)
	}
	if checked.QuantityUpdatedSinceChecked {
		t.Fatal("checking an item should not flag it")
	}

	if _, err := pool.Exec(context.Background(), `UPDATE plan_slots SET servings_multiplier = 3 WHERE id = $1`, slotID); err != nil {
		t.Fatalf("bumping servings multiplier: %v", err)
	}

	regenerated, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate (regenerate) returned error: %v", err)
	}
	if !regenerated.Items[0].IsChecked {
		t.Error("quantity change should still not un-check the item")
	}
	if !regenerated.Items[0].QuantityUpdatedSinceChecked {
		t.Error("a quantity change on a checked item should set QuantityUpdatedSinceChecked")
	}

	acknowledged, err := svc.SetItemChecked(context.Background(), userID, regenerated.Items[0].ID, true)
	if err != nil {
		t.Fatalf("SetItemChecked (re-check) returned error: %v", err)
	}
	if acknowledged.QuantityUpdatedSinceChecked {
		t.Error("re-checking the item should clear QuantityUpdatedSinceChecked")
	}
}

func TestRegenerate_DeletesNoLongerNeededUncheckedItem(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	ingredientID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	recipe := createTestRecipeWithIngredient(t, pool, userID, ingredientID, cupID, 1)
	slotID := addPlanSlot(t, pool, planID, recipe, 0, "breakfast", 1)

	if _, err := svc.Generate(context.Background(), userID, planID); err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	if _, err := pool.Exec(context.Background(), `DELETE FROM plan_slots WHERE id = $1`, slotID); err != nil {
		t.Fatalf("removing plan slot: %v", err)
	}

	regenerated, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate (regenerate) returned error: %v", err)
	}
	if len(regenerated.Items) != 0 {
		t.Errorf("Items = %+v, want empty (unchecked and no longer needed)", regenerated.Items)
	}
}

func TestRegenerate_DetachesNoLongerNeededCheckedItemInsteadOfDeleting(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	ingredientID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	recipe := createTestRecipeWithIngredient(t, pool, userID, ingredientID, cupID, 1)
	slotID := addPlanSlot(t, pool, planID, recipe, 0, "breakfast", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	if _, err := svc.SetItemChecked(context.Background(), userID, list.Items[0].ID, true); err != nil {
		t.Fatalf("SetItemChecked returned error: %v", err)
	}

	if _, err := pool.Exec(context.Background(), `DELETE FROM plan_slots WHERE id = $1`, slotID); err != nil {
		t.Fatalf("removing plan slot: %v", err)
	}

	regenerated, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate (regenerate) returned error: %v", err)
	}
	if len(regenerated.Items) != 1 {
		t.Fatalf("Items = %+v, want the checked item to survive (detached)", regenerated.Items)
	}
	if !regenerated.Items[0].IsManual {
		t.Error("no-longer-needed checked item should become is_manual = true, not stay plan-derived")
	}
	if !regenerated.Items[0].IsChecked {
		t.Error("detaching should not change checked state")
	}
}

func TestRegenerate_InsertsNewlyNeededIngredient(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	flourID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	oatsID := createTestIngredient(t, pool, "oats-"+uuid.New().String())

	recipeFlour := createTestRecipeWithIngredient(t, pool, userID, flourID, cupID, 1)
	addPlanSlot(t, pool, planID, recipeFlour, 0, "breakfast", 1)
	if _, err := svc.Generate(context.Background(), userID, planID); err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	recipeOats := createTestRecipeWithIngredient(t, pool, userID, oatsID, cupID, 1)
	addPlanSlot(t, pool, planID, recipeOats, 1, "lunch", 1)

	regenerated, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate (regenerate) returned error: %v", err)
	}
	if len(regenerated.Items) != 2 {
		t.Fatalf("Items = %+v, want 2 (flour still needed, oats newly needed)", regenerated.Items)
	}
}

func TestRegenerate_NeverTouchesManualItems(t *testing.T) {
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
	manual, err := svc.AddManualItem(context.Background(), userID, list.ID, "Paper Towels", 1, "")
	if err != nil {
		t.Fatalf("AddManualItem returned error: %v", err)
	}

	regenerated, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate (regenerate) returned error: %v", err)
	}

	found := false
	for _, item := range regenerated.Items {
		if item.ID == manual.ID {
			found = true
		}
	}
	if !found {
		t.Error("manual item should survive regeneration untouched")
	}
}

func TestGenerate_LeftoverSlotContributesNoIngredients(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	ingredientID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	recipe := createTestRecipeWithIngredient(t, pool, userID, ingredientID, cupID, 2)
	slotID := addPlanSlot(t, pool, planID, recipe, 0, "dinner", 1)
	if _, err := pool.Exec(context.Background(), `UPDATE plan_slots SET is_leftover = true WHERE id = $1`, slotID); err != nil {
		t.Fatalf("marking slot as leftover: %v", err)
	}

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	if len(list.Items) != 0 {
		t.Errorf("Items = %+v, want 0 -- a leftovers slot must not contribute ingredients", list.Items)
	}
}

func TestGenerate_LeftoverSlotDoesNotDoubleCountAlongsideNormalSlotForSameRecipe(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	ingredientID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	recipe := createTestRecipeWithIngredient(t, pool, userID, ingredientID, cupID, 2)

	addPlanSlot(t, pool, planID, recipe, 1, "dinner", 1)
	leftoverSlotID := addPlanSlot(t, pool, planID, recipe, 4, "dinner", 1)
	if _, err := pool.Exec(context.Background(), `UPDATE plan_slots SET is_leftover = true WHERE id = $1`, leftoverSlotID); err != nil {
		t.Fatalf("marking slot as leftover: %v", err)
	}

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	if len(list.Items) != 1 {
		t.Fatalf("Items = %+v, want exactly 1 -- the normal slot's ingredient, once", list.Items)
	}
	if got := list.Items[0].Quantity; got != 2 {
		t.Errorf("Quantity = %v, want 2 -- only the normal slot should contribute, the leftover slot must not double it to 4", got)
	}
}

func TestGenerate_RegenerateOnlyWritesLinesThatChanged(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	flourID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	sugarID := createTestIngredient(t, pool, "sugar-"+uuid.New().String())

	flourRecipe := createTestRecipeWithIngredient(t, pool, userID, flourID, cupID, 2)
	sugarRecipe := createTestRecipeWithIngredient(t, pool, userID, sugarID, cupID, 1)
	addPlanSlot(t, pool, planID, flourRecipe, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, sugarRecipe, 1, "lunch", 1)

	if _, err := svc.Generate(context.Background(), userID, planID); err != nil {
		t.Fatalf("first Generate: %v", err)
	}
	xminFlour, xminSugar := itemXmin(t, pool, flourID), itemXmin(t, pool, sugarID)

	if _, err := pool.Exec(context.Background(), `UPDATE recipe_ingredients SET quantity = 3 WHERE recipe_id = $1`, sugarRecipe); err != nil {
		t.Fatalf("changing the sugar quantity: %v", err)
	}
	if _, err := svc.Generate(context.Background(), userID, planID); err != nil {
		t.Fatalf("second Generate: %v", err)
	}

	if got := itemXmin(t, pool, flourID); got != xminFlour {
		t.Errorf("the unchanged flour line was rewritten (xmin %s -> %s)", xminFlour, got)
	}
	if got := itemXmin(t, pool, sugarID); got == xminSugar {
		t.Error("the changed sugar line was not rewritten")
	}
	var quantity float64
	if err := pool.QueryRow(context.Background(), `SELECT quantity FROM grocery_list_items WHERE ingredient_id = $1`, sugarID).Scan(&quantity); err != nil {
		t.Fatalf("reading sugar quantity: %v", err)
	}
	if quantity != 3 {
		t.Errorf("sugar quantity = %v, want 3", quantity)
	}
}

func itemXmin(t *testing.T, pool *pgxpool.Pool, ingredientID uuid.UUID) string {
	t.Helper()
	var xmin string
	if err := pool.QueryRow(context.Background(),
		`SELECT xmin::text FROM grocery_list_items WHERE ingredient_id = $1`, ingredientID).Scan(&xmin); err != nil {
		t.Fatalf("reading xmin for ingredient %v: %v", ingredientID, err)
	}
	return xmin
}

func TestGenerate_WorksFromAListWeekWhoseSlotsHaveNoDayOrMeal(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	if _, err := pool.Exec(context.Background(), `UPDATE weekly_plans SET mode = 'list' WHERE id = $1`, planID); err != nil {
		t.Fatalf("setting list mode: %v", err)
	}
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	flourID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	recipeA := createTestRecipeWithIngredient(t, pool, userID, flourID, cupID, 2)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, flourID, cupID, 1)
	for i, recipeID := range []uuid.UUID{recipeA, recipeB} {
		if _, err := pool.Exec(context.Background(),
			`INSERT INTO plan_slots (weekly_plan_id, day_of_week, meal_type, slot_order, recipe_id, servings_multiplier)
			 VALUES ($1, NULL, NULL, $2, $3, 1)`,
			planID, i, recipeID,
		); err != nil {
			t.Fatalf("inserting list slot: %v", err)
		}
	}

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	if len(list.Items) != 1 || list.Items[0].Quantity != 3 || list.Items[0].Unit != "cup" {
		t.Errorf("Items = %+v, want one line of 3 cup", list.Items)
	}
}
