package plans

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

const addRecipesTimeBudget = 250 * time.Millisecond

func TestPerfAddRecipesBatch(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	userID := createTestUser(t, pool)
	svc := NewService(pool)

	plan, err := svc.GetOrCreateWeek(ctx, userID, time.Date(2026, 9, 27, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("creating week: %v", err)
	}
	setPlanMode(t, pool, plan.ID, ModeList)

	rows, err := pool.Query(ctx, `SELECT id FROM recipes WHERE source_type = 'starter' LIMIT 3`)
	if err != nil {
		t.Fatalf("loading recipes: %v", err)
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scanning recipe id: %v", err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if len(ids) < 3 {
		t.Skipf("only %d starter recipes available, need 3", len(ids))
	}

	start := time.Now()
	slots, err := svc.AddRecipes(ctx, userID, plan.ID, AddRecipesInput{RecipeIDs: ids, ServingsMultiplier: 1})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("add recipes: %v", err)
	}

	t.Logf("add %d recipes: %v", len(slots), elapsed)
	if elapsed > addRecipesTimeBudget {
		t.Errorf("add recipes took %v, budget %v", elapsed, addRecipesTimeBudget)
	}
}
