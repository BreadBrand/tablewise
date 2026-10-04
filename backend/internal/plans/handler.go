package plans

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"tablewise/backend/internal/auth"
)

const dateLayout = "2006-01-02"

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

type slotRecipeResponse struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type slotResponse struct {
	ID                 string             `json:"id"`
	DayOfWeek          *int               `json:"dayOfWeek"`
	MealType           *string            `json:"mealType"`
	SlotOrder          int                `json:"slotOrder"`
	Recipe             slotRecipeResponse `json:"recipe"`
	ServingsMultiplier float64            `json:"servingsMultiplier"`
	IsLeftover         bool               `json:"isLeftover"`
}

func toSlotResponse(s PlanSlot) slotResponse {
	resp := slotResponse{
		ID:                 s.ID.String(),
		SlotOrder:          s.SlotOrder,
		Recipe:             slotRecipeResponse{ID: s.Recipe.ID.String(), Title: s.Recipe.Title},
		ServingsMultiplier: s.ServingsMultiplier,
		IsLeftover:         s.IsLeftover,
	}
	if s.Scheduled {
		day, meal := s.DayOfWeek, s.MealType
		resp.DayOfWeek = &day
		resp.MealType = &meal
	}
	return resp
}

type weeklyPlanResponse struct {
	ID             string         `json:"id"`
	WeekStartDate  string         `json:"weekStartDate"`
	Mode           string         `json:"mode"`
	ModeLocked     bool           `json:"modeLocked"`
	HasGroceryList bool           `json:"hasGroceryList"`
	Slots          []slotResponse `json:"slots"`
}

func toWeeklyPlanResponse(p WeeklyPlan) weeklyPlanResponse {
	slots := make([]slotResponse, len(p.Slots))
	for i, s := range p.Slots {
		slots[i] = toSlotResponse(s)
	}
	return weeklyPlanResponse{
		ID:             p.ID.String(),
		WeekStartDate:  p.WeekStartDate.Format(dateLayout),
		Mode:           p.Mode,
		ModeLocked:     p.ModeLocked,
		HasGroceryList: p.HasGroceryList,
		Slots:          slots,
	}
}

type weeklyPlanSummaryResponse struct {
	ID            string `json:"id"`
	WeekStartDate string `json:"weekStartDate"`
}

func (h *Handler) Plans(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}

	raw := r.URL.Query().Get("weekStart")
	if raw == "" {
		h.listWeeks(w, r, userID)
		return
	}

	weekStart, err := time.Parse(dateLayout, raw)
	if err != nil {
		auth.WriteError(w, http.StatusBadRequest, "invalid_week_start", "weekStart must be YYYY-MM-DD")
		return
	}

	plan, err := h.svc.GetOrCreateWeek(r.Context(), userID, weekStart)
	if err != nil {
		auth.WriteInternalError(w, r, err)
		return
	}

	auth.WriteJSON(w, http.StatusOK, toWeeklyPlanResponse(plan))
}

func (h *Handler) listWeeks(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	weeks, err := h.svc.ListWeeks(r.Context(), userID)
	if err != nil {
		auth.WriteInternalError(w, r, err)
		return
	}

	responses := make([]weeklyPlanSummaryResponse, len(weeks))
	for i, wk := range weeks {
		responses[i] = weeklyPlanSummaryResponse{ID: wk.ID.String(), WeekStartDate: wk.WeekStartDate.Format(dateLayout)}
	}
	auth.WriteJSON(w, http.StatusOK, responses)
}

type addSlotRequest struct {
	DayOfWeek          *int    `json:"dayOfWeek"`
	MealType           *string `json:"mealType"`
	SlotOrder          int     `json:"slotOrder"`
	RecipeID           string  `json:"recipeId"`
	ServingsMultiplier float64 `json:"servingsMultiplier"`
	IsLeftover         bool    `json:"isLeftover"`
}

func (h *Handler) AddSlot(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}

	planID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		auth.WriteError(w, http.StatusNotFound, "not_found", "plan not found")
		return
	}

	var req addSlotRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		auth.WriteError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}
	recipeID, err := uuid.Parse(req.RecipeID)
	if err != nil {
		auth.WriteError(w, http.StatusBadRequest, "validation_error", "recipeId is not a valid UUID")
		return
	}

	multiplier := req.ServingsMultiplier
	if multiplier == 0 {
		multiplier = 1
	}

	unscheduled := req.DayOfWeek == nil && req.MealType == nil
	if !unscheduled && (req.DayOfWeek == nil || req.MealType == nil) {
		auth.WriteError(w, http.StatusBadRequest, "validation_error", "dayOfWeek and mealType must be given together or both left out")
		return
	}

	input := AddSlotInput{
		Unscheduled:        unscheduled,
		SlotOrder:          req.SlotOrder,
		RecipeID:           recipeID,
		ServingsMultiplier: multiplier,
		IsLeftover:         req.IsLeftover,
	}
	if !unscheduled {
		input.DayOfWeek = *req.DayOfWeek
		input.MealType = *req.MealType
	}

	slot, err := h.svc.AddSlot(r.Context(), userID, planID, input)
	if err != nil {
		writePlanError(w, r, err)
		return
	}

	auth.WriteJSON(w, http.StatusCreated, toSlotResponse(slot))
}

type addRecipesRequest struct {
	RecipeIDs          []string `json:"recipeIds"`
	ServingsMultiplier float64  `json:"servingsMultiplier"`
}

