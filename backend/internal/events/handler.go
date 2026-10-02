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

type Config struct {
	HeartbeatInterval time.Duration
	MaxLifetime       time.Duration
	WriteTimeout      time.Duration
}

func DefaultConfig() Config {
	return Config{HeartbeatInterval: 25 * time.Second, MaxLifetime: 30 * time.Minute, WriteTimeout: 10 * time.Second}
}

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

func (h *Handler) Ticket(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}
	ticket, err := h.tickets.Issue(userID)
	if err != nil {
		auth.WriteInternalError(w, r, err)
		return
	}
	auth.WriteJSON(w, http.StatusOK, map[string]string{"ticket": ticket})
}

func (h *Handler) Stream(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.tickets.Redeem(r.URL.Query().Get("ticket"))
	if !ok {
		auth.WriteError(w, http.StatusUnauthorized, "unauthenticated", "ticket is invalid or expired")
		return
	}
	householdID, err := h.households.HouseholdIDForUser(r.Context(), userID)
	if err != nil {
		auth.WriteInternalError(w, r, err)
		return
	}

	sub := h.hub.Subscribe(userID, householdID)
	defer sub.Close()

	rc := http.NewResponseController(w)
	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)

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
