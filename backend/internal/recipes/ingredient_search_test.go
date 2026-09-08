package recipes

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestSearchIngredients_MatchesSubstringCaseInsensitive(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)

	name := "search-test-flour-" + uuid.New().String()
	var id uuid.UUID
	err := pool.QueryRow(context.Background(), `INSERT INTO ingredients (name) VALUES ($1) RETURNING id`, name).Scan(&id)
	if err != nil {
		t.Fatalf("seeding ingredient: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM ingredients WHERE id = $1`, id)
	})

	results, err := svc.SearchIngredients(context.Background(), "FLOUR-"+name[len("search-test-flour-"):])
	if err != nil {
		t.Fatalf("SearchIngredients returned error: %v", err)
	}

	found := false
	for _, r := range results {
		if r.ID == id {
			found = true
			if r.Name != name {
				t.Errorf("Name = %q, want %q", r.Name, name)
			}
		}
	}
	if !found {
		t.Errorf("SearchIngredients did not return the seeded ingredient; got %+v", results)
	}
}

func TestSearchIngredients_EmptyQueryReturnsEmptyWithoutError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)

	results, err := svc.SearchIngredients(context.Background(), "")
	if err != nil {
		t.Fatalf("SearchIngredients returned error: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("SearchIngredients(\"\") = %v, want empty", results)
	}
}

func TestSearchIngredients_NoMatchReturnsEmpty(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)

	results, err := svc.SearchIngredients(context.Background(), "no-such-ingredient-"+uuid.New().String())
	if err != nil {
		t.Fatalf("SearchIngredients returned error: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("SearchIngredients(no match) = %v, want empty", results)
	}
}
