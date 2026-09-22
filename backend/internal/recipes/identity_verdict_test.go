package recipes

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tablewise/backend/internal/identity"
)

func verdictRow(t *testing.T, pool *pgxpool.Pool, a, b uuid.UUID) (verdict, source string, found bool) {
	t.Helper()
	lo, hi := identity.OrderedPair(a, b)
	err := pool.QueryRow(context.Background(),
		`SELECT verdict, source FROM ingredient_pair_verdicts WHERE ingredient_a_id = $1 AND ingredient_b_id = $2`, lo, hi,
	).Scan(&verdict, &source)
	return verdict, source, err == nil
}

func ingredientIDByName(t *testing.T, pool *pgxpool.Pool, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT id FROM ingredients WHERE name = $1`, name).Scan(&id); err != nil {
		t.Fatalf("finding ingredient %q: %v", name, err)
	}
	return id
}

// cleanupIngredientsLike removes the ingredients a test created (their verdicts go with them by
// cascade). Registered before the recipes, it runs after their cleanup, which is what allows the delete.
func cleanupIngredientsLike(t *testing.T, pool *pgxpool.Pool, pattern string) {
	t.Helper()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM ingredients WHERE name LIKE $1`, pattern)
	})
}

func createWithIngredient(t *testing.T, pool *pgxpool.Pool, svc *Service, userID uuid.UUID, in IngredientInput) Recipe {
	t.Helper()
	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title: "Verdict test", Instructions: []string{"Cook."}, Servings: 1, MealTypes: []string{"dinner"},
		Ingredients: []IngredientInput{in},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)
	return recipe
}

func TestCreate_NewIngredientWithTheSameKeyGetsARulesVerdict(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)
	u := uuid.New().String()
	cleanupIngredientsLike(t, pool, "vrd-%"+u+"%")
	first := "vrd-" + u + " cloves, minced"
	second := "vrd-" + u + " cloves, roasted"
	unrelated := "vrd-unrelated-" + u

	createWithIngredient(t, pool, svc, userID, IngredientInput{IngredientName: first, Quantity: 1, Unit: "gram"})
	createWithIngredient(t, pool, svc, userID, IngredientInput{IngredientName: second, Quantity: 1, Unit: "gram"})
	createWithIngredient(t, pool, svc, userID, IngredientInput{IngredientName: unrelated, Quantity: 1, Unit: "gram"})

	firstID, secondID, unrelatedID := ingredientIDByName(t, pool, first), ingredientIDByName(t, pool, second), ingredientIDByName(t, pool, unrelated)
	if v, src, ok := verdictRow(t, pool, firstID, secondID); !ok || v != "same" || src != "rules" {
		t.Errorf("verdict between the prep variants = %q/%q found=%v, want same/rules", v, src, ok)
	}
	if _, _, ok := verdictRow(t, pool, firstID, unrelatedID); ok {
		t.Error("a verdict was written for an unrelated ingredient")
	}
}

func TestCreate_ReusingAnExistingIngredientWritesNoVerdicts(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)
	u := uuid.New().String()
	cleanupIngredientsLike(t, pool, "vrd-%"+u+"%")
	name := "vrd-reuse-" + u + " cloves, minced"
	sibling := "vrd-reuse-" + u + " cloves, roasted"
	createWithIngredient(t, pool, svc, userID, IngredientInput{IngredientName: sibling, Quantity: 1, Unit: "gram"})
	createWithIngredient(t, pool, svc, userID, IngredientInput{IngredientName: name, Quantity: 1, Unit: "gram"})
	id := ingredientIDByName(t, pool, name)

	var before int
	pool.QueryRow(context.Background(), `SELECT count(*) FROM ingredient_pair_verdicts WHERE ingredient_a_id = $1 OR ingredient_b_id = $1`, id).Scan(&before)
	if _, err := pool.Exec(context.Background(), `DELETE FROM ingredient_pair_verdicts WHERE ingredient_a_id = $1 OR ingredient_b_id = $1`, id); err != nil {
		t.Fatalf("clearing verdicts: %v", err)
	}

	// Reusing the ingredient by id (a confirmed suggestion) creates nothing, so nothing is recorded.
	createWithIngredient(t, pool, svc, userID, IngredientInput{IngredientID: &id, IngredientName: name, Quantity: 2, Unit: "gram"})

	var after int
	pool.QueryRow(context.Background(), `SELECT count(*) FROM ingredient_pair_verdicts WHERE ingredient_a_id = $1 OR ingredient_b_id = $1`, id).Scan(&after)
	if before < 1 || after != 0 {
		t.Errorf("verdict rows: before clearing %d (want at least 1), after reuse %d (want 0)", before, after)
	}
}

func TestCreate_SavingAgainWithTheSameNameWritesNoDuplicateVerdicts(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)
	u := uuid.New().String()
	cleanupIngredientsLike(t, pool, "vrd-%"+u+"%")
	createWithIngredient(t, pool, svc, userID, IngredientInput{IngredientName: "vrd-twice-" + u + " cloves, minced", Quantity: 1, Unit: "gram"})
	createWithIngredient(t, pool, svc, userID, IngredientInput{IngredientName: "vrd-twice-" + u + " cloves, roasted", Quantity: 1, Unit: "gram"})
	// The same name again upserts the existing row, so the ingredient is not newly created.
	createWithIngredient(t, pool, svc, userID, IngredientInput{IngredientName: "vrd-twice-" + u + " cloves, roasted", Quantity: 2, Unit: "gram"})

	var rows int
	pool.QueryRow(context.Background(),
		`SELECT count(*) FROM ingredient_pair_verdicts v JOIN ingredients a ON a.id = v.ingredient_a_id WHERE a.name LIKE $1`,
		"vrd-twice-"+u+"%").Scan(&rows)
	if rows != 1 {
		t.Errorf("verdict rows for the pair = %d, want exactly 1", rows)
	}
}