func (h *Handler) AddRecipes(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}

	planID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		auth.WriteError(w, http.StatusNotFound, "not_found", "plan not found")
		return
	}

	var req addRecipesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		auth.WriteError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}
	recipeIDs := make([]uuid.UUID, len(req.RecipeIDs))
	for i, raw := range req.RecipeIDs {
		recipeIDs[i], err = uuid.Parse(raw)
		if err != nil {
			auth.WriteError(w, http.StatusBadRequest, "validation_error", "recipeIds must all be valid UUIDs")
			return
		}
	}

	multiplier := req.ServingsMultiplier
	if multiplier == 0 {
		multiplier = 1
	}

	slots, err := h.svc.AddRecipes(r.Context(), userID, planID, AddRecipesInput{
		RecipeIDs:          recipeIDs,
		ServingsMultiplier: multiplier,
	})
	if err != nil {
		writePlanError(w, r, err)
		return
	}

	responses := make([]slotResponse, len(slots))
	for i, slot := range slots {
		responses[i] = toSlotResponse(slot)
	}
	auth.WriteJSON(w, http.StatusCreated, responses)
}

type updateSlotRequest struct {
	ServingsMultiplier float64 `json:"servingsMultiplier"`
}

func (h *Handler) UpdateSlot(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}

	planID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		auth.WriteError(w, http.StatusNotFound, "not_found", "plan not found")
		return
	}
	slotID, err := uuid.Parse(r.PathValue("slotId"))
	if err != nil {
		auth.WriteError(w, http.StatusNotFound, "not_found", "slot not found")
		return
	}

	var req updateSlotRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		auth.WriteError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	slot, err := h.svc.UpdateSlotServings(r.Context(), userID, planID, slotID, req.ServingsMultiplier)
	if err != nil {
		writePlanError(w, r, err)
		return
	}

	auth.WriteJSON(w, http.StatusOK, toSlotResponse(slot))
}

type moveSlotRequest struct {
	DayOfWeek int    `json:"dayOfWeek"`
	MealType  string `json:"mealType"`
	SlotOrder int    `json:"slotOrder"`
}

func (h *Handler) MoveSlot(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}

	planID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		auth.WriteError(w, http.StatusNotFound, "not_found", "plan not found")
		return
	}
	slotID, err := uuid.Parse(r.PathValue("slotId"))
	if err != nil {
		auth.WriteError(w, http.StatusNotFound, "not_found", "slot not found")
		return
	}

	var req moveSlotRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		auth.WriteError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	slot, err := h.svc.MoveSlot(r.Context(), userID, planID, slotID, req.DayOfWeek, req.MealType, req.SlotOrder)
	if err != nil {
		writePlanError(w, r, err)
		return
	}

	auth.WriteJSON(w, http.StatusOK, toSlotResponse(slot))
}

func (h *Handler) RemoveSlot(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}

	planID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		auth.WriteError(w, http.StatusNotFound, "not_found", "plan not found")
		return
	}
	slotID, err := uuid.Parse(r.PathValue("slotId"))
	if err != nil {
		auth.WriteError(w, http.StatusNotFound, "not_found", "slot not found")
		return
	}

	if err := h.svc.RemoveSlot(r.Context(), userID, planID, slotID); err != nil {
		writePlanError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ResetWeek(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}

	planID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		auth.WriteError(w, http.StatusNotFound, "not_found", "plan not found")
		return
	}

	if err := h.svc.ResetWeek(r.Context(), userID, planID); err != nil {
		writePlanError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type setModeRequest struct {
	Mode  string `json:"mode"`
	Clear bool   `json:"clear"`
}

func (h *Handler) SetMode(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}

	planID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		auth.WriteError(w, http.StatusNotFound, "not_found", "plan not found")
		return
	}

	var req setModeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		auth.WriteError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	plan, err := h.svc.SetMode(r.Context(), userID, planID, req.Mode, req.Clear)
	if err != nil {
		writePlanError(w, r, err)
		return
	}

	auth.WriteJSON(w, http.StatusOK, toWeeklyPlanResponse(plan))
}

type preferencesResponse struct {
	PlanMode string `json:"planMode"`
}

type setPreferencesRequest struct {
	PlanMode string `json:"planMode"`
}

func (h *Handler) Preferences(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}

	mode, err := h.svc.GetPlanModePreference(r.Context(), userID)
	if err != nil {
		writePlanError(w, r, err)
		return
	}

	auth.WriteJSON(w, http.StatusOK, preferencesResponse{PlanMode: mode})
}

func (h *Handler) SetPreferences(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}

	var req setPreferencesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		auth.WriteError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	if err := h.svc.SetPlanModePreference(r.Context(), userID, req.PlanMode); err != nil {
		writePlanError(w, r, err)
		return
	}

	auth.WriteJSON(w, http.StatusOK, preferencesResponse{PlanMode: req.PlanMode})
}

func writePlanError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrValidation):
		auth.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
	case errors.Is(err, ErrNotFound):
		auth.WriteError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrForbidden):
		auth.WriteError(w, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, ErrPlanNotEmpty):
		auth.WriteError(w, http.StatusConflict, "plan_not_empty", "this week has recipes or a grocery list; clear them to change how it is planned")
	default:
		auth.WriteInternalError(w, r, err)
	}
}
