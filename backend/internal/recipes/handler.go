package recipes

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"tablewise/backend/internal/auth"
)

type Handler struct {
	svc *Service
	imp *importer
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc, imp: newImporter()}
}

type ingredientRequest struct {
	IngredientID   *string `json:"ingredientId"`
	IngredientName string  `json:"ingredientName"`
	Quantity       float64 `json:"quantity"`
	Unit           string  `json:"unit"`
}

type recipeRequest struct {
	Title                 string              `json:"title"`
	Instructions          []string            `json:"instructions"`
	InstructionsNotNeeded bool                `json:"instructionsNotNeeded"`
	Servings              int                 `json:"servings"`
	MealTypes             []string            `json:"mealTypes"`
	Ingredients           []ingredientRequest `json:"ingredients"`
	AttributionName       *string             `json:"attributionName"`
	AttributionURL        *string             `json:"attributionUrl"`
}

func (req recipeRequest) toCreateInput() (CreateInput, error) {
	ingredients := make([]IngredientInput, len(req.Ingredients))
	for i, ing := range req.Ingredients {
		var ingredientID *uuid.UUID
		if ing.IngredientID != nil && *ing.IngredientID != "" {
			parsed, err := uuid.Parse(*ing.IngredientID)
			if err != nil {
				return CreateInput{}, validationErrorf("ingredient %d: ingredientId is not a valid UUID", i)
			}
			ingredientID = &parsed
		}
		ingredients[i] = IngredientInput{
			IngredientID:   ingredientID,
			IngredientName: ing.IngredientName,
			Quantity:       ing.Quantity,
			Unit:           ing.Unit,
		}
	}

	return CreateInput{
		Title:                 req.Title,
		Instructions:          req.Instructions,
		InstructionsNotNeeded: req.InstructionsNotNeeded,
		Servings:              req.Servings,
		MealTypes:             req.MealTypes,
		Ingredients:           ingredients,
		AttributionName:       req.AttributionName,
		AttributionURL:        req.AttributionURL,
	}, nil
}

type ingredientResponse struct {
	IngredientID   string  `json:"ingredientId"`
	IngredientName string  `json:"ingredientName"`
	Quantity       float64 `json:"quantity"`
	Unit           string  `json:"unit"`
}

type recipeResponse struct {
	ID                    string               `json:"id"`
	Title                 string               `json:"title"`
	Instructions          []string             `json:"instructions"`
	InstructionsNotNeeded bool                 `json:"instructionsNotNeeded"`
	Servings              int                  `json:"servings"`
	SourceType            string               `json:"sourceType"`
	SourceURL             *string              `json:"sourceUrl"`
	AttributionName       *string              `json:"attributionName"`
	AttributionURL        *string              `json:"attributionUrl"`
	MealTypes             []string             `json:"mealTypes"`
	Ingredients           []ingredientResponse `json:"ingredients"`
}

