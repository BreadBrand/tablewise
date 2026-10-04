package plans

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

func TestGetWeekHandler_ReturnsPlanForRequestedWeek(t *testing.T) {
	handler, _, userID := newTestHandler(t)

	req := withUser(httptest.NewRequest(http.MethodGet, "/api/v1/plans?weekStart=2026-09-06", nil), userID)
	rec := httptest.NewRecorder()
	handler.Plans(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	var resp weeklyPlanResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.WeekStartDate != "2026-09-06" {
		t.Errorf("WeekStartDate = %q, want 2026-09-06", resp.WeekStartDate)
	}
	if resp.Slots == nil {
		t.Error("Slots = nil, want an empty slice")
	}
}

func TestGetWeekHandler_InvalidDateReturns400(t *testing.T) {
	handler, _, userID := newTestHandler(t)

	req := withUser(httptest.NewRequest(http.MethodGet, "/api/v1/plans?weekStart=not-a-date", nil), userID)
	rec := httptest.NewRecorder()
	handler.Plans(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
	}
}

func TestListWeeksHandler_ReturnsSummariesWhenWeekStartIsOmitted(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	if _, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06")); err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	req := withUser(httptest.NewRequest(http.MethodGet, "/api/v1/plans", nil), userID)
	rec := httptest.NewRecorder()
	handler.Plans(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	var resp []weeklyPlanSummaryResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	found := false
	for _, w := range resp {
		if w.WeekStartDate == "2026-09-06" {
			found = true
		}
	}
	if !found {
		t.Errorf("ListWeeks response %+v missing the created week", resp)
	}
}

func TestAddSlotHandler_ValidBodyReturns201(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")

	body, _ := json.Marshal(map[string]interface{}{
		"dayOfWeek": 1, "mealType": "breakfast", "slotOrder": 0,
		"recipeId": recipeID.String(), "servingsMultiplier": 1,
	})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/plans/x/slots", bytes.NewReader(body)), userID),
		map[string]string{"id": plan.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.AddSlot(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body = %s", rec.Code, rec.Body.String())
	}
	var resp slotResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.Recipe.Title != "Oatmeal" {
		t.Errorf("Recipe.Title = %q, want Oatmeal", resp.Recipe.Title)
	}
}

func TestAddSlotHandler_IsLeftoverRoundTrips(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Chili")

	body, _ := json.Marshal(map[string]interface{}{
		"dayOfWeek": 1, "mealType": "dinner", "slotOrder": 0,
		"recipeId": recipeID.String(), "servingsMultiplier": 1, "isLeftover": true,
	})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/plans/x/slots", bytes.NewReader(body)), userID),
		map[string]string{"id": plan.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.AddSlot(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body = %s", rec.Code, rec.Body.String())
	}
	var resp slotResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if !resp.IsLeftover {
		t.Error("response IsLeftover = false, want true")
	}
}

func TestAddSlotHandler_ValidationErrorReturns400(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")

	body, _ := json.Marshal(map[string]interface{}{
		"dayOfWeek": 9, "mealType": "breakfast", "recipeId": recipeID.String(), "servingsMultiplier": 1,
	})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/plans/x/slots", bytes.NewReader(body)), userID),
		map[string]string{"id": plan.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.AddSlot(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
	}
}

func TestAddSlotHandler_ForbiddenReturns403(t *testing.T) {
	handler, svc, userA := newTestHandler(t)
	pool := testPool(t)
	userB := createTestUser(t, pool)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userA, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userB, "manual", "Oatmeal")

	body, _ := json.Marshal(map[string]interface{}{
		"dayOfWeek": 1, "mealType": "breakfast", "recipeId": recipeID.String(), "servingsMultiplier": 1,
	})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/plans/x/slots", bytes.NewReader(body)), userB),
		map[string]string{"id": plan.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.AddSlot(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body = %s", rec.Code, rec.Body.String())
	}
}

func TestUpdateSlotHandler_ValidBodyReturns200(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	slot, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	body, _ := json.Marshal(map[string]interface{}{"servingsMultiplier": 3})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPut, "/api/v1/plans/x/slots/y", bytes.NewReader(body)), userID),
		map[string]string{"id": plan.ID.String(), "slotId": slot.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.UpdateSlot(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	var resp slotResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.ServingsMultiplier != 3 {
		t.Errorf("ServingsMultiplier = %v, want 3", resp.ServingsMultiplier)
	}
}

func TestMoveSlotHandler_ValidBodyReturns200(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	slot, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	body, _ := json.Marshal(map[string]interface{}{"dayOfWeek": 3, "mealType": "dinner", "slotOrder": 1})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPut, "/api/v1/plans/x/slots/y/move", bytes.NewReader(body)), userID),
		map[string]string{"id": plan.ID.String(), "slotId": slot.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.MoveSlot(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	var resp slotResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.DayOfWeek == nil || *resp.DayOfWeek != 3 || resp.MealType == nil || *resp.MealType != "dinner" || resp.SlotOrder != 1 {
		t.Errorf("resp = %+v, want DayOfWeek=3 MealType=dinner SlotOrder=1", resp)
	}
}

func TestMoveSlotHandler_InvalidMealTypeReturns400(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	slot, _ := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	})

	body, _ := json.Marshal(map[string]interface{}{"dayOfWeek": 3, "mealType": "brunch", "slotOrder": 0})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPut, "/api/v1/plans/x/slots/y/move", bytes.NewReader(body)), userID),
		map[string]string{"id": plan.ID.String(), "slotId": slot.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.MoveSlot(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
	}
}

func TestRemoveSlotHandler_Returns204(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	slot, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodDelete, "/api/v1/plans/x/slots/y", nil), userID),
		map[string]string{"id": plan.ID.String(), "slotId": slot.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.RemoveSlot(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body = %s", rec.Code, rec.Body.String())
	}
}

func TestResetWeekHandler_Returns204AndClearsSlots(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	if _, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	}); err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodDelete, "/api/v1/plans/x/slots", nil), userID),
		map[string]string{"id": plan.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.ResetWeek(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body = %s", rec.Code, rec.Body.String())
	}

	reloaded, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek (reload) returned error: %v", err)
	}
	if len(reloaded.Slots) != 0 {
		t.Errorf("plan.Slots after ResetWeek = %v, want empty", reloaded.Slots)
	}
}

