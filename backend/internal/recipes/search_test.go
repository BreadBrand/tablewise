package recipes

import (
	"context"
	"testing"
)

func TestList_FiltersByTitleSearchCaseInsensitiveSubstring(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	lemony, err := svc.Create(context.Background(), userA, CreateInput{
		Title:        "Quick Lemony Chicken Soup",
		Instructions: []string{"N/A"},
		Servings:     1,
		MealTypes:    []string{"lunch"},
		Ingredients:  []IngredientInput{{IngredientName: "salt", Quantity: 1, Unit: "cup"}},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, lemony.ID)

	other, err := svc.Create(context.Background(), userA, CreateInput{
		Title:        "Sheet-Pan Fajitas",
		Instructions: []string{"N/A"},
		Servings:     1,
		MealTypes:    []string{"lunch"},
		Ingredients:  []IngredientInput{{IngredientName: "salt", Quantity: 1, Unit: "cup"}},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, other.ID)

	results, err := svc.List(context.Background(), userA, ListFilter{Search: "lemony"})
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}

	ids := recipeIDSet(results)
	if !ids[lemony.ID] {
		t.Error("List(search=lemony) missing the matching recipe")
	}
	if ids[other.ID] {
		t.Error("List(search=lemony) should not include the non-matching recipe")
	}
}

func TestList_SearchIsCaseInsensitive(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	recipe, err := svc.Create(context.Background(), userA, CreateInput{
		Title:        "Chicken Francese",
		Instructions: []string{"N/A"},
		Servings:     1,
		MealTypes:    []string{"dinner"},
		Ingredients:  []IngredientInput{{IngredientName: "salt", Quantity: 1, Unit: "cup"}},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	results, err := svc.List(context.Background(), userA, ListFilter{Search: "FRANCESE"})
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if !recipeIDSet(results)[recipe.ID] {
		t.Error("List(search=FRANCESE) should match Chicken Francese case-insensitively")
	}
}

func TestList_SearchAndMealTypeCombine(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	matchingBoth, err := svc.Create(context.Background(), userA, CreateInput{
		Title:        "Chicken Salad",
		Instructions: []string{"N/A"},
		Servings:     1,
		MealTypes:    []string{"lunch"},
		Ingredients:  []IngredientInput{{IngredientName: "salt", Quantity: 1, Unit: "cup"}},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, matchingBoth.ID)

	wrongMealType, err := svc.Create(context.Background(), userA, CreateInput{
		Title:        "Chicken Salad Dinner Version",
		Instructions: []string{"N/A"},
		Servings:     1,
		MealTypes:    []string{"dinner"},
		Ingredients:  []IngredientInput{{IngredientName: "salt", Quantity: 1, Unit: "cup"}},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, wrongMealType.ID)

	results, err := svc.List(context.Background(), userA, ListFilter{Search: "chicken salad", MealType: "lunch"})
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}

	ids := recipeIDSet(results)
	if !ids[matchingBoth.ID] {
		t.Error("List(search+mealType) missing the recipe matching both filters")
	}
	if ids[wrongMealType.ID] {
		t.Error("List(search+mealType) should exclude a title match with the wrong meal type")
	}
}
