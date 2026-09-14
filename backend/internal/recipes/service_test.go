package recipes

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestCreate_ValidInputPersistsRecipeMealTypesAndIngredients(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	input := CreateInput{
		Title:        "Oatmeal",
		Instructions: []string{"Cook oats in water."},
		Servings:     2,
		MealTypes:    []string{"breakfast", "snack"},
		Ingredients: []IngredientInput{
			{IngredientName: "oats", Quantity: 1, Unit: "cup"},
			{IngredientName: "water", Quantity: 2, Unit: "cup"},
		},
	}

	recipe, err := svc.Create(context.Background(), userID, input)
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	if recipe.Title != "Oatmeal" {
		t.Errorf("Title = %q, want %q", recipe.Title, "Oatmeal")
	}
	if recipe.SourceType != "manual" {
		t.Errorf("SourceType = %q, want %q", recipe.SourceType, "manual")
	}
	if len(recipe.MealTypes) != 2 {
		t.Errorf("MealTypes = %v, want 2 entries", recipe.MealTypes)
	}
	if len(recipe.Ingredients) != 2 {
		t.Fatalf("Ingredients = %v, want 2 entries", recipe.Ingredients)
	}
	if recipe.Ingredients[0].IngredientName != "oats" || recipe.Ingredients[0].Unit != "cup" {
		t.Errorf("Ingredients[0] = %+v, want oats/cup", recipe.Ingredients[0])
	}

	var storedOwner uuid.UUID
	err = pool.QueryRow(context.Background(), `SELECT owner_user_id FROM recipes WHERE id = $1`, recipe.ID).Scan(&storedOwner)
	if err != nil {
		t.Fatalf("querying stored recipe: %v", err)
	}
	if storedOwner != userID {
		t.Errorf("stored owner_user_id = %v, want %v", storedOwner, userID)
	}
}

func TestCreate_ReusesExistingIngredientWhenIngredientIDConfirmed(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	unitID := ensureUnit(t, pool, "gram", "g", "weight", 1)

	var existingIngredientID uuid.UUID
	ingredientName := "flour-" + uuid.New().String()
	err := pool.QueryRow(context.Background(), `INSERT INTO ingredients (name) VALUES ($1) RETURNING id`, ingredientName).Scan(&existingIngredientID)
	if err != nil {
		t.Fatalf("seeding ingredient: %v", err)
	}
	_ = unitID

	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title:        "Bread",
		Instructions: []string{"Bake it."},
		Servings:     1,
		MealTypes:    []string{"lunch"},
		Ingredients: []IngredientInput{
			{IngredientID: &existingIngredientID, IngredientName: ingredientName, Quantity: 500, Unit: "gram"},
		},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	var linkedIngredientID uuid.UUID
	err = pool.QueryRow(context.Background(), `SELECT ingredient_id FROM recipe_ingredients WHERE recipe_id = $1`, recipe.ID).Scan(&linkedIngredientID)
	if err != nil {
		t.Fatalf("querying recipe_ingredients: %v", err)
	}
	if linkedIngredientID != existingIngredientID {
		t.Errorf("linked ingredient_id = %v, want the pre-existing %v", linkedIngredientID, existingIngredientID)
	}

	var ingredientCount int
	pool.QueryRow(context.Background(), `SELECT count(*) FROM ingredients WHERE name = $1`, ingredientName).Scan(&ingredientCount)
	if ingredientCount != 1 {
		t.Errorf("ingredients rows named %q = %d, want 1 (no duplicate created)", ingredientName, ingredientCount)
	}
}

func TestCreate_UnknownIngredientNameCreatesNewIngredientRow(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "teaspoon", "tsp", "volume", 4.92892)

	ingredientName := "vanilla-extract-" + uuid.New().String()
	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title:        "Cake",
		Instructions: []string{"Mix and bake."},
		Servings:     8,
		MealTypes:    []string{"dinner"},
		Ingredients: []IngredientInput{
			{IngredientName: ingredientName, Quantity: 1, Unit: "teaspoon"},
		},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	var ingredientCount int
	pool.QueryRow(context.Background(), `SELECT count(*) FROM ingredients WHERE name = $1`, ingredientName).Scan(&ingredientCount)
	if ingredientCount != 1 {
		t.Errorf("ingredients rows named %q = %d, want 1 (newly created)", ingredientName, ingredientCount)
	}
}

func TestCreate_MissingTitleReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	_, err := svc.Create(context.Background(), userID, CreateInput{
		Instructions: []string{"Do stuff."},
		Servings:     1,
		MealTypes:    []string{"lunch"},
		Ingredients:  []IngredientInput{{IngredientName: "salt", Quantity: 1, Unit: "cup"}},
	})
	if !errors.Is(err, ErrValidation) {
		t.Errorf("Create error = %v, want ErrValidation", err)
	}
}

