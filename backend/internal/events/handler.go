package events

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"tablewise/backend/internal/auth"
)

// Config holds the stream's timing knobs so tests don't have to wait out the
// production values.
type Config struct {
	// HeartbeatInterval keeps the connection from looking idle to Cloudflare
	// (which drops idle connections at about 100 s) and gives the client a
	// watchdog signal.
	HeartbeatInterval time.Duration
	// MaxLifetime bounds how long a stream outlives the authorization checked
	// when it opened; the client transparently reconnects with a fresh ticket.
	MaxLifetime time.Duration
	// WriteTimeout drops a stalled client. main.go sets no server-wide
	// WriteTimeout, so without this a dead phone could hold a goroutine forever.
	WriteTimeout time.Duration
}

func DefaultConfig() Config {
	return Config{HeartbeatInterval: 25 * time.Second, MaxLifetime: 30 * time.Minute, WriteTimeout: 10 * time.Second}
}

// HouseholdResolver is satisfied by household.Service.
type HouseholdResolver interface {
	HouseholdIDForUser(ctx context.Context, userID uuid.UUID) (uuid.UUID, error)
}

type Handler struct {
	hub        *Hub
	tickets    *TicketStore
	households HouseholdResolver
	cfg        Config
}

func NewHandler(hub *Hub, tickets *TicketStore, households HouseholdResolver, cfg Config) *Handler {
	return &Handler{hub: hub, tickets: tickets, households: households, cfg: cfg}
}

// Ticket (behind RequireAuth) issues a single-use stream ticket.
func (h *Handler) Ticket(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	ticket, err := h.tickets.Issue(userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ticket": ticket})
}

// Stream serves the SSE stream. The ticket in the query string is the
// credential, so this route is not behind RequireAuth.
func (h *Handler) Stream(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.tickets.Redeem(r.URL.Query().Get("ticket"))
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "ticket is invalid or expired")
		return
	}
	householdID, err := h.households.HouseholdIDForUser(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
		return
	}

	sub := h.hub.Subscribe(userID, householdID)
	defer sub.Close()

	rc := http.NewResponseController(w)
	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)

	// An immediate ping flushes the headers so the browser's `open` fires now.
	if !h.write(rc, w, "ping", "{}") {
		return
	}

	heartbeat := time.NewTicker(h.cfg.HeartbeatInterval)
	defer heartbeat.Stop()
	lifetime := time.NewTimer(h.cfg.MaxLifetime)
	defer lifetime.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-sub.Done():
			return
		case <-lifetime.C:
			return
		case <-heartbeat.C:
			if !h.write(rc, w, "ping", "{}") {
				return
			}
		case <-sub.C():
			for _, ev := range sub.Drain() {
				if !h.write(rc, w, ev.Type, eventData(ev)) {
					return
				}
			}
		}
	}
}

func (h *Handler) write(rc *http.ResponseController, w http.ResponseWriter, name, data string) bool {
	// Not every ResponseWriter supports deadlines; a failure to set one is not
	// fatal, the write itself still reports real errors.
	_ = rc.SetWriteDeadline(time.Now().Add(h.cfg.WriteTimeout))
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data); err != nil {
		return false
	}
	return rc.Flush() == nil
}

func eventData(ev Event) string {
	b, _ := json.Marshal(struct {
		PlanID string `json:"planId"`
		Origin string `json:"origin"`
	}{PlanID: ev.PlanID.String(), Origin: ev.Origin})
	return string(b)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	type errorBody struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	var body errorBody
	body.Error.Code = code
	body.Error.Message = message
	writeJSON(w, status, body)
}
