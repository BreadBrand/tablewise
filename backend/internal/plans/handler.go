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
	DayOfWeek          int                `json:"dayOfWeek"`
	MealType           string             `json:"mealType"`
	SlotOrder          int                `json:"slotOrder"`
	Recipe             slotRecipeResponse `json:"recipe"`
	ServingsMultiplier float64            `json:"servingsMultiplier"`
	IsLeftover         bool               `json:"isLeftover"`
}

func toSlotResponse(s PlanSlot) slotResponse {
	return slotResponse{
		ID:                 s.ID.String(),
		DayOfWeek:          s.DayOfWeek,
		MealType:           s.MealType,
		SlotOrder:          s.SlotOrder,
		Recipe:             slotRecipeResponse{ID: s.Recipe.ID.String(), Title: s.Recipe.Title},
		ServingsMultiplier: s.ServingsMultiplier,
		IsLeftover:         s.IsLeftover,
	}
}

type weeklyPlanResponse struct {
	ID            string         `json:"id"`
	WeekStartDate string         `json:"weekStartDate"`
	Slots         []slotResponse `json:"slots"`
}

func toWeeklyPlanResponse(p WeeklyPlan) weeklyPlanResponse {
	slots := make([]slotResponse, len(p.Slots))
	for i, s := range p.Slots {
		slots[i] = toSlotResponse(s)
	}
	return weeklyPlanResponse{
		ID:            p.ID.String(),
		WeekStartDate: p.WeekStartDate.Format(dateLayout),
		Slots:         slots,
	}
}

type weeklyPlanSummaryResponse struct {
	ID            string `json:"id"`
	WeekStartDate string `json:"weekStartDate"`
}

// Plans serves both GET /plans?weekStart=YYYY-MM-DD (a single week, created
// if it doesn't exist yet) and GET /plans with no query param (a summary
// list of every week the user has) -- per the API contract, these share one
// path and are disambiguated only by whether weekStart is present.
func (h *Handler) Plans(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	raw := r.URL.Query().Get("weekStart")
	if raw == "" {
		h.listWeeks(w, r, userID)
		return
	}

	weekStart, err := time.Parse(dateLayout, raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_week_start", "weekStart must be YYYY-MM-DD")
		return
	}

	plan, err := h.svc.GetOrCreateWeek(r.Context(), userID, weekStart)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
		return
	}

	writeJSON(w, http.StatusOK, toWeeklyPlanResponse(plan))
}

func (h *Handler) listWeeks(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	weeks, err := h.svc.ListWeeks(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
		return
	}

	responses := make([]weeklyPlanSummaryResponse, len(weeks))
	for i, wk := range weeks {
		responses[i] = weeklyPlanSummaryResponse{ID: wk.ID.String(), WeekStartDate: wk.WeekStartDate.Format(dateLayout)}
	}
	writeJSON(w, http.StatusOK, responses)
}

type addSlotRequest struct {
	DayOfWeek          int     `json:"dayOfWeek"`
	MealType           string  `json:"mealType"`
	SlotOrder          int     `json:"slotOrder"`
	RecipeID           string  `json:"recipeId"`
	ServingsMultiplier float64 `json:"servingsMultiplier"`
	IsLeftover         bool    `json:"isLeftover"`
}

func (h *Handler) AddSlot(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	planID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "plan not found")
		return
	}

	var req addSlotRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}
	recipeID, err := uuid.Parse(req.RecipeID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_error", "recipeId is not a valid UUID")
		return
	}

	multiplier := req.ServingsMultiplier
	if multiplier == 0 {
		multiplier = 1
	}

	slot, err := h.svc.AddSlot(r.Context(), userID, planID, AddSlotInput{
		DayOfWeek:          req.DayOfWeek,
		MealType:           req.MealType,
		SlotOrder:          req.SlotOrder,
		RecipeID:           recipeID,
		ServingsMultiplier: multiplier,
		IsLeftover:         req.IsLeftover,
	})
	if err != nil {
		writePlanError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, toSlotResponse(slot))
}

type updateSlotRequest struct {
	ServingsMultiplier float64 `json:"servingsMultiplier"`
}

func (h *Handler) UpdateSlot(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	planID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "plan not found")
		return
	}
	slotID, err := uuid.Parse(r.PathValue("slotId"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "slot not found")
		return
	}

	var req updateSlotRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	slot, err := h.svc.UpdateSlotServings(r.Context(), userID, planID, slotID, req.ServingsMultiplier)
	if err != nil {
		writePlanError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, toSlotResponse(slot))
}

type moveSlotRequest struct {
	DayOfWeek int    `json:"dayOfWeek"`
	MealType  string `json:"mealType"`
	SlotOrder int    `json:"slotOrder"`
}

func (h *Handler) MoveSlot(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	planID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "plan not found")
		return
	}
	slotID, err := uuid.Parse(r.PathValue("slotId"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "slot not found")
		return
	}

	var req moveSlotRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	slot, err := h.svc.MoveSlot(r.Context(), userID, planID, slotID, req.DayOfWeek, req.MealType, req.SlotOrder)
	if err != nil {
		writePlanError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, toSlotResponse(slot))
}

func (h *Handler) RemoveSlot(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	planID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "plan not found")
		return
	}
	slotID, err := uuid.Parse(r.PathValue("slotId"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "slot not found")
		return
	}

	if err := h.svc.RemoveSlot(r.Context(), userID, planID, slotID); err != nil {
		writePlanError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ResetWeek(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	planID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "plan not found")
		return
	}

	if err := h.svc.ResetWeek(r.Context(), userID, planID); err != nil {
		writePlanError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func writePlanError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrValidation):
		writeError(w, http.StatusBadRequest, "validation_error", err.Error())
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
	}
}

type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	resp := errorResponse{}
	resp.Error.Code = code
	resp.Error.Message = message
	writeJSON(w, status, resp)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
