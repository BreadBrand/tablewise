package grocery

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

func newTestHandler(t *testing.T) (*Handler, *Service, uuid.UUID) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	return NewHandler(svc), svc, userID
}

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

func withPathValues(req *http.Request, values map[string]string) *http.Request {
	for k, v := range values {
		req.SetPathValue(k, v)
	}
	return req
}

func TestGenerateHandler_ReturnsCreatedList(t *testing.T) {
	handler, _, userID := newTestHandler(t)
	pool := testPool(t)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	ingredientID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	recipe := createTestRecipeWithIngredient(t, pool, userID, ingredientID, cupID, 1)
	addPlanSlot(t, pool, planID, recipe, 0, "breakfast", 1)

	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/plans/x/grocery-list", nil), userID),
		map[string]string{"planId": planID.String()},
	)
	rec := httptest.NewRecorder()
	handler.Generate(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body = %s", rec.Code, rec.Body.String())
	}
	var resp listResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if len(resp.Items) != 1 || resp.Items[0].Quantity != 1 {
		t.Errorf("resp.Items = %+v, want 1 item qty 1", resp.Items)
	}
	if resp.Status != "unresolved" {
		t.Errorf("Status = %q, want unresolved", resp.Status)
	}
}

func TestGetForPlanHandler_ReturnsNotFoundBeforeGenerate(t *testing.T) {
	handler, _, userID := newTestHandler(t)
	pool := testPool(t)
	planID := createTestWeek(t, pool, userID)

	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodGet, "/api/v1/plans/x/grocery-list", nil), userID),
		map[string]string{"planId": planID.String()},
	)
	rec := httptest.NewRecorder()
	handler.GetForPlan(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body = %s", rec.Code, rec.Body.String())
	}
}

func TestListAmbiguitiesHandler_ReturnsPairs(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	nameA, nameB := similarNamePair()
	ingA := createTestIngredient(t, pool, nameA)
	ingB := createTestIngredient(t, pool, nameB)
	recipeA := createTestRecipeWithIngredient(t, pool, userID, ingA, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, ingB, cupID, 1)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodGet, "/api/v1/grocery-lists/x/ambiguities", nil), userID),
		map[string]string{"id": list.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.ListAmbiguities(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	var resp []ambiguousPairResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if len(resp) != 1 {
		t.Fatalf("resp = %+v, want 1 pair", resp)
	}
}

func TestResolveAmbiguityHandler_ValidDecisionReturns204(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	nameA, nameB := similarNamePair()
	ingA := createTestIngredient(t, pool, nameA)
	ingB := createTestIngredient(t, pool, nameB)
	recipeA := createTestRecipeWithIngredient(t, pool, userID, ingA, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, ingB, cupID, 1)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)
	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	pairs, err := svc.ListAmbiguities(context.Background(), userID, list.ID)
	if err != nil || len(pairs) != 1 {
		t.Fatalf("setup: ListAmbiguities = %+v, %v", pairs, err)
	}

	body, _ := json.Marshal(map[string]string{"decision": "separate"})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/grocery-lists/x/ambiguities/y/resolve", bytes.NewReader(body)), userID),
		map[string]string{"id": list.ID.String(), "pairId": pairs[0].ID},
	)
	rec := httptest.NewRecorder()
	handler.ResolveAmbiguity(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body = %s", rec.Code, rec.Body.String())
	}
}

func TestResolveAmbiguityHandler_MergeWithKeepIngredientIDReturns204(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	nameA, nameB := similarNamePair()
	ingA := createTestIngredient(t, pool, nameA)
	ingB := createTestIngredient(t, pool, nameB)
	recipeA := createTestRecipeWithIngredient(t, pool, userID, ingA, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, ingB, cupID, 1)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)
	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	pairs, err := svc.ListAmbiguities(context.Background(), userID, list.ID)
	if err != nil || len(pairs) != 1 {
		t.Fatalf("setup: ListAmbiguities = %+v, %v", pairs, err)
	}

	body, _ := json.Marshal(map[string]string{"decision": "merge", "keepIngredientId": pairs[0].IngredientA.ID.String()})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/grocery-lists/x/ambiguities/y/resolve", bytes.NewReader(body)), userID),
		map[string]string{"id": list.ID.String(), "pairId": pairs[0].ID},
	)
	rec := httptest.NewRecorder()
	handler.ResolveAmbiguity(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body = %s", rec.Code, rec.Body.String())
	}

	reloaded, err := svc.GetForPlan(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("GetForPlan returned error: %v", err)
	}
	if len(reloaded.Items) != 1 || reloaded.Items[0].IngredientName != pairs[0].IngredientA.Name {
		t.Errorf("Items = %+v, want 1 line named %q", reloaded.Items, pairs[0].IngredientA.Name)
	}
}

func TestResolveAmbiguityHandler_MergeWithoutKeepIngredientIDReturns400(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	nameA, nameB := similarNamePair()
	ingA := createTestIngredient(t, pool, nameA)
	ingB := createTestIngredient(t, pool, nameB)
	recipeA := createTestRecipeWithIngredient(t, pool, userID, ingA, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, ingB, cupID, 1)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)
	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	pairs, err := svc.ListAmbiguities(context.Background(), userID, list.ID)
	if err != nil || len(pairs) != 1 {
		t.Fatalf("setup: ListAmbiguities = %+v, %v", pairs, err)
	}

	body, _ := json.Marshal(map[string]string{"decision": "merge"})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/grocery-lists/x/ambiguities/y/resolve", bytes.NewReader(body)), userID),
		map[string]string{"id": list.ID.String(), "pairId": pairs[0].ID},
	)
	rec := httptest.NewRecorder()
	handler.ResolveAmbiguity(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
	}
}

