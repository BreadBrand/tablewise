package recipes

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A recipe line links to an ingredient (the name grocery matching uses) but shows the recipe's own
// text. The edit form re-saves every line, so the response has to carry each line's ingredient id
// for the form to send back; otherwise saving re-resolves the line by its text and, once ingredient
// names are cleaned up, creates a new ingredient from that text and undoes the cleanup.

func seedIngredient(t *testing.T, pool *pgxpool.Pool, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `INSERT INTO ingredients (name) VALUES ($1) RETURNING id`, name).Scan(&id); err != nil {
		t.Fatalf("seeding ingredient: %v", err)
	}
	return id
}

func TestCreate_ReturnsEachLinesIngredientID(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)

	linkedName := "flour-" + uuid.New().String()
	linkedID := seedIngredient(t, pool, linkedName)
	newName := "saffron-" + uuid.New().String()

	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title: "Bread", Instructions: []string{"Bake."}, Servings: 2, MealTypes: []string{"dinner"},
		Ingredients: []IngredientInput{
			{IngredientID: &linkedID, IngredientName: linkedName, Quantity: 500, Unit: "gram"},
			{IngredientName: newName, Quantity: 1, Unit: "gram"},
		},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	if recipe.Ingredients[0].IngredientID != linkedID {
		t.Errorf("linked line id = %v, want %v", recipe.Ingredients[0].IngredientID, linkedID)
	}
	var createdID uuid.UUID
	pool.QueryRow(context.Background(), `SELECT id FROM ingredients WHERE name = $1`, newName).Scan(&createdID)
	if recipe.Ingredients[1].IngredientID != createdID || createdID == (uuid.UUID{}) {
		t.Errorf("new line id = %v, want the id of the ingredient created for it, %v", recipe.Ingredients[1].IngredientID, createdID)
	}
}

func TestGet_ReturnsTheLinkedIngredientIDWhileShowingTheRecipesOwnText(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)

	canonicalID := seedIngredient(t, pool, "garlic-"+uuid.New().String())
	typed := "garlic cloves, minced-" + uuid.New().String()
	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title: "Garlic", Instructions: []string{"Mince."}, Servings: 1, MealTypes: []string{"dinner"},
		Ingredients: []IngredientInput{{IngredientID: &canonicalID, IngredientName: typed, Quantity: 5, Unit: "gram"}},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	got, err := svc.Get(context.Background(), userID, recipe.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Ingredients[0].IngredientID != canonicalID {
		t.Errorf("Get id = %v, want the linked ingredient %v", got.Ingredients[0].IngredientID, canonicalID)
	}
	if got.Ingredients[0].IngredientName != typed {
		t.Errorf("Get text = %q, want the recipe's own text %q", got.Ingredients[0].IngredientName, typed)
	}
}

func TestUpdate_SendingBackTheReturnedLinesKeepsTheirLinks(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)

	canonicalID := seedIngredient(t, pool, "garlic-"+uuid.New().String())
	typed := "garlic cloves, minced-" + uuid.New().String()
	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title: "Garlic", Instructions: []string{"Mince."}, Servings: 1, MealTypes: []string{"dinner"},
		Ingredients: []IngredientInput{{IngredientID: &canonicalID, IngredientName: typed, Quantity: 5, Unit: "gram"}},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	// Later, ingredient names are cleaned up, so the ingredient no longer matches the line's text.
	cleaned := "garlic-clean-" + uuid.New().String()
	if _, err := pool.Exec(context.Background(), `UPDATE ingredients SET name = $1 WHERE id = $2`, cleaned, canonicalID); err != nil {
		t.Fatalf("renaming ingredient: %v", err)
	}

	// The edit form loads the recipe and saves it again without touching that line.
	loaded, err := svc.Get(context.Background(), userID, recipe.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	var resend []IngredientInput
	for _, line := range loaded.Ingredients {
		id := line.IngredientID
		resend = append(resend, IngredientInput{IngredientID: &id, IngredientName: line.IngredientName, Quantity: line.Quantity, Unit: line.Unit})
	}
	if _, err := svc.Update(context.Background(), userID, recipe.ID, CreateInput{
		Title: "Garlic", Instructions: []string{"Mince."}, Servings: 1, MealTypes: []string{"dinner"}, Ingredients: resend,
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	var linked uuid.UUID
	var raw string
	pool.QueryRow(context.Background(), `SELECT ingredient_id, raw_text FROM recipe_ingredients WHERE recipe_id = $1`, recipe.ID).Scan(&linked, &raw)
	if linked != canonicalID || raw != typed {
		t.Errorf("after re-saving: linked %v text %q, want %v %q", linked, raw, canonicalID, typed)
	}
	var created int
	pool.QueryRow(context.Background(), `SELECT count(*) FROM ingredients WHERE name = $1`, typed).Scan(&created)
	if created != 0 {
		t.Errorf("re-saving created an ingredient named %q; the link must have been kept", typed)
	}
}

func TestUpdate_WithoutTheIDTheSameSaveWouldRecreateTheNoisyIngredient(t *testing.T) {
	// The control for the test above: this is what the old form did and why the id must round-trip.
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)

	canonicalID := seedIngredient(t, pool, "garlic-"+uuid.New().String())
	typed := "garlic cloves, minced-" + uuid.New().String()
	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title: "Garlic", Instructions: []string{"Mince."}, Servings: 1, MealTypes: []string{"dinner"},
		Ingredients: []IngredientInput{{IngredientID: &canonicalID, IngredientName: typed, Quantity: 5, Unit: "gram"}},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)
	if _, err := pool.Exec(context.Background(), `UPDATE ingredients SET name = $1 WHERE id = $2`, "garlic-clean-"+uuid.New().String(), canonicalID); err != nil {
		t.Fatalf("renaming ingredient: %v", err)
	}

	if _, err := svc.Update(context.Background(), userID, recipe.ID, CreateInput{
		Title: "Garlic", Instructions: []string{"Mince."}, Servings: 1, MealTypes: []string{"dinner"},
		Ingredients: []IngredientInput{{IngredientName: typed, Quantity: 5, Unit: "gram"}}, // no id
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM ingredients WHERE name = $1`, typed) })

	var created int
	pool.QueryRow(context.Background(), `SELECT count(*) FROM ingredients WHERE name = $1`, typed).Scan(&created)
	if created != 1 {
		t.Errorf("ingredients named %q = %d, want 1: without the id the save re-resolves by text", typed, created)
	}
}

func TestToRecipeResponse_IncludesEachLinesIngredientID(t *testing.T) {
	id := uuid.New()
	body, err := json.Marshal(toRecipeResponse(Recipe{
		ID: uuid.New(), Title: "Bread",
		Ingredients: []RecipeIngredient{{IngredientID: id, IngredientName: "flour", Quantity: 2, Unit: "cup"}},
	}))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(body), `"ingredientId":"`+id.String()+`"`) {
		t.Errorf("response %s does not contain the line's ingredientId", body)
	}
}
