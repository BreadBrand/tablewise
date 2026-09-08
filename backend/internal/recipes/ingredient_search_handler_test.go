package recipes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

func TestSearchIngredientsHandler_ReturnsMatches(t *testing.T) {
	handler, _, userID := newTestHandler(t)
	pool := testPool(t)

	name := "handler-search-flour-" + uuid.New().String()
	var id uuid.UUID
	err := pool.QueryRow(context.Background(), `INSERT INTO ingredients (name) VALUES ($1) RETURNING id`, name).Scan(&id)
	if err != nil {
		t.Fatalf("seeding ingredient: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM ingredients WHERE id = $1`, id)
	})

	req := withUser(httptest.NewRequest(http.MethodGet, "/api/v1/ingredients/search?query="+name, nil), userID)
	rec := httptest.NewRecorder()

	handler.SearchIngredients(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}

	var resp []ingredientMatchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if len(resp) != 1 || resp[0].ID != id.String() || resp[0].Name != name {
		t.Errorf("response = %+v, want single match for %q", resp, name)
	}
}

func TestSearchIngredientsHandler_MissingQueryReturnsEmptyArray(t *testing.T) {
	handler, _, userID := newTestHandler(t)

	req := withUser(httptest.NewRequest(http.MethodGet, "/api/v1/ingredients/search", nil), userID)
	rec := httptest.NewRecorder()

	handler.SearchIngredients(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != "[]\n" {
		t.Errorf("body = %q, want an empty JSON array", rec.Body.String())
	}
}
