package recipes

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

type fakeIdentityQueue struct {
	enqueued [][]uuid.UUID
}

func (f *fakeIdentityQueue) Enqueue(ids []uuid.UUID) {
	f.enqueued = append(f.enqueued, ids)
}

func TestCreate_EnqueuesOnlyNewlyCreatedIngredients(t *testing.T) {
	pool := testPool(t)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)
	u := uuid.New().String()
	cleanupIngredientsLike(t, pool, "iq-%"+u+"%")
	existingName := "iq-existing-" + u

	plainSvc := NewService(pool)
	createWithIngredient(t, pool, plainSvc, userID, IngredientInput{IngredientName: existingName, Quantity: 1, Unit: "gram"})
	existing := ingredientIDByName(t, pool, existingName)

	queue := &fakeIdentityQueue{}
	svc := NewService(pool).WithIdentityQueue(queue)
	newName := "iq-new-" + u

	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title: "Queue test", InstructionsNotNeeded: true, Servings: 1, MealTypes: []string{"dinner"},
		Ingredients: []IngredientInput{
			{IngredientID: &existing, Quantity: 1, Unit: "gram"},
			{IngredientName: newName, Quantity: 1, Unit: "gram"},
		},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	if len(queue.enqueued) != 1 {
		t.Fatalf("Enqueue called %d times, want 1", len(queue.enqueued))
	}
	got := queue.enqueued[0]
	newID := ingredientIDByName(t, pool, newName)
	if len(got) != 1 || got[0] != newID {
		t.Errorf("enqueued %v, want exactly [%v] (only the newly-created ingredient)", got, newID)
	}
}

func TestCreate_NoNewIngredientsDoesNotEnqueue(t *testing.T) {
	pool := testPool(t)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)
	u := uuid.New().String()
	cleanupIngredientsLike(t, pool, "iq2-%"+u+"%")
	existingName := "iq2-existing-" + u

	plainSvc := NewService(pool)
	createWithIngredient(t, pool, plainSvc, userID, IngredientInput{IngredientName: existingName, Quantity: 1, Unit: "gram"})
	existing := ingredientIDByName(t, pool, existingName)

	queue := &fakeIdentityQueue{}
	svc := NewService(pool).WithIdentityQueue(queue)

	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title: "Queue test 2", InstructionsNotNeeded: true, Servings: 1, MealTypes: []string{"dinner"},
		Ingredients: []IngredientInput{{IngredientID: &existing, Quantity: 1, Unit: "gram"}},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	if len(queue.enqueued) != 0 {
		t.Errorf("Enqueue called %d times, want 0", len(queue.enqueued))
	}
}

func TestCreate_WithNoIdentityQueueConfiguredStillWorks(t *testing.T) {
	pool := testPool(t)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)
	u := uuid.New().String()
	cleanupIngredientsLike(t, pool, "iq3-%"+u+"%")
	svc := NewService(pool) // no WithIdentityQueue

	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title: "Queue test 3", InstructionsNotNeeded: true, Servings: 1, MealTypes: []string{"dinner"},
		Ingredients: []IngredientInput{{IngredientName: "iq3-new-" + u, Quantity: 1, Unit: "gram"}},
	})
	if err != nil {
		t.Fatalf("Create with no identity queue configured: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)
}