func TestAddSlotHandler_ListPlanSlotComesBackWithNullDayAndMeal(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	plan := newListPlan(t, svc, userID)
	recipeID := createTestRecipe(t, svc.pool, &userID, "manual", "Chili")

	body, _ := json.Marshal(map[string]any{"recipeId": recipeID.String(), "slotOrder": 0, "servingsMultiplier": 1})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/plans/"+plan.ID.String()+"/slots", bytes.NewReader(body)), userID),
		map[string]string{"id": plan.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.AddSlot(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body = %s", rec.Code, rec.Body.String())
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if string(raw["dayOfWeek"]) != "null" || string(raw["mealType"]) != "null" {
		t.Errorf("dayOfWeek = %s, mealType = %s, want null and null", raw["dayOfWeek"], raw["mealType"])
	}
}

func TestAddSlotHandler_DayWithoutMealIs400(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, time.Date(2026, 9, 6, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, svc.pool, &userID, "manual", "Oatmeal")

	body, _ := json.Marshal(map[string]any{"dayOfWeek": 2, "recipeId": recipeID.String(), "servingsMultiplier": 1})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/plans/"+plan.ID.String()+"/slots", bytes.NewReader(body)), userID),
		map[string]string{"id": plan.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.AddSlot(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
	}
}

func TestAddSlotHandler_NoDayOrMealOnAGridWeekIs400(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, time.Date(2026, 9, 6, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, svc.pool, &userID, "manual", "Oatmeal")

	body, _ := json.Marshal(map[string]any{"recipeId": recipeID.String(), "servingsMultiplier": 1})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/plans/"+plan.ID.String()+"/slots", bytes.NewReader(body)), userID),
		map[string]string{"id": plan.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.AddSlot(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
	}
}

func addRecipesRequestFor(userID, planID uuid.UUID, body map[string]any) *http.Request {
	payload, _ := json.Marshal(body)
	return withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/plans/"+planID.String()+"/recipes", bytes.NewReader(payload)), userID),
		map[string]string{"id": planID.String()},
	)
}

func TestAddRecipesHandler_ReturnsTheNewSlotsInOrder(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	plan := newListPlan(t, svc, userID)
	chili := createTestRecipe(t, svc.pool, &userID, "manual", "Chili")
	tacos := createTestRecipe(t, svc.pool, &userID, "manual", "Tacos")

	rec := httptest.NewRecorder()
	handler.AddRecipes(rec, addRecipesRequestFor(userID, plan.ID, map[string]any{
		"recipeIds": []string{tacos.String(), chili.String()},
	}))

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body = %s", rec.Code, rec.Body.String())
	}
	var resp []map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if len(resp) != 2 {
		t.Fatalf("response has %d slots, want 2", len(resp))
	}
	if string(resp[0]["dayOfWeek"]) != "null" || string(resp[0]["slotOrder"]) != "0" || string(resp[1]["slotOrder"]) != "1" {
		t.Errorf("slots = %s, want unscheduled with orders 0 and 1", rec.Body.String())
	}
	var first slotRecipeResponse
	if err := json.Unmarshal(resp[0]["recipe"], &first); err != nil || first.Title != "Tacos" {
		t.Errorf("first recipe = %s, want Tacos", resp[0]["recipe"])
	}
}

func TestAddRecipesHandler_RejectsBadInput(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	plan := newListPlan(t, svc, userID)

	cases := map[string]map[string]any{
		"empty list":     {"recipeIds": []string{}},
		"missing list":   {},
		"not a uuid":     {"recipeIds": []string{"nope"}},
		"unknown recipe": {"recipeIds": []string{uuid.New().String()}},
	}
	for name, body := range cases {
		rec := httptest.NewRecorder()
		handler.AddRecipes(rec, addRecipesRequestFor(userID, plan.ID, body))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400; body = %s", name, rec.Code, rec.Body.String())
		}
	}
}

func TestAddRecipesHandler_GridWeekIs400(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, svc.pool, &userID, "manual", "Oatmeal")

	rec := httptest.NewRecorder()
	handler.AddRecipes(rec, addRecipesRequestFor(userID, plan.ID, map[string]any{"recipeIds": []string{recipeID.String()}}))

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
	}
}