func TestCreate_NoIngredientsReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)

	_, err := svc.Create(context.Background(), userID, CreateInput{
		Title:        "Empty",
		Instructions: []string{"N/A"},
		Servings:     1,
		MealTypes:    []string{"lunch"},
		Ingredients:  nil,
	})
	if !errors.Is(err, ErrValidation) {
		t.Errorf("Create error = %v, want ErrValidation", err)
	}
}

func TestCreate_InvalidMealTypeReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	_, err := svc.Create(context.Background(), userID, CreateInput{
		Title:        "Bad Meal Type",
		Instructions: []string{"N/A"},
		Servings:     1,
		MealTypes:    []string{"brunch"},
		Ingredients:  []IngredientInput{{IngredientName: "salt", Quantity: 1, Unit: "cup"}},
	})
	if !errors.Is(err, ErrValidation) {
		t.Errorf("Create error = %v, want ErrValidation", err)
	}
}

// "slice" reads naturally for things counted that way (bread, cheese) --
// unlike "piece" it isn't dropped by formatIngredientLine, so it pluralizes
// normally ("2 slices bread").
func TestCreate_AcceptsSliceUnit(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "slice", "slice", "count", 1)

	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title:        "PB & J",
		Instructions: []string{"Spread and assemble."},
		Servings:     1,
		MealTypes:    []string{"lunch"},
		Ingredients:  []IngredientInput{{IngredientName: "sandwich bread", Quantity: 2, Unit: "slice"}},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	if len(recipe.Ingredients) != 1 || recipe.Ingredients[0].Unit != "slice" {
		t.Errorf("Ingredients = %+v, want 1 entry with unit slice", recipe.Ingredients)
	}
}

// Cooking vocabulary is open-ended -- rather than 400ing on every term that
// was never pre-seeded (the old behavior this test used to assert), an
// unrecognized unit auto-creates as a new count-type unit, the same way an
// unrecognized ingredient name already auto-creates a new ingredients row.
func TestCreate_UnknownUnitAutoCreatesCountUnit(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	unitName := "smidgen-" + uuid.New().String()
	// Registered before cleanupRecipe so it runs after (t.Cleanup is LIFO)
	// -- recipe_ingredients.unit_id has no ON DELETE CASCADE, so the unit
	// row can't be removed while the recipe still references it.
	cleanupUnit(t, pool, unitName)

	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title:        "Mystery Unit",
		Instructions: []string{"N/A"},
		Servings:     1,
		MealTypes:    []string{"lunch"},
		Ingredients:  []IngredientInput{{IngredientName: "salt", Quantity: 1, Unit: unitName}},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	if len(recipe.Ingredients) != 1 || recipe.Ingredients[0].Unit != unitName {
		t.Fatalf("Ingredients = %+v, want 1 entry with unit %q", recipe.Ingredients, unitName)
	}

	var unitType string
	var conversionToBase float64
	err = pool.QueryRow(context.Background(), `SELECT unit_type, conversion_to_base FROM units WHERE name = $1`, unitName).Scan(&unitType, &conversionToBase)
	if err != nil {
		t.Fatalf("querying auto-created unit: %v", err)
	}
	if unitType != "count" || conversionToBase != 1 {
		t.Errorf("auto-created unit = (unitType=%q, conversionToBase=%v), want (count, 1)", unitType, conversionToBase)
	}
}

