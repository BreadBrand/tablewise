package grocery

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// Grocery matching uses the canonical ingredients.name, never a recipe's own line
// text: a recipe that says "butter, melted" still puts "butter" on the list.
func TestGenerate_UsesTheCanonicalIngredientNameNotTheRecipesLineText(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	canonical := "butter-" + uuid.New().String()
	ingredientID := createTestIngredient(t, pool, canonical)

	recipe := createTestRecipeWithIngredient(t, pool, userID, ingredientID, cupID, 2)
	if _, err := pool.Exec(context.Background(),
		`UPDATE recipe_ingredients SET raw_text = 'butter, melted' WHERE recipe_id = $1`, recipe,
	); err != nil {
		t.Fatalf("setting the recipe's own text: %v", err)
	}
	addPlanSlot(t, pool, planID, recipe, 0, "dinner", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(list.Items) != 1 || list.Items[0].IngredientName != canonical {
		t.Errorf("items = %+v, want one line named %q", list.Items, canonical)
	}
}
