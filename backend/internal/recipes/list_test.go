package recipes

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func createTestRecipe(t *testing.T, pool *pgxpool.Pool, svc *Service, ownerID uuid.UUID, mealTypes []string) Recipe {
	t.Helper()
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	recipe, err := svc.Create(context.Background(), ownerID, CreateInput{
		Title:        "Test Recipe " + uuid.New().String(),
		Instructions: []string{"Do the thing."},
		Servings:     1,
		MealTypes:    mealTypes,
		Ingredients:  []IngredientInput{{IngredientName: "test-ingredient-" + uuid.New().String(), Quantity: 1, Unit: "cup"}},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)
	return recipe
}

func createStarterRecipe(t *testing.T, pool *pgxpool.Pool, mealType string) Recipe {
	t.Helper()

	var recipe Recipe
	err := pool.QueryRow(context.Background(),
		`INSERT INTO recipes (owner_user_id, title, instructions, servings, source_type)
		 VALUES (NULL, $1, ARRAY['N/A'], 1, 'starter')
		 RETURNING id, title, instructions, servings, source_type`,
		"Starter Recipe "+uuid.New().String(),
	).Scan(&recipe.ID, &recipe.Title, &recipe.Instructions, &recipe.Servings, &recipe.SourceType)
	if err != nil {
		t.Fatalf("seeding starter recipe: %v", err)
	}
	_, err = pool.Exec(context.Background(), `INSERT INTO recipe_meal_types (recipe_id, meal_type) VALUES ($1, $2)`, recipe.ID, mealType)
	if err != nil {
		t.Fatalf("seeding starter recipe meal type: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)
	return recipe
}

func TestList_ReturnsOwnRecipesAndStarterRecipesButNotOtherUsers(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)

	own := createTestRecipe(t, pool, svc, userA, []string{"lunch"})
	starter := createStarterRecipe(t, pool, "lunch")
	other := createTestRecipe(t, pool, svc, userB, []string{"lunch"})

	recipes, err := svc.List(context.Background(), userA, ListFilter{})
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}

	ids := recipeIDSet(recipes)
	if !ids[own.ID] {
		t.Error("List() missing the user's own recipe")
	}
	if !ids[starter.ID] {
		t.Error("List() missing the starter recipe")
	}
	if ids[other.ID] {
		t.Error("List() should not include another user's recipe")
	}
}

func TestList_FiltersByMealType(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)

	breakfast := createTestRecipe(t, pool, svc, userA, []string{"breakfast"})
	dinner := createTestRecipe(t, pool, svc, userA, []string{"dinner"})

	recipes, err := svc.List(context.Background(), userA, ListFilter{MealType: "breakfast"})
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}

	ids := recipeIDSet(recipes)
	if !ids[breakfast.ID] {
		t.Error("List(mealType=breakfast) missing the breakfast recipe")
	}
	if ids[dinner.ID] {
		t.Error("List(mealType=breakfast) should not include the dinner recipe")
	}
}

func TestList_IncludesIngredientsPerRecipe(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	recipe := createTestRecipe(t, pool, svc, userA, []string{"lunch"})

	recipes, err := svc.List(context.Background(), userA, ListFilter{})
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}

	for _, r := range recipes {
		if r.ID == recipe.ID {
			if len(r.Ingredients) != 1 {
				t.Errorf("Ingredients for listed recipe = %v, want 1 entry", r.Ingredients)
			}
			return
		}
	}
	t.Fatal("recipe not found in List() results")
}

func recipeIDSet(recipes []Recipe) map[uuid.UUID]bool {
	set := make(map[uuid.UUID]bool, len(recipes))
	for _, r := range recipes {
		set[r.ID] = true
	}
	return set
}

func TestGet_ReturnsOwnRecipe(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	recipe := createTestRecipe(t, pool, svc, userA, []string{"lunch"})

	got, err := svc.Get(context.Background(), userA, recipe.ID)
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if got.ID != recipe.ID {
		t.Errorf("Get().ID = %v, want %v", got.ID, recipe.ID)
	}
	if len(got.Ingredients) != 1 {
		t.Errorf("Get().Ingredients = %v, want 1 entry", got.Ingredients)
	}
}

func TestGet_ReturnsStarterRecipeForAnyUser(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	starter := createStarterRecipe(t, pool, "lunch")

	got, err := svc.Get(context.Background(), userA, starter.ID)
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if got.ID != starter.ID {
		t.Errorf("Get().ID = %v, want %v", got.ID, starter.ID)
	}
}

func TestGet_OtherUsersRecipeReturnsErrNotFound(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	recipe := createTestRecipe(t, pool, svc, userB, []string{"lunch"})

	_, err := svc.Get(context.Background(), userA, recipe.ID)
	if err == nil {
		t.Fatal("Get() error = nil, want ErrNotFound")
	}
}

func TestGet_UnknownIDReturnsErrNotFound(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)

	_, err := svc.Get(context.Background(), userA, uuid.New())
	if err == nil {
		t.Fatal("Get() error = nil, want ErrNotFound")
	}
}
