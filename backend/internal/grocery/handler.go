package grocery

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"tablewise/backend/internal/auth"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

type itemResponse struct {
	ID                          string  `json:"id"`
	IngredientName              string  `json:"ingredientName"`
	Quantity                    float64 `json:"quantity"`
	Unit                        string  `json:"unit"`
	IsChecked                   bool    `json:"isChecked"`
	IsManual                    bool    `json:"isManual"`
	QuantityUpdatedSinceChecked bool    `json:"quantityUpdatedSinceChecked"`
}

func toItemResponse(i Item) itemResponse {
	return itemResponse{
		ID: i.ID.String(), IngredientName: i.IngredientName, Quantity: i.Quantity,
		Unit: i.Unit, IsChecked: i.IsChecked, IsManual: i.IsManual,
		QuantityUpdatedSinceChecked: i.QuantityUpdatedSinceChecked,
	}
}

type autoMergeResponse struct {
	FoldedIngredientID string `json:"foldedIngredientId"`
	FoldedName         string `json:"foldedName"`
	KeptName           string `json:"keptName"`
	Source             string `json:"source"`
}

type listResponse struct {
	ID             string              `json:"id"`
	GeneratedAt    string              `json:"generatedAt"`
	Status         string              `json:"status"`
	ApprovedAt     *string             `json:"approvedAt"`
	Items          []itemResponse      `json:"items"`
	Stale          bool                `json:"stale"`
	AutoRegenerate bool                `json:"autoRegenerate"`
	AutoMerges     []autoMergeResponse `json:"autoMerges"`
}

func toListResponse(l List) listResponse {
	items := make([]itemResponse, len(l.Items))
	for i, item := range l.Items {
		items[i] = toItemResponse(item)
	}
	autoMerges := make([]autoMergeResponse, len(l.AutoMerges))
	for i, m := range l.AutoMerges {
		autoMerges[i] = autoMergeResponse{
			FoldedIngredientID: m.FoldedIngredientID.String(), FoldedName: m.FoldedName, KeptName: m.KeptName, Source: m.Source,
		}
	}
	var approvedAt *string
	if l.ApprovedAt != nil {
		s := l.ApprovedAt.Format(timeLayout)
		approvedAt = &s
	}
	return listResponse{
		ID: l.ID.String(), GeneratedAt: l.GeneratedAt.Format(timeLayout),
		Status: l.Status, ApprovedAt: approvedAt, Items: items,
		Stale: l.Stale, AutoRegenerate: l.AutoRegenerate, AutoMerges: autoMerges,
	}
}

const timeLayout = "2006-01-02T15:04:05Z07:00"

func (h *Handler) Generate(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	planID, err := uuid.Parse(r.PathValue("planId"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "plan not found")
		return
	}

	list, err := h.svc.Generate(r.Context(), userID, planID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toListResponse(list))
}

func (h *Handler) GetForPlan(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	planID, err := uuid.Parse(r.PathValue("planId"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "plan not found")
		return
	}

	list, err := h.svc.GetForPlan(r.Context(), userID, planID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toListResponse(list))
}

func (h *Handler) UndoAutoMerge(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	listID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "grocery list not found")
		return
	}
	foldedID, err := uuid.Parse(r.PathValue("foldedIngredientId"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "automatic merge not found")
		return
	}

	list, err := h.svc.UndoAutoMerge(r.Context(), userID, listID, foldedID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toListResponse(list))
}

func (h *Handler) DeleteList(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	listID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "grocery list not found")
		return
	}

	if err := h.svc.DeleteList(r.Context(), userID, listID); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type ingredientRefResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ambiguousPairResponse struct {
	ID          string                `json:"id"`
	IngredientA ingredientRefResponse `json:"ingredientA"`
	IngredientB ingredientRefResponse `json:"ingredientB"`
	Hint        *string               `json:"hint,omitempty"`
}