func TestListUnitConflictsHandler_ReturnsSplitIngredient(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	gramID := ensureUnit(t, pool, "gram", "g", "weight", 1)

	milk := createTestIngredient(t, pool, "milk "+uuid.New().String())
	recipeA := createTestRecipeWithIngredient(t, pool, userID, milk, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, milk, gramID, 50)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)
	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodGet, "/api/v1/grocery-lists/x/unit-conflicts", nil), userID),
		map[string]string{"id": list.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.ListUnitConflicts(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	var resp []unitConflictResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if len(resp) != 1 || resp[0].IngredientID != milk.String() {
		t.Fatalf("resp = %+v, want 1 conflict for %v", resp, milk)
	}
}

func TestResolveUnitConflictHandler_ValidRequestReturns204(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	gramID := ensureUnit(t, pool, "gram", "g", "weight", 1)

	milk := createTestIngredient(t, pool, "milk "+uuid.New().String())
	recipeA := createTestRecipeWithIngredient(t, pool, userID, milk, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, milk, gramID, 50)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)
	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	body, _ := json.Marshal(map[string]interface{}{
		"referenceUnit":  "cup",
		"referenceGrams": 240,
		"preferredUnit":  "gram",
	})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/grocery-lists/x/unit-conflicts/y/resolve", bytes.NewReader(body)), userID),
		map[string]string{"id": list.ID.String(), "ingredientId": milk.String()},
	)
	rec := httptest.NewRecorder()
	handler.ResolveUnitConflict(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body = %s", rec.Code, rec.Body.String())
	}

	reloaded, err := svc.GetForPlan(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("GetForPlan returned error: %v", err)
	}
	if len(reloaded.Items) != 1 || reloaded.Items[0].Unit != "gram" {
		t.Errorf("Items = %+v, want 1 combined gram line", reloaded.Items)
	}
}

func TestApproveHandler_ConflictWhenAmbiguitiesRemain(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	nameA, nameB := similarNamePair()
	ingA := createTestIngredient(t, pool, nameA)
	ingB := createTestIngredient(t, pool, nameB)
	recipeA := createTestRecipeWithIngredient(t, pool, userID, ingA, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, ingB, cupID, 1)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)
	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/grocery-lists/x/approve", nil), userID),
		map[string]string{"id": list.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.Approve(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body = %s", rec.Code, rec.Body.String())
	}
}

func TestApproveHandler_SucceedsReturns200(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	ingredientID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	recipe := createTestRecipeWithIngredient(t, pool, userID, ingredientID, cupID, 1)
	addPlanSlot(t, pool, planID, recipe, 0, "breakfast", 1)
	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/grocery-lists/x/approve", nil), userID),
		map[string]string{"id": list.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.Approve(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	var resp listResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.Status != "approved" {
		t.Errorf("Status = %q, want approved", resp.Status)
	}
}

func TestSetItemCheckedHandler_ReturnsUpdatedItem(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	ingredientID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	recipe := createTestRecipeWithIngredient(t, pool, userID, ingredientID, cupID, 1)
	addPlanSlot(t, pool, planID, recipe, 0, "breakfast", 1)
	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	body, _ := json.Marshal(map[string]bool{"isChecked": true})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPatch, "/api/v1/grocery-list-items/x", bytes.NewReader(body)), userID),
		map[string]string{"id": list.Items[0].ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.SetItemChecked(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	var resp itemResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if !resp.IsChecked {
		t.Error("IsChecked = false, want true")
	}
}

func TestAddManualItemHandler_ReturnsCreatedItem(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	planID := createTestWeek(t, pool, userID)
	ensureUnit(t, pool, "piece", "piece", "count", 1)
	if _, err := svc.Generate(context.Background(), userID, planID); err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	list, err := svc.GetForPlan(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("GetForPlan returned error: %v", err)
	}

	body, _ := json.Marshal(map[string]interface{}{"customName": "Paper Towels", "quantity": 2, "unit": "piece"})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/grocery-lists/x/items", bytes.NewReader(body)), userID),
		map[string]string{"id": list.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.AddManualItem(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body = %s", rec.Code, rec.Body.String())
	}
	var resp itemResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.IngredientName != "Paper Towels" || !resp.IsManual {
		t.Errorf("resp = %+v, want Paper Towels/manual", resp)
	}
}

func TestRemoveItemHandler_Returns204(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	planID := createTestWeek(t, pool, userID)
	if _, err := svc.Generate(context.Background(), userID, planID); err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	list, _ := svc.GetForPlan(context.Background(), userID, planID)
	item, err := svc.AddManualItem(context.Background(), userID, list.ID, "Napkins", 1, "")
	if err != nil {
		t.Fatalf("AddManualItem returned error: %v", err)
	}

	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodDelete, "/api/v1/grocery-list-items/x", nil), userID),
		map[string]string{"id": item.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.RemoveItem(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body = %s", rec.Code, rec.Body.String())
	}
}
