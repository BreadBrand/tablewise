package recipes

import (
	"context"
	"testing"
)

func strPtr(s string) *string { return &s }

func TestCreate_PersistsAttributionNameAndURL(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title:           "Attributed Recipe",
		Instructions:    []string{"Do the thing."},
		Servings:        1,
		MealTypes:       []string{"lunch"},
		Ingredients:     []IngredientInput{{IngredientName: "salt", Quantity: 1, Unit: "cup"}},
		AttributionName: strPtr("Sip & Feast: Family Favorite Recipes by Dan Pelosi"),
		AttributionURL:  strPtr("https://example.com/recipe"),
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	if recipe.AttributionName == nil || *recipe.AttributionName != "Sip & Feast: Family Favorite Recipes by Dan Pelosi" {
		t.Errorf("AttributionName = %v, want the given name", recipe.AttributionName)
	}
	if recipe.AttributionURL == nil || *recipe.AttributionURL != "https://example.com/recipe" {
		t.Errorf("AttributionURL = %v, want the given URL", recipe.AttributionURL)
	}

	got, err := svc.Get(context.Background(), userID, recipe.ID)
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if got.AttributionName == nil || *got.AttributionName != "Sip & Feast: Family Favorite Recipes by Dan Pelosi" {
		t.Errorf("persisted AttributionName = %v, want the given name", got.AttributionName)
	}
}

func TestCreate_AttributionIsOptional(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title:        "No Attribution",
		Instructions: []string{"Do the thing."},
		Servings:     1,
		MealTypes:    []string{"lunch"},
		Ingredients:  []IngredientInput{{IngredientName: "salt", Quantity: 1, Unit: "cup"}},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	if recipe.AttributionName != nil {
		t.Errorf("AttributionName = %v, want nil", recipe.AttributionName)
	}
	if recipe.AttributionURL != nil {
		t.Errorf("AttributionURL = %v, want nil", recipe.AttributionURL)
	}
}

func TestUpdate_PersistsAttribution(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	recipe := createTestRecipe(t, pool, svc, userID, []string{"lunch"})

	updated, err := svc.Update(context.Background(), userID, recipe.ID, CreateInput{
		Title:           recipe.Title,
		Instructions:    recipe.Instructions,
		Servings:        recipe.Servings,
		MealTypes:       []string{"lunch"},
		Ingredients:     []IngredientInput{{IngredientName: "salt", Quantity: 1, Unit: "cup"}},
		AttributionName: strPtr("EatingWell"),
	})
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if updated.AttributionName == nil || *updated.AttributionName != "EatingWell" {
		t.Errorf("AttributionName = %v, want EatingWell", updated.AttributionName)
	}
}

func TestCreateStarter_CreatesOwnerlessRecipeVisibleToAnyUser(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	recipe, err := svc.CreateStarter(context.Background(), CreateInput{
		Title:           "Starter Oatmeal",
		Instructions:    []string{"Cook oats."},
		Servings:        2,
		MealTypes:       []string{"breakfast"},
		Ingredients:     []IngredientInput{{IngredientName: "oats", Quantity: 1, Unit: "cup"}},
		AttributionName: strPtr("Grandma's recipe"),
	})
	if err != nil {
		t.Fatalf("CreateStarter returned error: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	if recipe.SourceType != "starter" {
		t.Errorf("SourceType = %q, want starter", recipe.SourceType)
	}

	var ownerUserID *string
	err = pool.QueryRow(context.Background(), `SELECT owner_user_id FROM recipes WHERE id = $1`, recipe.ID).Scan(&ownerUserID)
	if err != nil {
		t.Fatalf("querying stored recipe: %v", err)
	}
	if ownerUserID != nil {
		t.Errorf("stored owner_user_id = %v, want NULL", *ownerUserID)
	}

	got, err := svc.Get(context.Background(), userA, recipe.ID)
	if err != nil {
		t.Fatalf("Get by an arbitrary user returned error: %v", err)
	}
	if got.ID != recipe.ID {
		t.Errorf("Get().ID = %v, want %v", got.ID, recipe.ID)
	}
}

func TestCreateStarter_InvalidInputReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)

	_, err := svc.CreateStarter(context.Background(), CreateInput{
		Instructions: []string{"N/A"},
		Servings:     1,
		MealTypes:    []string{"lunch"},
		Ingredients:  []IngredientInput{{IngredientName: "salt", Quantity: 1, Unit: "cup"}},
	})
	if err == nil {
		t.Fatal("CreateStarter() error = nil, want a validation error for missing title")
	}
}
