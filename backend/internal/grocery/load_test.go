package grocery

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// createLoadTestRecipe seeds a recipe with several ingredient lines (unlike
// createTestRecipeWithIngredient's single line), so
// TestGenerate_FullWeekCompletesWithinNFR1Target can approximate a real
// recipe's ingredient count.
func createLoadTestRecipe(t *testing.T, pool *pgxpool.Pool, ownerID uuid.UUID, ingredientIDs []uuid.UUID, unitID uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()

	var recipeID uuid.UUID
	err := pool.QueryRow(ctx,
		`INSERT INTO recipes (owner_user_id, title, instructions, servings, source_type)
		 VALUES ($1, 'Load Test Recipe', ARRAY['N/A'], 1, 'manual') RETURNING id`,
		ownerID,
	).Scan(&recipeID)
	if err != nil {
		t.Fatalf("creating load-test recipe: %v", err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM plan_slots WHERE recipe_id = $1`, recipeID)
		_, _ = pool.Exec(ctx, `DELETE FROM recipes WHERE id = $1`, recipeID)
	})

	for i, ingredientID := range ingredientIDs {
		_, err = pool.Exec(ctx,
			`INSERT INTO recipe_ingredients (recipe_id, ingredient_id, quantity, unit_id, display_order, raw_text)
			 SELECT $1, $2, $3, $4, $5, i.name FROM ingredients i WHERE i.id = $2`,
			recipeID, ingredientID, float64(i%3+1), unitID, i,
		)
		if err != nil {
			t.Fatalf("creating load-test recipe_ingredients row: %v", err)
		}
	}

	return recipeID
}

// TestGenerate_FullWeekCompletesWithinNFR1Target verifies NFR1: grocery
// list generation for a full week of ~15-20 recipes completes without
// noticeable lag (target: under 1s). The threshold is generous relative to
// the target (2s, not 1s) so a slower/loaded CI runner doesn't turn a
// perf-margin question into test flakiness -- the elapsed time is logged
// either way so a genuine regression toward the 1s target is still visible.
func TestGenerate_FullWeekCompletesWithinNFR1Target(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	// 30 distinct ingredients shared across recipes -- enough overlap that
	// aggregation actually has merging to do, not just distinct lines.
	ingredientIDs := make([]uuid.UUID, 30)
	for i := range ingredientIDs {
		ingredientIDs[i] = createTestIngredient(t, pool, "load-ingredient-"+uuid.New().String())
	}

	// 18 recipes, 8 ingredients each, drawn from the shared pool of 30 --
	// a typical week's worth per docs/mvp-requirements.md's NFR1 target.
	const numRecipes = 18
	const ingredientsPerRecipe = 8
	recipeIDs := make([]uuid.UUID, numRecipes)
	for i := 0; i < numRecipes; i++ {
		lines := make([]uuid.UUID, ingredientsPerRecipe)
		for j := range lines {
			lines[j] = ingredientIDs[(i*ingredientsPerRecipe+j)%len(ingredientIDs)]
		}
		recipeIDs[i] = createLoadTestRecipe(t, pool, userID, lines, cupID)
	}

	// 7 days x 3 meals (breakfast/lunch/dinner) = 21 slots, cycling through
	// the 18 recipes so a few repeat across the week (leftovers-style),
	// same as a real plan would.
	mealTypes := []string{"breakfast", "lunch", "dinner"}
	slotIndex := 0
	for day := 0; day < 7; day++ {
		for _, mealType := range mealTypes {
			recipeID := recipeIDs[slotIndex%numRecipes]
			addPlanSlot(t, pool, planID, recipeID, day, mealType, 1)
			slotIndex++
		}
	}

	start := time.Now()
	list, err := svc.Generate(context.Background(), userID, planID)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	t.Logf("Generate for a full week (%d recipes, %d slots, %d distinct ingredients) took %s, produced %d grocery items",
		numRecipes, len(mealTypes)*7, len(ingredientIDs), elapsed, len(list.Items))

	const maxAcceptable = 2 * time.Second
	if elapsed > maxAcceptable {
		t.Errorf("Generate took %s, want under %s (NFR1 target is 1s; this threshold is doubled for CI margin)", elapsed, maxAcceptable)
	}
}