func (h *Handler) ListAmbiguities(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	listID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "grocery list not found")
		return
	}

	pairs, err := h.svc.ListAmbiguities(r.Context(), userID, listID)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	responses := make([]ambiguousPairResponse, len(pairs))
	for i, p := range pairs {
		responses[i] = ambiguousPairResponse{
			ID:          p.ID,
			IngredientA: ingredientRefResponse{ID: p.IngredientA.ID.String(), Name: p.IngredientA.Name},
			IngredientB: ingredientRefResponse{ID: p.IngredientB.ID.String(), Name: p.IngredientB.Name},
			Hint:        p.Hint,
		}
	}
	writeJSON(w, http.StatusOK, responses)
}

type resolveRequest struct {
	Decision         string  `json:"decision"`
	KeepIngredientID *string `json:"keepIngredientId"`
}

func (h *Handler) ResolveAmbiguity(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	listID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "grocery list not found")
		return
	}
	pairID := r.PathValue("pairId")

	var req resolveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	var keepIngredientID *uuid.UUID
	if req.KeepIngredientID != nil {
		id, err := uuid.Parse(*req.KeepIngredientID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_body", "keepIngredientId must be a valid UUID")
			return
		}
		keepIngredientID = &id
	}

	if err := h.svc.ResolveAmbiguity(r.Context(), userID, listID, pairID, req.Decision, keepIngredientID); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type unitConflictResponse struct {
	IngredientID   string `json:"ingredientId"`
	IngredientName string `json:"ingredientName"`
}

func (h *Handler) ListUnitConflicts(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	listID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "grocery list not found")
		return
	}

	conflicts, err := h.svc.ListUnitConflicts(r.Context(), userID, listID)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	responses := make([]unitConflictResponse, len(conflicts))
	for i, c := range conflicts {
		responses[i] = unitConflictResponse{IngredientID: c.IngredientID.String(), IngredientName: c.IngredientName}
	}
	writeJSON(w, http.StatusOK, responses)
}

type resolveUnitConflictRequest struct {
	ReferenceUnit  string  `json:"referenceUnit"`
	ReferenceGrams float64 `json:"referenceGrams"`
	PreferredUnit  string  `json:"preferredUnit"`
}

func (h *Handler) ResolveUnitConflict(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	listID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "grocery list not found")
		return
	}
	ingredientID, err := uuid.Parse(r.PathValue("ingredientId"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "ingredient not found")
		return
	}

	var req resolveUnitConflictRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	if err := h.svc.ResolveUnitConflict(r.Context(), userID, listID, ingredientID, req.ReferenceUnit, req.ReferenceGrams, req.PreferredUnit); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Approve(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	listID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "grocery list not found")
		return
	}

	list, err := h.svc.Approve(r.Context(), userID, listID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toListResponse(list))
}

type checkRequest struct {
	IsChecked bool `json:"isChecked"`
}

func (h *Handler) SetItemChecked(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	itemID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "item not found")
		return
	}

	var req checkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	item, err := h.svc.SetItemChecked(r.Context(), userID, itemID, req.IsChecked)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toItemResponse(item))
}

type unitResponse struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Abbreviation string `json:"abbreviation"`
	UnitType     string `json:"unitType"`
}

func (h *Handler) ListUnits(w http.ResponseWriter, r *http.Request) {
	units, err := h.svc.ListUnits(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}

	res := make([]unitResponse, len(units))
	for i, u := range units {
		res[i] = unitResponse{ID: u.ID.String(), Name: u.Name, Abbreviation: u.Abbreviation, UnitType: u.UnitType}
	}
	writeJSON(w, http.StatusOK, res)
}

type addItemRequest struct {
	CustomName string  `json:"customName"`
	Quantity   float64 `json:"quantity"`
	Unit       string  `json:"unit"`
}

func (h *Handler) AddManualItem(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	listID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "grocery list not found")
		return
	}

	var req addItemRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	item, err := h.svc.AddManualItem(r.Context(), userID, listID, req.CustomName, req.Quantity, req.Unit)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toItemResponse(item))
}

func (h *Handler) RemoveItem(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	itemID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "item not found")
		return
	}

	if err := h.svc.RemoveItem(r.Context(), userID, itemID); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrValidation):
		writeError(w, http.StatusBadRequest, "validation_error", err.Error())
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "unresolved ambiguous pairs remain")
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
