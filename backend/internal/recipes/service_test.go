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

func TestCreate_UnknownUnitReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)

	_, err := svc.Create(context.Background(), userID, CreateInput{
		Title:        "Mystery Unit",
		Instructions: []string{"N/A"},
		Servings:     1,
		MealTypes:    []string{"lunch"},
		Ingredients:  []IngredientInput{{IngredientName: "salt", Quantity: 1, Unit: "smidgen-" + uuid.New().String()}},
	})
	if !errors.Is(err, ErrValidation) {
		t.Errorf("Create error = %v, want ErrValidation", err)
	}
}
