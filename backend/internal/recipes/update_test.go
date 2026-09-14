package recipes

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestUpdate_OwnerCanReplaceTitleMealTypesAndIngredients(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	recipe := createTestRecipe(t, pool, svc, userA, []string{"lunch"})
	ensureUnit(t, pool, "gram", "g", "weight", 1)

	updated, err := svc.Update(context.Background(), userA, recipe.ID, CreateInput{
		Title:        "Updated Title",
		Instructions: []string{"New instructions."},
		Servings:     4,
		MealTypes:    []string{"dinner", "snack"},
		Ingredients: []IngredientInput{
			{IngredientName: "new-ingredient", Quantity: 100, Unit: "gram"},
		},
	})
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}

	if updated.Title != "Updated Title" {
		t.Errorf("Title = %q, want %q", updated.Title, "Updated Title")
	}
	if updated.Servings != 4 {
		t.Errorf("Servings = %d, want 4", updated.Servings)
	}
	if len(updated.MealTypes) != 2 {
		t.Errorf("MealTypes = %v, want 2 entries", updated.MealTypes)
	}
	if len(updated.Ingredients) != 1 || updated.Ingredients[0].IngredientName != "new-ingredient" {
		t.Errorf("Ingredients = %v, want just new-ingredient", updated.Ingredients)
	}

	got, err := svc.Get(context.Background(), userA, recipe.ID)
	if err != nil {
		t.Fatalf("Get after Update returned error: %v", err)
	}
	if got.Title != "Updated Title" {
		t.Errorf("persisted Title = %q, want %q", got.Title, "Updated Title")
	}
}

func TestUpdate_CanSetInstructionsNotNeeded(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	recipe := createTestRecipe(t, pool, svc, userA, []string{"lunch"})

	updated, err := svc.Update(context.Background(), userA, recipe.ID, CreateInput{
		Title:                 recipe.Title,
		InstructionsNotNeeded: true,
		Servings:              recipe.Servings,
		MealTypes:             []string{"lunch"},
		Ingredients:           []IngredientInput{{IngredientName: "salt", Quantity: 1, Unit: "cup"}},
	})
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if !updated.InstructionsNotNeeded {
		t.Errorf("InstructionsNotNeeded = false, want true")
	}
	if len(updated.Instructions) != 0 {
		t.Errorf("Instructions = %v, want empty", updated.Instructions)
	}
}

func TestUpdate_NonOwnerReturnsErrForbidden(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	recipe := createTestRecipe(t, pool, svc, userA, []string{"lunch"})

	_, err := svc.Update(context.Background(), userB, recipe.ID, CreateInput{
		Title:        "Hijacked",
		Instructions: []string{"N/A"},
		Servings:     1,
		MealTypes:    []string{"lunch"},
		Ingredients:  []IngredientInput{{IngredientName: "salt", Quantity: 1, Unit: "cup"}},
	})
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("Update error = %v, want ErrForbidden", err)
	}
}

func TestUpdate_StarterRecipeReturnsErrForbidden(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	starter := createStarterRecipe(t, pool, "lunch")

	_, err := svc.Update(context.Background(), userA, starter.ID, CreateInput{
		Title:        "Hijacked Starter",
		Instructions: []string{"N/A"},
		Servings:     1,
		MealTypes:    []string{"lunch"},
		Ingredients:  []IngredientInput{{IngredientName: "salt", Quantity: 1, Unit: "cup"}},
	})
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("Update error = %v, want ErrForbidden", err)
	}
}

func TestUpdate_UnknownRecipeReturnsErrNotFound(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)

	_, err := svc.Update(context.Background(), userA, uuid.New(), CreateInput{
		Title:        "Ghost",
		Instructions: []string{"N/A"},
		Servings:     1,
		MealTypes:    []string{"lunch"},
		Ingredients:  []IngredientInput{{IngredientName: "salt", Quantity: 1, Unit: "cup"}},
	})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("Update error = %v, want ErrNotFound", err)
	}
}

func TestDelete_OwnerCanDeleteAndCascadesRelatedRows(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	recipe := createTestRecipe(t, pool, svc, userA, []string{"lunch"})

	if err := svc.Delete(context.Background(), userA, recipe.ID); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}

	_, err := svc.Get(context.Background(), userA, recipe.ID)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("Get after Delete error = %v, want ErrNotFound", err)
	}

	var mealTypeCount int
	pool.QueryRow(context.Background(), `SELECT count(*) FROM recipe_meal_types WHERE recipe_id = $1`, recipe.ID).Scan(&mealTypeCount)
	if mealTypeCount != 0 {
		t.Errorf("recipe_meal_types rows after Delete = %d, want 0", mealTypeCount)
	}

	var ingredientLineCount int
	pool.QueryRow(context.Background(), `SELECT count(*) FROM recipe_ingredients WHERE recipe_id = $1`, recipe.ID).Scan(&ingredientLineCount)
	if ingredientLineCount != 0 {
		t.Errorf("recipe_ingredients rows after Delete = %d, want 0", ingredientLineCount)
	}
}

func TestDelete_RecipePlannedInAWeekReturnsErrInUse(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	recipe := createTestRecipe(t, pool, svc, userA, []string{"lunch"})

	var planID uuid.UUID
	err := pool.QueryRow(context.Background(),
		`INSERT INTO weekly_plans (user_id, household_id, week_start_date)
		 VALUES ($1, (SELECT household_id FROM household_members WHERE user_id = $1), '2026-01-05') RETURNING id`,
		userA,
	).Scan(&planID)
	if err != nil {
		t.Fatalf("seeding weekly plan: %v", err)
	}
	_, err = pool.Exec(context.Background(),
		`INSERT INTO plan_slots (weekly_plan_id, day_of_week, meal_type, recipe_id) VALUES ($1, 0, 'lunch', $2)`,
		planID, recipe.ID,
	)
	if err != nil {
		t.Fatalf("seeding plan slot: %v", err)
	}
	// Registered after createTestRecipe's own cleanupRecipe, so t.Cleanup's
	// LIFO order runs this first -- otherwise cleanupRecipe's delete hits
	// the same FK-restrict this test exists to prove, and silently (its
	// error is discarded) leaves the recipe orphaned in the dev database.
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM plan_slots WHERE weekly_plan_id = $1`, planID)
		_, _ = pool.Exec(ctx, `DELETE FROM weekly_plans WHERE id = $1`, planID)
	})

	err = svc.Delete(context.Background(), userA, recipe.ID)
	if !errors.Is(err, ErrInUse) {
		t.Fatalf("Delete error = %v, want ErrInUse", err)
	}

	if _, getErr := svc.Get(context.Background(), userA, recipe.ID); getErr != nil {
		t.Errorf("recipe should still exist after a blocked delete, Get returned: %v", getErr)
	}
}

func TestDelete_NonOwnerReturnsErrForbidden(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	recipe := createTestRecipe(t, pool, svc, userA, []string{"lunch"})

	err := svc.Delete(context.Background(), userB, recipe.ID)
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("Delete error = %v, want ErrForbidden", err)
	}
}

func TestDelete_StarterRecipeReturnsErrForbidden(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	starter := createStarterRecipe(t, pool, "lunch")

	err := svc.Delete(context.Background(), userA, starter.ID)
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("Delete error = %v, want ErrForbidden", err)
	}
}

func TestDelete_UnknownRecipeReturnsErrNotFound(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)

	err := svc.Delete(context.Background(), userA, uuid.New())
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("Delete error = %v, want ErrNotFound", err)
	}
}