// Two requests racing to auto-create the same brand-new unit name must
// resolve to one row, not error or duplicate -- ON CONFLICT DO UPDATE
// mirrors resolveIngredient's existing dedup-on-insert pattern.
func TestCreate_ReusesAutoCreatedUnitOnSecondUse(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	unitName := "clove-" + uuid.New().String()
	cleanupUnit(t, pool, unitName)

	first, err := svc.Create(context.Background(), userID, CreateInput{
		Title:        "Garlic Bread",
		Instructions: []string{"N/A"},
		Servings:     1,
		MealTypes:    []string{"dinner"},
		Ingredients:  []IngredientInput{{IngredientName: "garlic", Quantity: 2, Unit: unitName}},
	})
	if err != nil {
		t.Fatalf("first Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, first.ID)

	second, err := svc.Create(context.Background(), userID, CreateInput{
		Title:        "Garlic Butter",
		Instructions: []string{"N/A"},
		Servings:     1,
		MealTypes:    []string{"dinner"},
		Ingredients:  []IngredientInput{{IngredientName: "garlic", Quantity: 3, Unit: unitName}},
	})
	if err != nil {
		t.Fatalf("second Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, second.ID)

	var count int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM units WHERE name = $1`, unitName).Scan(&count); err != nil {
		t.Fatalf("counting units: %v", err)
	}
	if count != 1 {
		t.Errorf("units named %q = %d, want exactly 1 (reused, not duplicated)", unitName, count)
	}
}

func TestCreate_InstructionsNotNeededSkipsInstructionsRequirement(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "each", "ea", "count", 1)

	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title:                 "Dino Nuggets",
		InstructionsNotNeeded: true,
		Servings:              1,
		MealTypes:             []string{"dinner"},
		Ingredients:           []IngredientInput{{IngredientName: "dino nuggets", Quantity: 1, Unit: "each"}},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	if !recipe.InstructionsNotNeeded {
		t.Errorf("InstructionsNotNeeded = false, want true")
	}
	if len(recipe.Instructions) != 0 {
		t.Errorf("Instructions = %v, want empty", recipe.Instructions)
	}
}

func TestCreate_InstructionsStillRequiredWhenFlagFalse(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	_, err := svc.Create(context.Background(), userID, CreateInput{
		Title:        "No Instructions",
		Instructions: nil,
		Servings:     1,
		MealTypes:    []string{"lunch"},
		Ingredients:  []IngredientInput{{IngredientName: "salt", Quantity: 1, Unit: "cup"}},
	})
	if !errors.Is(err, ErrValidation) {
		t.Errorf("Create error = %v, want ErrValidation", err)
	}
}

func TestCreateImported_SetsSourceTypeAndSourceURL(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	input := CreateInput{
		Title:        "Imported Pancakes",
		Instructions: []string{"Mix.", "Fry."},
		Servings:     4,
		MealTypes:    []string{"breakfast"},
		Ingredients: []IngredientInput{
			{IngredientName: "flour", Quantity: 2, Unit: "cup"},
		},
	}

	recipe, err := svc.CreateImported(context.Background(), userID, "https://example.com/pancakes", input)
	if err != nil {
		t.Fatalf("CreateImported returned error: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	if recipe.SourceType != "imported" {
		t.Errorf("SourceType = %q, want %q", recipe.SourceType, "imported")
	}
	if recipe.SourceURL == nil || *recipe.SourceURL != "https://example.com/pancakes" {
		t.Errorf("SourceURL = %v, want %q", recipe.SourceURL, "https://example.com/pancakes")
	}

	var storedOwner uuid.UUID
	err = pool.QueryRow(context.Background(), `SELECT owner_user_id FROM recipes WHERE id = $1`, recipe.ID).Scan(&storedOwner)
	if err != nil {
		t.Fatalf("querying stored recipe: %v", err)
	}
	if storedOwner != userID {
		t.Errorf("stored owner_user_id = %v, want %v (imported recipes are owned so FR8 edit/delete works)", storedOwner, userID)
	}
}

func TestList_IncludesHouseholdMembersRecipes(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	joinHousehold(t, pool, userA, userB)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	bsRecipe, err := svc.Create(context.Background(), userB, CreateInput{
		Title:        "B's Soup",
		Instructions: []string{"Simmer."},
		Servings:     2,
		MealTypes:    []string{"dinner"},
		Ingredients:  []IngredientInput{{IngredientName: "broth", Quantity: 1, Unit: "cup"}},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, bsRecipe.ID)

	list, err := svc.List(context.Background(), userA, ListFilter{})
	if err != nil {
		t.Fatalf("List(userA) returned error: %v", err)
	}
	found := false
	for _, r := range list {
		if r.ID == bsRecipe.ID {
			found = true
		}
	}
	if !found {
		t.Error("userA's List did not include userB's recipe despite being in the same household")
	}
}

func TestGet_HouseholdMemberCanReadPartnersRecipe(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	joinHousehold(t, pool, userA, userB)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	bsRecipe, err := svc.Create(context.Background(), userB, CreateInput{
		Title:        "B's Soup",
		Instructions: []string{"Simmer."},
		Servings:     2,
		MealTypes:    []string{"dinner"},
		Ingredients:  []IngredientInput{{IngredientName: "broth", Quantity: 1, Unit: "cup"}},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, bsRecipe.ID)

	got, err := svc.Get(context.Background(), userA, bsRecipe.ID)
	if err != nil {
		t.Fatalf("Get(userA, bsRecipe) returned error: %v", err)
	}
	if got.Title != "B's Soup" {
		t.Errorf("Title = %q, want %q", got.Title, "B's Soup")
	}
}

func TestGet_NonHouseholdUserStillCannotReadAnotherUsersRecipe(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	bsRecipe, err := svc.Create(context.Background(), userB, CreateInput{
		Title:        "B's Private Soup",
		Instructions: []string{"Simmer."},
		Servings:     2,
		MealTypes:    []string{"dinner"},
		Ingredients:  []IngredientInput{{IngredientName: "broth", Quantity: 1, Unit: "cup"}},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, bsRecipe.ID)

	_, err = svc.Get(context.Background(), userA, bsRecipe.ID)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("Get(unrelated userA) error = %v, want ErrNotFound", err)
	}
}
