package recipes

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// A recipe line shows exactly what the recipe says (recipe_ingredients.raw_text),
// independent of ingredients.name, which is the name grocery matching uses. Today
// the two are always equal; these tests pin the seam so a later normalization of
// ingredients.name cannot change what a recipe displays.

func TestCreate_StoresTheTypedTextAsTheRecipeLine(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)

	typed := "garlic cloves, roasted-" + uuid.New().String()
	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title: "Roasted garlic", Instructions: []string{"Roast."}, Servings: 2, MealTypes: []string{"dinner"},
		Ingredients: []IngredientInput{{IngredientName: typed, Quantity: 10, Unit: "gram"}},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	if got := recipe.Ingredients[0].IngredientName; got != typed {
		t.Errorf("Create response line = %q, want %q", got, typed)
	}
	fetched, err := svc.Get(context.Background(), userID, recipe.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got := fetched.Ingredients[0].IngredientName; got != typed {
		t.Errorf("Get line = %q, want %q", got, typed)
	}
	var stored string
	if err := pool.QueryRow(context.Background(), `SELECT raw_text FROM recipe_ingredients WHERE recipe_id = $1`, recipe.ID).Scan(&stored); err != nil {
		t.Fatalf("reading raw_text: %v", err)
	}
	if stored != typed {
		t.Errorf("stored raw_text = %q, want %q", stored, typed)
	}
	var canonical string
	if err := pool.QueryRow(context.Background(),
		`SELECT i.name FROM recipe_ingredients ri JOIN ingredients i ON i.id = ri.ingredient_id WHERE ri.recipe_id = $1`, recipe.ID,
	).Scan(&canonical); err != nil {
		t.Fatalf("reading ingredient name: %v", err)
	}
	if canonical != typed {
		t.Errorf("ingredients.name = %q, want %q (unchanged fallback: a new ingredient is still named from the typed text)", canonical, typed)
	}
}

func TestCreate_ALinkedIngredientKeepsItsCanonicalNameSeparateFromTheTypedText(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)

	canonical := "garlic-" + uuid.New().String()
	var canonicalID uuid.UUID
	if err := pool.QueryRow(context.Background(), `INSERT INTO ingredients (name) VALUES ($1) RETURNING id`, canonical).Scan(&canonicalID); err != nil {
		t.Fatalf("seeding ingredient: %v", err)
	}

	typed := "garlic cloves, roasted-" + uuid.New().String()
	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title: "Roasted garlic", Instructions: []string{"Roast."}, Servings: 2, MealTypes: []string{"dinner"},
		Ingredients: []IngredientInput{{IngredientID: &canonicalID, IngredientName: typed, Quantity: 10, Unit: "gram"}},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	if got := recipe.Ingredients[0].IngredientName; got != typed {
		t.Errorf("Create response line = %q, want the typed text %q, not the canonical name", got, typed)
	}
	fetched, err := svc.Get(context.Background(), userID, recipe.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got := fetched.Ingredients[0].IngredientName; got != typed {
		t.Errorf("Get line = %q, want %q", got, typed)
	}

	// The link and the canonical name are untouched, and no ingredient was made for the typed text.
	var linkedID uuid.UUID
	var name string
	if err := pool.QueryRow(context.Background(),
		`SELECT ri.ingredient_id, i.name FROM recipe_ingredients ri JOIN ingredients i ON i.id = ri.ingredient_id WHERE ri.recipe_id = $1`, recipe.ID,
	).Scan(&linkedID, &name); err != nil {
		t.Fatalf("reading link: %v", err)
	}
	if linkedID != canonicalID || name != canonical {
		t.Errorf("linked to %v %q, want %v %q", linkedID, name, canonicalID, canonical)
	}
	var created int
	pool.QueryRow(context.Background(), `SELECT count(*) FROM ingredients WHERE name = $1`, typed).Scan(&created)
	if created != 0 {
		t.Errorf("an ingredient named %q was created; a linked line must reuse the confirmed one", typed)
	}
}

func TestCreate_ALinkedIngredientWithNoTypedTextFallsBackToItsCanonicalName(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)

	canonical := "flour-" + uuid.New().String()
	var canonicalID uuid.UUID
	if err := pool.QueryRow(context.Background(), `INSERT INTO ingredients (name) VALUES ($1) RETURNING id`, canonical).Scan(&canonicalID); err != nil {
		t.Fatalf("seeding ingredient: %v", err)
	}

	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title: "Bread", Instructions: []string{"Bake."}, Servings: 2, MealTypes: []string{"dinner"},
		Ingredients: []IngredientInput{{IngredientID: &canonicalID, Quantity: 500, Unit: "gram"}},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	if got := recipe.Ingredients[0].IngredientName; got != canonical {
		t.Errorf("line = %q, want the canonical name %q (there was no typed text)", got, canonical)
	}
	var stored string
	pool.QueryRow(context.Background(), `SELECT raw_text FROM recipe_ingredients WHERE recipe_id = $1`, recipe.ID).Scan(&stored)
	if stored != canonical {
		t.Errorf("stored raw_text = %q, want %q; it must never be empty", stored, canonical)
	}
}

func TestGet_KeepsShowingTheRecipesOwnTextAfterTheIngredientIsRenamed(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)

	typed := "garlic cloves, minced-" + uuid.New().String()
	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title: "Garlic", Instructions: []string{"Mince."}, Servings: 1, MealTypes: []string{"dinner"},
		Ingredients: []IngredientInput{{IngredientName: typed, Quantity: 5, Unit: "gram"}},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	// A later normalization pass (or a rename) changes the matching name.
	renamed := "garlic-" + uuid.New().String()
	if _, err := pool.Exec(context.Background(),
		`UPDATE ingredients SET name = $1 WHERE id = (SELECT ingredient_id FROM recipe_ingredients WHERE recipe_id = $2)`, renamed, recipe.ID,
	); err != nil {
		t.Fatalf("renaming ingredient: %v", err)
	}

	fetched, err := svc.Get(context.Background(), userID, recipe.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got := fetched.Ingredients[0].IngredientName; got != typed {
		t.Errorf("line after rename = %q, want the recipe's own text %q", got, typed)
	}
}

func TestUpdate_ReplacesTheStoredLineText(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)

	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title: "Garlic", Instructions: []string{"Mince."}, Servings: 1, MealTypes: []string{"dinner"},
		Ingredients: []IngredientInput{{IngredientName: "first-" + uuid.New().String(), Quantity: 5, Unit: "gram"}},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	next := "second, chopped-" + uuid.New().String()
	updated, err := svc.Update(context.Background(), userID, recipe.ID, CreateInput{
		Title: "Garlic", Instructions: []string{"Mince."}, Servings: 1, MealTypes: []string{"dinner"},
		Ingredients: []IngredientInput{{IngredientName: next, Quantity: 5, Unit: "gram"}},
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got := updated.Ingredients[0].IngredientName; got != next {
		t.Errorf("Update response line = %q, want %q", got, next)
	}
	var stored string
	pool.QueryRow(context.Background(), `SELECT raw_text FROM recipe_ingredients WHERE recipe_id = $1`, recipe.ID).Scan(&stored)
	if stored != next {
		t.Errorf("stored raw_text = %q, want %q", stored, next)
	}
}
