package httpapi

import (
	"net/http"

	"tablewise/backend/internal/auth"
	"tablewise/backend/internal/events"
	"tablewise/backend/internal/grocery"
	"tablewise/backend/internal/household"
	"tablewise/backend/internal/judge"
	"tablewise/backend/internal/plans"
	"tablewise/backend/internal/recipes"
)

func NewRouter(jwtSecret []byte, frontendOrigin string, authHandler *auth.Handler, recipesHandler *recipes.Handler, plansHandler *plans.Handler, groceryHandler *grocery.Handler, householdHandler *household.Handler, eventsHandler *events.Handler, judgeHandler *judge.Handler) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/v1/auth/signup", authHandler.Signup)
	mux.HandleFunc("POST /api/v1/auth/login", authHandler.Login)
	mux.HandleFunc("POST /api/v1/auth/refresh", authHandler.Refresh)
	mux.HandleFunc("POST /api/v1/auth/logout", authHandler.Logout)
	mux.HandleFunc("POST /api/v1/auth/logout-all", authHandler.LogoutAll)

	requireAuth := auth.RequireAuth(jwtSecret)
	mux.Handle("DELETE /api/v1/account", requireAuth(http.HandlerFunc(authHandler.DeleteAccount)))
	mux.Handle("POST /api/v1/recipes", requireAuth(http.HandlerFunc(recipesHandler.Create)))
	mux.Handle("POST /api/v1/recipes/import", requireAuth(http.HandlerFunc(recipesHandler.Import)))
	mux.Handle("GET /api/v1/recipes", requireAuth(http.HandlerFunc(recipesHandler.List)))
	mux.Handle("GET /api/v1/recipes/{id}", requireAuth(http.HandlerFunc(recipesHandler.Get)))
	mux.Handle("PUT /api/v1/recipes/{id}", requireAuth(http.HandlerFunc(recipesHandler.Update)))
	mux.Handle("DELETE /api/v1/recipes/{id}", requireAuth(http.HandlerFunc(recipesHandler.Delete)))
	mux.Handle("GET /api/v1/ingredients/search", requireAuth(http.HandlerFunc(recipesHandler.SearchIngredients)))
	mux.Handle("GET /api/v1/units", requireAuth(http.HandlerFunc(groceryHandler.ListUnits)))

	mux.Handle("GET /api/v1/plans", requireAuth(http.HandlerFunc(plansHandler.Plans)))
	mux.Handle("POST /api/v1/plans/{id}/slots", requireAuth(http.HandlerFunc(plansHandler.AddSlot)))
	mux.Handle("POST /api/v1/plans/{id}/recipes", requireAuth(http.HandlerFunc(plansHandler.AddRecipes)))
	mux.Handle("PUT /api/v1/plans/{id}/slots/{slotId}", requireAuth(http.HandlerFunc(plansHandler.UpdateSlot)))
	mux.Handle("PUT /api/v1/plans/{id}/slots/{slotId}/move", requireAuth(http.HandlerFunc(plansHandler.MoveSlot)))
	mux.Handle("DELETE /api/v1/plans/{id}/slots/{slotId}", requireAuth(http.HandlerFunc(plansHandler.RemoveSlot)))
	mux.Handle("DELETE /api/v1/plans/{id}/slots", requireAuth(http.HandlerFunc(plansHandler.ResetWeek)))
	mux.Handle("PUT /api/v1/plans/{id}/mode", requireAuth(http.HandlerFunc(plansHandler.SetMode)))
	mux.Handle("GET /api/v1/preferences", requireAuth(http.HandlerFunc(plansHandler.Preferences)))
	mux.Handle("PUT /api/v1/preferences", requireAuth(http.HandlerFunc(plansHandler.SetPreferences)))

	mux.Handle("POST /api/v1/plans/{planId}/grocery-list", requireAuth(http.HandlerFunc(groceryHandler.Generate)))
	mux.Handle("GET /api/v1/plans/{planId}/grocery-list", requireAuth(http.HandlerFunc(groceryHandler.GetForPlan)))
	mux.Handle("DELETE /api/v1/grocery-lists/{id}", requireAuth(http.HandlerFunc(groceryHandler.DeleteList)))
	mux.Handle("GET /api/v1/grocery-lists/{id}/ambiguities", requireAuth(http.HandlerFunc(groceryHandler.ListAmbiguities)))
	mux.Handle("POST /api/v1/grocery-lists/{id}/ambiguities/{pairId}/resolve", requireAuth(http.HandlerFunc(groceryHandler.ResolveAmbiguity)))
	mux.Handle("GET /api/v1/grocery-lists/{id}/unit-conflicts", requireAuth(http.HandlerFunc(groceryHandler.ListUnitConflicts)))
	mux.Handle("POST /api/v1/grocery-lists/{id}/unit-conflicts/{ingredientId}/resolve", requireAuth(http.HandlerFunc(groceryHandler.ResolveUnitConflict)))
	mux.Handle("POST /api/v1/grocery-lists/{id}/approve", requireAuth(http.HandlerFunc(groceryHandler.Approve)))
	mux.Handle("POST /api/v1/grocery-lists/{id}/auto-merges/{foldedIngredientId}/undo", requireAuth(http.HandlerFunc(groceryHandler.UndoAutoMerge)))
	mux.Handle("POST /api/v1/grocery-lists/{id}/items", requireAuth(http.HandlerFunc(groceryHandler.AddManualItem)))
	mux.Handle("PATCH /api/v1/grocery-list-items/{id}", requireAuth(http.HandlerFunc(groceryHandler.SetItemChecked)))
	mux.Handle("DELETE /api/v1/grocery-list-items/{id}", requireAuth(http.HandlerFunc(groceryHandler.RemoveItem)))

	mux.Handle("GET /api/v1/household", requireAuth(http.HandlerFunc(householdHandler.Members)))
	mux.Handle("GET /api/v1/household/invites", requireAuth(http.HandlerFunc(householdHandler.ListInvites)))
	mux.Handle("POST /api/v1/household/invites", requireAuth(http.HandlerFunc(householdHandler.SendInvite)))
	mux.Handle("POST /api/v1/household/invites/{id}/accept", requireAuth(http.HandlerFunc(householdHandler.Accept)))
	mux.Handle("POST /api/v1/household/invites/{id}/decline", requireAuth(http.HandlerFunc(householdHandler.Decline)))
	mux.Handle("DELETE /api/v1/household/invites/{id}", requireAuth(http.HandlerFunc(householdHandler.Cancel)))
	mux.Handle("POST /api/v1/household/leave", requireAuth(http.HandlerFunc(householdHandler.Leave)))

	mux.Handle("GET /api/v1/judge/status", requireAuth(http.HandlerFunc(judgeHandler.Status)))

	mux.Handle("POST /api/v1/events/ticket", requireAuth(http.HandlerFunc(eventsHandler.Ticket)))
	mux.HandleFunc("GET /api/v1/events", eventsHandler.Stream)

	return withCORS(frontendOrigin)(withRecover(events.OriginMiddleware(mux)))
}
