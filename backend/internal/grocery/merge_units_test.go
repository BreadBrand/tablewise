package grocery

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestGenerate_MergeDecisionCombiningTablespoonsAndGramsStaysInTablespoons(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	tbsID := ensureUnit(t, pool, "tbls", "tbls", "volume", 14.7868)
	gramID := ensureUnit(t, pool, "gram", "g", "weight", 1)
	ensureUnit(t, pool, "milliliter", "ml", "volume", 1)

	butterID := createTestIngredient(t, pool, "butter-"+uuid.New().String())
	meltedID := createTestIngredient(t, pool, "butter, melted-"+uuid.New().String())
	setIngredientDensity(t, pool, butterID, 0.9552)

	lo, hi := sortIDs(butterID, meltedID)
	if _, err := pool.Exec(ctx,
		`INSERT INTO ingredient_merge_decisions (user_id, ingredient_a_id, ingredient_b_id, decision, keep_ingredient_id)
		 VALUES ($1, $2, $3, 'merge', $4)`,
		userID, lo, hi, butterID,
	); err != nil {
		t.Fatalf("storing merge decision: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM ingredient_merge_decisions WHERE user_id = $1`, userID)
	})

	recipeA := createTestRecipeWithIngredient(t, pool, userID, butterID, tbsID, 10)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, meltedID, gramID, 20)
	addPlanSlot(t, pool, planID, recipeA, 0, "dinner", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "dinner", 1)

	list, err := svc.Generate(ctx, userID, planID)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	if len(list.Items) != 1 {
		t.Fatalf("Items = %+v, want the two butter lines merged into 1", list.Items)
	}
	if list.Items[0].Unit != "tbls" {
		t.Errorf("Unit = %q, want tbls, not milliliter", list.Items[0].Unit)
	}
	want := 10 + 20/0.9552/14.7868
	if diff := list.Items[0].Quantity - want; diff > 0.001 || diff < -0.001 {
		t.Errorf("Quantity = %v, want ~%v", list.Items[0].Quantity, want)
	}
}