func toRecipeResponse(r Recipe) recipeResponse {
	ingredients := make([]ingredientResponse, len(r.Ingredients))
	for i, ing := range r.Ingredients {
		ingredients[i] = ingredientResponse{
			IngredientID:   ing.IngredientID.String(),
			IngredientName: ing.IngredientName,
			Quantity:       ing.Quantity,
			Unit:           ing.Unit,
		}
	}
	mealTypes := r.MealTypes
	if mealTypes == nil {
		mealTypes = []string{}
	}
	instructions := r.Instructions
	if instructions == nil {
		instructions = []string{}
	}

	return recipeResponse{
		ID:                    r.ID.String(),
		Title:                 r.Title,
		Instructions:          instructions,
		InstructionsNotNeeded: r.InstructionsNotNeeded,
		Servings:              r.Servings,
		SourceType:            r.SourceType,
		SourceURL:             r.SourceURL,
		AttributionName:       r.AttributionName,
		AttributionURL:        r.AttributionURL,
		MealTypes:             mealTypes,
		Ingredients:           ingredients,
	}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	var req recipeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}
	input, err := req.toCreateInput()
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}

	recipe, err := h.svc.Create(r.Context(), userID, input)
	if err != nil {
		writeRecipeError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, toRecipeResponse(recipe))
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	filter := ListFilter{
		MealType: r.URL.Query().Get("mealType"),
		Search:   r.URL.Query().Get("search"),
	}
	recipeList, err := h.svc.List(r.Context(), userID, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
		return
	}

	responses := make([]recipeResponse, len(recipeList))
	for i, r := range recipeList {
		responses[i] = toRecipeResponse(r)
	}
	writeJSON(w, http.StatusOK, responses)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	recipeID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "recipe not found")
		return
	}

	recipe, err := h.svc.Get(r.Context(), userID, recipeID)
	if err != nil {
		writeRecipeError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, toRecipeResponse(recipe))
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	recipeID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "recipe not found")
		return
	}

	var req recipeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}
	input, err := req.toCreateInput()
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}

	recipe, err := h.svc.Update(r.Context(), userID, recipeID, input)
	if err != nil {
		writeRecipeError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, toRecipeResponse(recipe))
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	recipeID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "recipe not found")
		return
	}

	if err := h.svc.Delete(r.Context(), userID, recipeID); err != nil {
		writeRecipeError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type ingredientMatchResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (h *Handler) SearchIngredients(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.UserIDFromContext(r.Context()); !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	matches, err := h.svc.SearchIngredients(r.Context(), r.URL.Query().Get("query"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
		return
	}

	responses := make([]ingredientMatchResponse, len(matches))
	for i, m := range matches {
		responses[i] = ingredientMatchResponse{ID: m.ID.String(), Name: m.Name}
	}
	writeJSON(w, http.StatusOK, responses)
}

// fetchFailedMessage and noRecipeFoundMessage are FR10's two user-facing
// import-failure messages. They're deliberately different: fetchFailedMessage
// covers every fetch-level failure (network error, timeout, blocked scheme,
// blocked private IP, oversized response) with one generic message that
// doesn't distinguish *why* the fetch failed -- if a blocked-private-IP
// response looked different from a plain timeout, that difference would let
// a caller probe the server's internal network by comparing responses (an
// SSRF oracle). noRecipeFoundMessage is safe to be specific, since it
// reveals nothing about network topology -- only that the page loaded but
// had no schema.org Recipe on it.
const (
	fetchFailedMessage   = "We couldn't reach that page — it might be down, or the URL might not be right. Try again, or enter the recipe manually."
	noRecipeFoundMessage = "That page doesn't publish its recipe in a format we can read automatically. You'll need to enter it manually."
)

type importRequest struct {
	URL string `json:"url"`
}

// Import implements FR9/FR10: fetch a user-submitted URL, extract a
// schema.org Recipe from its JSON-LD if present, and create it as a recipe
// owned by the caller (source_type 'imported').
func (h *Handler) Import(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	var req importRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	input, err := h.imp.fetchAndParseRecipe(r.Context(), req.URL)
	if err != nil {
		if errors.Is(err, ErrValidation) {
			writeError(w, http.StatusBadRequest, "validation_error", err.Error())
			return
		}
		if isErrNoRecipeFound(err) {
			writeError(w, http.StatusUnprocessableEntity, "no_recipe_found", noRecipeFoundMessage)
			return
		}
		writeError(w, http.StatusUnprocessableEntity, "fetch_failed", fetchFailedMessage)
		return
	}

	recipe, err := h.svc.CreateImported(r.Context(), userID, req.URL, input)
	if err != nil {
		writeRecipeError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, toRecipeResponse(recipe))
}

func writeRecipeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrValidation):
		writeError(w, http.StatusBadRequest, "validation_error", err.Error())
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, ErrInUse):
		writeError(w, http.StatusConflict, "recipe_in_use", "This recipe is used in a weekly plan. Remove it from your plan before deleting it.")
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