func TestAddRecipesHandler_AnotherUsersPlanIs403(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	plan := newListPlan(t, svc, userID)
	otherUser := createTestUser(t, svc.pool)
	recipeID := createTestRecipe(t, svc.pool, &otherUser, "manual", "Chili")

	rec := httptest.NewRecorder()
	handler.AddRecipes(rec, addRecipesRequestFor(otherUser, plan.ID, map[string]any{"recipeIds": []string{recipeID.String()}}))

	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403; body = %s", rec.Code, rec.Body.String())
	}
}

func TestGetWeekHandler_IncludesModeAndLock(t *testing.T) {
	handler, _, userID := newTestHandler(t)

	req := withUser(httptest.NewRequest(http.MethodGet, "/api/v1/plans?weekStart=2026-09-06", nil), userID)
	rec := httptest.NewRecorder()
	handler.Plans(rec, req)

	var resp weeklyPlanResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.Mode != ModeGrid || resp.ModeLocked {
		t.Errorf("mode = %q locked = %v, want grid and false", resp.Mode, resp.ModeLocked)
	}
}

func putMode(t *testing.T, handler *Handler, userID uuid.UUID, planID uuid.UUID, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPut, "/api/v1/plans/"+planID.String()+"/mode", bytes.NewReader(raw)), userID),
		map[string]string{"id": planID.String()},
	)
	rec := httptest.NewRecorder()
	handler.SetMode(rec, req)
	return rec
}

