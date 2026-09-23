package recipes

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"tablewise/backend/internal/auth"
)

var testJWTSecret = []byte("test-secret")

// errorResponse decodes the {"error": {"code", "message"}} shape auth.WriteError
// writes -- a local copy for test assertions, not a reuse of any production type.
type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func newTestHandler(t *testing.T) (*Handler, *Service, uuid.UUID) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	return NewHandler(svc), svc, userID
}

// withUser signs a real access token for userID and runs the request through
// the same auth.RequireAuth middleware production traffic goes through, so
// handler tests exercise the actual context-population path rather than a
// test-only shortcut.
func withUser(req *http.Request, userID uuid.UUID) *http.Request {
	token, err := auth.GenerateAccessToken(testJWTSecret, userID, 15*time.Minute)
	if err != nil {
		panic(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	var captured *http.Request
	auth.RequireAuth(testJWTSecret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = r
	})).ServeHTTP(httptest.NewRecorder(), req)
	return captured
}

func TestCreateHandler_ValidBodyReturns201(t *testing.T) {
	handler, _, userID := newTestHandler(t)

	body, _ := json.Marshal(map[string]interface{}{
		"title":        "Pancakes",
		"instructions": []string{"Mix and fry."},
		"servings":     4,
		"mealTypes":    []string{"breakfast"},
		"ingredients": []map[string]interface{}{
			{"ingredientName": "flour", "quantity": 2, "unit": "cup"},
		},
	})
	req := withUser(httptest.NewRequest(http.MethodPost, "/api/v1/recipes", bytes.NewReader(body)), userID)
	rec := httptest.NewRecorder()

	handler.Create(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body = %s", rec.Code, rec.Body.String())
	}

	var resp recipeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	cleanupRecipe(t, testPool(t), uuid.MustParse(resp.ID))

	if resp.Title != "Pancakes" {
		t.Errorf("Title = %q, want %q", resp.Title, "Pancakes")
	}
	if len(resp.Ingredients) != 1 {
		t.Errorf("Ingredients = %v, want 1 entry", resp.Ingredients)
	}
}

func TestCreateHandler_ValidationErrorReturns400(t *testing.T) {
	handler, _, userID := newTestHandler(t)

	body, _ := json.Marshal(map[string]interface{}{
		"instructions": []string{"Mix and fry."},
		"servings":     4,
		"mealTypes":    []string{"breakfast"},
		"ingredients":  []map[string]interface{}{{"ingredientName": "flour", "quantity": 2, "unit": "cup"}},
	})
	req := withUser(httptest.NewRequest(http.MethodPost, "/api/v1/recipes", bytes.NewReader(body)), userID)
	rec := httptest.NewRecorder()

	handler.Create(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
	}
}

func TestListHandler_ReturnsRecipesForUser(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	recipe := createTestRecipe(t, pool, svc, userID, []string{"lunch"})

	req := withUser(httptest.NewRequest(http.MethodGet, "/api/v1/recipes", nil), userID)
	rec := httptest.NewRecorder()

	handler.List(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}

	var resp []recipeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	found := false
	for _, r := range resp {
		if r.ID == recipe.ID.String() {
			found = true
		}
	}
	if !found {
		t.Error("List response missing the created recipe")
	}
}

func TestListHandler_FiltersByMealTypeQueryParam(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	breakfast := createTestRecipe(t, pool, svc, userID, []string{"breakfast"})
	dinner := createTestRecipe(t, pool, svc, userID, []string{"dinner"})

	req := withUser(httptest.NewRequest(http.MethodGet, "/api/v1/recipes?mealType=breakfast", nil), userID)
	rec := httptest.NewRecorder()

	handler.List(rec, req)

	var resp []recipeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}

	// The shared dev/test DB also has real starter recipes tagged
	// breakfast, so assert membership rather than an exact count.
	var foundBreakfast, foundDinner bool
	for _, r := range resp {
		if r.ID == breakfast.ID.String() {
			foundBreakfast = true
		}
		if r.ID == dinner.ID.String() {
			foundDinner = true
		}
	}
	if !foundBreakfast {
		t.Error("List(mealType=breakfast) missing the breakfast recipe")
	}
	if foundDinner {
		t.Error("List(mealType=breakfast) should not include the dinner recipe")
	}
}

