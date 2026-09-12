package grocery

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestListUnitConflicts_FlagsIngredientSplitAcrossVolumeAndWeight(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	gramID := ensureUnit(t, pool, "gram", "g", "weight", 1)

	milk := createTestIngredient(t, pool, "milk "+uuid.New().String())
	recipeA := createTestRecipeWithIngredient(t, pool, userID, milk, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, milk, gramID, 50)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	conflicts, err := svc.ListUnitConflicts(context.Background(), userID, list.ID)
	if err != nil {
		t.Fatalf("ListUnitConflicts returned error: %v", err)
	}
	if len(conflicts) != 1 || conflicts[0].IngredientID != milk {
		t.Fatalf("conflicts = %+v, want one conflict for milk (%v)", conflicts, milk)
	}
}

func TestListUnitConflicts_NoneWhenDensityAlreadyMerges(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	gramID := ensureUnit(t, pool, "gram", "g", "weight", 1)

	flour := createTestIngredient(t, pool, "flour "+uuid.New().String())
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO ingredient_densities (ingredient_id, grams_per_milliliter) VALUES ($1, $2)`,
		flour, 0.5,
	); err != nil {
		t.Fatalf("seeding density: %v", err)
	}
	recipeA := createTestRecipeWithIngredient(t, pool, userID, flour, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, flour, gramID, 50)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	conflicts, err := svc.ListUnitConflicts(context.Background(), userID, list.ID)
	if err != nil {
		t.Fatalf("ListUnitConflicts returned error: %v", err)
	}
	if len(conflicts) != 0 {
		t.Errorf("conflicts = %+v, want none (density already merges these)", conflicts)
	}
}

func TestResolveUnitConflict_StoresDensityAndRecombinesTargetingPreferredUnit(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	gramID := ensureUnit(t, pool, "gram", "g", "weight", 1)
	ensureUnit(t, pool, "kilogram", "kg", "weight", 1000)

	milk := createTestIngredient(t, pool, "milk "+uuid.New().String())
	recipeA := createTestRecipeWithIngredient(t, pool, userID, milk, cupID, 2)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, milk, gramID, 100)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	// "1 cup weighs 240 grams" -> density = 240 / 236.588 g/mL
	if err := svc.ResolveUnitConflict(context.Background(), userID, list.ID, milk, "cup", 240, "kilogram"); err != nil {
		t.Fatalf("ResolveUnitConflict returned error: %v", err)
	}

	reloaded, err := svc.GetForPlan(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("GetForPlan returned error: %v", err)
	}
	if len(reloaded.Items) != 1 {
		t.Fatalf("Items = %+v, want 1 combined line", reloaded.Items)
	}
	if reloaded.Items[0].Unit != "kilogram" {
		t.Errorf("Unit = %q, want kilogram (the chosen preferred unit)", reloaded.Items[0].Unit)
	}
	wantGrams := 100 + 2*236.588*(240.0/236.588)
	wantKg := wantGrams / 1000
	if diff := reloaded.Items[0].Quantity - wantKg; diff > 0.0001 || diff < -0.0001 {
		t.Errorf("Quantity = %v, want ~%v", reloaded.Items[0].Quantity, wantKg)
	}

	var storedDensity float64
	if err := pool.QueryRow(context.Background(),
		`SELECT grams_per_milliliter FROM ingredient_densities WHERE ingredient_id = $1`, milk,
	).Scan(&storedDensity); err != nil {
		t.Fatalf("querying stored density: %v", err)
	}
	wantDensity := 240.0 / 236.588
	if diff := storedDensity - wantDensity; diff > 0.0001 || diff < -0.0001 {
		t.Errorf("stored density = %v, want ~%v", storedDensity, wantDensity)
	}

	conflicts, err := svc.ListUnitConflicts(context.Background(), userID, list.ID)
	if err != nil {
		t.Fatalf("ListUnitConflicts returned error: %v", err)
	}
	if len(conflicts) != 0 {
		t.Errorf("conflicts = %+v, want none after resolution", conflicts)
	}
}

func TestResolveUnitConflict_AppliesSilentlyOnFutureGenerate(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	gramID := ensureUnit(t, pool, "gram", "g", "weight", 1)

	milk := createTestIngredient(t, pool, "milk "+uuid.New().String())
	recipeA := createTestRecipeWithIngredient(t, pool, userID, milk, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, milk, gramID, 50)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	if err := svc.ResolveUnitConflict(context.Background(), userID, list.ID, milk, "cup", 240, "gram"); err != nil {
		t.Fatalf("ResolveUnitConflict returned error: %v", err)
	}

	planID2 := createTestWeekOn(t, pool, userID, "2026-09-13")
	recipeA2 := createTestRecipeWithIngredient(t, pool, userID, milk, cupID, 1)
	recipeB2 := createTestRecipeWithIngredient(t, pool, userID, milk, gramID, 50)
	addPlanSlot(t, pool, planID2, recipeA2, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID2, recipeB2, 1, "lunch", 1)

	list2, err := svc.Generate(context.Background(), userID, planID2)
	if err != nil {
		t.Fatalf("Generate (2nd plan) returned error: %v", err)
	}
	if len(list2.Items) != 1 {
		t.Errorf("Items = %+v, want 1 already-merged line (density applies automatically now)", list2.Items)
	}
}

func TestResolveUnitConflict_RejectsNonVolumeReferenceUnit(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	gramID := ensureUnit(t, pool, "gram", "g", "weight", 1)

	milk := createTestIngredient(t, pool, "milk "+uuid.New().String())
	recipeA := createTestRecipeWithIngredient(t, pool, userID, milk, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, milk, gramID, 50)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	err = svc.ResolveUnitConflict(context.Background(), userID, list.ID, milk, "gram", 240, "gram")
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("err = %v, want ErrValidation (referenceUnitId must be volume)", err)
	}
}

// ListUnits backs the unit-picker dropdowns (density-resolution form,
// manual-item form) so users choose from what the backend actually accepts
// instead of guessing free-text spelling (BUG-1, docs/bugs.md) -- e.g.
// "cups" 400s today because resolveUnitByName only matches the exact seeded
// singular name/abbreviation.
func TestListUnits_ReturnsSeededUnits(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	gramID := ensureUnit(t, pool, "gram", "g", "weight", 1)

	units, err := svc.ListUnits(context.Background())
	if err != nil {
		t.Fatalf("ListUnits returned error: %v", err)
	}

	byID := map[uuid.UUID]UnitOption{}
	for _, u := range units {
		byID[u.ID] = u
	}

	cup, ok := byID[cupID]
	if !ok {
		t.Fatalf("units = %+v, want to include cup", units)
	}
	if cup.Name != "cup" || cup.Abbreviation != "c" || cup.UnitType != "volume" {
		t.Errorf("cup = %+v, want name=cup abbreviation=c unitType=volume", cup)
	}

	gram, ok := byID[gramID]
	if !ok {
		t.Fatalf("units = %+v, want to include gram", units)
	}
	if gram.Name != "gram" || gram.UnitType != "weight" {
		t.Errorf("gram = %+v, want name=gram unitType=weight", gram)
	}
}