func TestSetModeHandler_ChangesAnEmptyWeek(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, time.Date(2026, 9, 6, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	rec := putMode(t, handler, userID, plan.ID, map[string]any{"mode": "list"})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	var resp weeklyPlanResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.Mode != "list" || resp.ModeLocked {
		t.Errorf("mode = %q locked = %v, want list and false", resp.Mode, resp.ModeLocked)
	}
}

func TestSetModeHandler_LockedWeekWithoutClearIs409(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, time.Date(2026, 9, 6, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, svc.pool, &userID, "manual", "Oatmeal")
	if _, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 0, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	}); err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	rec := putMode(t, handler, userID, plan.ID, map[string]any{"mode": "list"})

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body = %s", rec.Code, rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("plan_not_empty")) {
		t.Errorf("body = %s, want error code plan_not_empty", rec.Body.String())
	}
}

func TestSetModeHandler_UnknownModeIs400(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, time.Date(2026, 9, 6, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	rec := putMode(t, handler, userID, plan.ID, map[string]any{"mode": "table"})

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
	}
}

func TestPreferencesHandler_RoundTrips(t *testing.T) {
	handler, _, userID := newTestHandler(t)

	getRec := httptest.NewRecorder()
	handler.Preferences(getRec, withUser(httptest.NewRequest(http.MethodGet, "/api/v1/preferences", nil), userID))
	if getRec.Code != http.StatusOK || !bytes.Contains(getRec.Body.Bytes(), []byte(`"planMode":"grid"`)) {
		t.Fatalf("GET = %d %s, want 200 with planMode grid", getRec.Code, getRec.Body.String())
	}

	body, _ := json.Marshal(map[string]any{"planMode": "list"})
	putRec := httptest.NewRecorder()
	handler.SetPreferences(putRec, withUser(httptest.NewRequest(http.MethodPut, "/api/v1/preferences", bytes.NewReader(body)), userID))
	if putRec.Code != http.StatusOK || !bytes.Contains(putRec.Body.Bytes(), []byte(`"planMode":"list"`)) {
		t.Fatalf("PUT = %d %s, want 200 with planMode list", putRec.Code, putRec.Body.String())
	}

	again := httptest.NewRecorder()
	handler.Preferences(again, withUser(httptest.NewRequest(http.MethodGet, "/api/v1/preferences", nil), userID))
	if !bytes.Contains(again.Body.Bytes(), []byte(`"planMode":"list"`)) {
		t.Errorf("GET after PUT = %s, want planMode list", again.Body.String())
	}
}

func TestPreferencesHandler_UnknownModeIs400(t *testing.T) {
	handler, _, userID := newTestHandler(t)

	body, _ := json.Marshal(map[string]any{"planMode": "table"})
	rec := httptest.NewRecorder()
	handler.SetPreferences(rec, withUser(httptest.NewRequest(http.MethodPut, "/api/v1/preferences", bytes.NewReader(body)), userID))

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
	}
}

func TestGetWeekHandler_IncludesWhetherAGroceryListExists(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, time.Date(2026, 9, 6, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	insertGroceryList(t, handler.svc.pool, plan.ID)

	req := withUser(httptest.NewRequest(http.MethodGet, "/api/v1/plans?weekStart=2026-09-06", nil), userID)
	rec := httptest.NewRecorder()
	handler.Plans(rec, req)

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if body["hasGroceryList"] != true {
		t.Errorf("hasGroceryList = %v, want true", body["hasGroceryList"])
	}
}