func TestGetHandler_UnknownIDReturns404(t *testing.T) {
	handler, _, userID := newTestHandler(t)

	req := withUser(httptest.NewRequest(http.MethodGet, "/api/v1/recipes/"+uuid.New().String(), nil), userID)
	req.SetPathValue("id", uuid.New().String())
	rec := httptest.NewRecorder()

	handler.Get(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body = %s", rec.Code, rec.Body.String())
	}
}

func TestGetHandler_OwnRecipeReturns200(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	recipe := createTestRecipe(t, pool, svc, userID, []string{"lunch"})

	req := withUser(httptest.NewRequest(http.MethodGet, "/api/v1/recipes/"+recipe.ID.String(), nil), userID)
	req.SetPathValue("id", recipe.ID.String())
	rec := httptest.NewRecorder()

	handler.Get(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
}

func TestUpdateHandler_NonOwnerReturns403(t *testing.T) {
	handler, svc, userA := newTestHandler(t)
	pool := testPool(t)
	userB := createTestUser(t, pool)
	recipe := createTestRecipe(t, pool, svc, userA, []string{"lunch"})

	body, _ := json.Marshal(map[string]interface{}{
		"title":        "Hijacked",
		"instructions": []string{"N/A"},
		"servings":     1,
		"mealTypes":    []string{"lunch"},
		"ingredients":  []map[string]interface{}{{"ingredientName": "salt", "quantity": 1, "unit": "cup"}},
	})
	req := withUser(httptest.NewRequest(http.MethodPut, "/api/v1/recipes/"+recipe.ID.String(), bytes.NewReader(body)), userB)
	req.SetPathValue("id", recipe.ID.String())
	rec := httptest.NewRecorder()

	handler.Update(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body = %s", rec.Code, rec.Body.String())
	}
}

func TestUpdateHandler_OwnerValidBodyReturns200(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	recipe := createTestRecipe(t, pool, svc, userID, []string{"lunch"})

	body, _ := json.Marshal(map[string]interface{}{
		"title":        "Renamed",
		"instructions": []string{"New steps."},
		"servings":     2,
		"mealTypes":    []string{"dinner"},
		"ingredients":  []map[string]interface{}{{"ingredientName": "pepper", "quantity": 1, "unit": "cup"}},
	})
	req := withUser(httptest.NewRequest(http.MethodPut, "/api/v1/recipes/"+recipe.ID.String(), bytes.NewReader(body)), userID)
	req.SetPathValue("id", recipe.ID.String())
	rec := httptest.NewRecorder()

	handler.Update(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	var resp recipeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.Title != "Renamed" {
		t.Errorf("Title = %q, want %q", resp.Title, "Renamed")
	}
}

func TestDeleteHandler_OwnerReturns204(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	recipe := createTestRecipe(t, pool, svc, userID, []string{"lunch"})

	req := withUser(httptest.NewRequest(http.MethodDelete, "/api/v1/recipes/"+recipe.ID.String(), nil), userID)
	req.SetPathValue("id", recipe.ID.String())
	rec := httptest.NewRecorder()

	handler.Delete(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body = %s", rec.Code, rec.Body.String())
	}

	_, err := svc.Get(context.Background(), userID, recipe.ID)
	if err == nil {
		t.Error("recipe should no longer exist after Delete")
	}
}

func TestDeleteHandler_RecipeInUseReturns409(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	recipe := createTestRecipe(t, pool, svc, userID, []string{"lunch"})

	var planID uuid.UUID
	err := pool.QueryRow(context.Background(),
		`INSERT INTO weekly_plans (user_id, household_id, week_start_date)
		 VALUES ($1, (SELECT household_id FROM household_members WHERE user_id = $1), '2026-01-05') RETURNING id`,
		userID,
	).Scan(&planID)
	if err != nil {
		t.Fatalf("seeding weekly plan: %v", err)
	}
	_, err = pool.Exec(context.Background(),
		`INSERT INTO plan_slots (weekly_plan_id, day_of_week, meal_type, recipe_id) VALUES ($1, 0, 'lunch', $2)`,
		planID, recipe.ID,
	)
	if err != nil {
		t.Fatalf("seeding plan slot: %v", err)
	}

	req := withUser(httptest.NewRequest(http.MethodDelete, "/api/v1/recipes/"+recipe.ID.String(), nil), userID)
	req.SetPathValue("id", recipe.ID.String())
	rec := httptest.NewRecorder()

	handler.Delete(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body = %s", rec.Code, rec.Body.String())
	}

	if _, err := svc.Get(context.Background(), userID, recipe.ID); err != nil {
		t.Errorf("recipe should still exist after a blocked delete, Get returned: %v", err)
	}
}

func TestDeleteHandler_NonOwnerReturns403(t *testing.T) {
	handler, svc, userA := newTestHandler(t)
	pool := testPool(t)
	userB := createTestUser(t, pool)
	recipe := createTestRecipe(t, pool, svc, userA, []string{"lunch"})

	req := withUser(httptest.NewRequest(http.MethodDelete, "/api/v1/recipes/"+recipe.ID.String(), nil), userB)
	req.SetPathValue("id", recipe.ID.String())
	rec := httptest.NewRecorder()

	handler.Delete(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body = %s", rec.Code, rec.Body.String())
	}
}

// newTestImportHandler builds a Handler whose importer allows loopback
// targets, so tests can point it at an httptest.Server. Production wiring
// (NewHandler) always uses the real, SSRF-guarded importer -- never this.
func newTestImportHandler(t *testing.T) (*Handler, uuid.UUID) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	return &Handler{svc: svc, imp: newImporterForTest()}, userID
}

func TestImportHandler_ValidRecipeReturns201(t *testing.T) {
	handler, userID := newTestImportHandler(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><head><script type="application/ld+json">
		{"@type": "Recipe", "name": "Imported Waffles", "recipeYield": "3",
		 "recipeIngredient": ["2 cups flour"], "recipeInstructions": ["Mix.", "Cook."]}
		</script></head></html>`))
	}))
	defer server.Close()

	body, _ := json.Marshal(map[string]interface{}{"url": server.URL})
	req := withUser(httptest.NewRequest(http.MethodPost, "/api/v1/recipes/import", bytes.NewReader(body)), userID)
	rec := httptest.NewRecorder()

	handler.Import(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body = %s", rec.Code, rec.Body.String())
	}
	var resp recipeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	cleanupRecipe(t, testPool(t), uuid.MustParse(resp.ID))

	if resp.Title != "Imported Waffles" {
		t.Errorf("Title = %q, want %q", resp.Title, "Imported Waffles")
	}
	if resp.SourceType != "imported" {
		t.Errorf("SourceType = %q, want %q", resp.SourceType, "imported")
	}
	if resp.SourceURL == nil || *resp.SourceURL != server.URL {
		t.Errorf("SourceURL = %v, want %q", resp.SourceURL, server.URL)
	}
}

func TestImportHandler_NoRecipeFoundReturns422(t *testing.T) {
	handler, userID := newTestImportHandler(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><body>no recipe here</body></html>`))
	}))
	defer server.Close()

	body, _ := json.Marshal(map[string]interface{}{"url": server.URL})
	req := withUser(httptest.NewRequest(http.MethodPost, "/api/v1/recipes/import", bytes.NewReader(body)), userID)
	rec := httptest.NewRecorder()

	handler.Import(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422; body = %s", rec.Code, rec.Body.String())
	}

	var resp errorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.Error.Message == "" {
		t.Error("expected a non-empty error message")
	}
}

func TestImportHandler_FetchFailureReturns422WithGenericMessage(t *testing.T) {
	handler, userID := newTestImportHandler(t)

	// A production (non-test) handler always blocks loopback -- this
	// exercises that same fetch-failure path via a bad port on a real host
	// instead, so the test doesn't depend on the loopback override.
	body, _ := json.Marshal(map[string]interface{}{"url": "http://127.0.0.1:1"})
	req := withUser(httptest.NewRequest(http.MethodPost, "/api/v1/recipes/import", bytes.NewReader(body)), userID)
	rec := httptest.NewRecorder()

	handler.Import(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422; body = %s", rec.Code, rec.Body.String())
	}
	var resp errorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.Error.Message != fetchFailedMessage {
		t.Errorf("Error.Message = %q, want %q", resp.Error.Message, fetchFailedMessage)
	}
}

func TestImportHandler_InvalidBodyReturns400(t *testing.T) {
	handler, userID := newTestImportHandler(t)

	req := withUser(httptest.NewRequest(http.MethodPost, "/api/v1/recipes/import", bytes.NewReader([]byte("not json"))), userID)
	rec := httptest.NewRecorder()

	handler.Import(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
	}
}
