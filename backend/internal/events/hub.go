// Package events is the household-scoped server-sent-event channel that tells
// a household's open clients "something changed, refetch." Events are
// invalidation signals only -- they never describe a change -- so ordering
// and coalescing never affect correctness.
package events

import (
	"sync"

	"github.com/google/uuid"
)

const (
	TypeGroceryListChanged = "groceryList.changed"
	TypeGroceryListDeleted = "groceryList.deleted"
)

// Event says a plan's grocery list changed (or was deleted). Origin is the
// X-Client-Id of the request that caused it, or "" if unknown.
type Event struct {
	Type   string
	PlanID uuid.UUID
	Origin string
}

// Hub fans events out to open streams, keyed by household. It lives in memory,
// so it only works while the backend runs as a single process; see the
// "Scaling" section of the design spec.
type Hub struct {
	mu   sync.Mutex
	subs map[uuid.UUID]map[*Subscription]struct{}
}

func NewHub() *Hub {
	return &Hub{subs: map[uuid.UUID]map[*Subscription]struct{}{}}
}

// Subscription is one open stream's inbox. Events are coalesced per plan (the
// latest type wins), so a slow reader can neither stall Publish nor grow
// memory without bound: at most one pending entry per plan.
type Subscription struct {
	hub         *Hub
	userID      uuid.UUID
	householdID uuid.UUID

	notify chan struct{} // capacity 1: "there is something to Drain"
	done   chan struct{}
	once   sync.Once

	mu      sync.Mutex
	pending map[uuid.UUID]Event // by plan id
	order   []uuid.UUID         // plan ids in first-seen order
}

func (h *Hub) Subscribe(userID, householdID uuid.UUID) *Subscription {
	s := &Subscription{
		hub:         h,
		userID:      userID,
		householdID: householdID,
		notify:      make(chan struct{}, 1),
		done:        make(chan struct{}),
		pending:     map[uuid.UUID]Event{},
	}
	h.mu.Lock()
	if h.subs[householdID] == nil {
		h.subs[householdID] = map[*Subscription]struct{}{}
	}
	h.subs[householdID][s] = struct{}{}
	h.mu.Unlock()
	return s
}

// Publish never blocks and returns no error: a broken or slow stream must not
// be able to fail the request that caused the event.
func (h *Hub) Publish(householdID uuid.UUID, ev Event) {
	h.mu.Lock()
	targets := make([]*Subscription, 0, len(h.subs[householdID]))
	for s := range h.subs[householdID] {
		targets = append(targets, s)
	}
	h.mu.Unlock()

	for _, s := range targets {
		s.push(ev)
	}
}

// DisconnectUser closes every open stream belonging to userID. Called when
// their household changes so they reconnect and resolve the new one.
func (h *Hub) DisconnectUser(userID uuid.UUID) {
	h.mu.Lock()
	var targets []*Subscription
	for _, set := range h.subs {
		for s := range set {
			if s.userID == userID {
				targets = append(targets, s)
			}
		}
	}
	h.mu.Unlock()

	for _, s := range targets {
		s.Close()
	}
}

// C receives a value whenever Drain has something to return.
func (s *Subscription) C() <-chan struct{} { return s.notify }

// Done is closed once the subscription is closed or disconnected.
func (s *Subscription) Done() <-chan struct{} { return s.done }

// Drain returns and clears the pending events, in first-seen plan order.
func (s *Subscription) Drain() []Event {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]Event, 0, len(s.order))
	for _, planID := range s.order {
		out = append(out, s.pending[planID])
	}
	s.pending = map[uuid.UUID]Event{}
	s.order = s.order[:0]
	return out
}

func (s *Subscription) Close() {
	s.once.Do(func() {
		close(s.done)
		s.hub.mu.Lock()
		delete(s.hub.subs[s.householdID], s)
		if len(s.hub.subs[s.householdID]) == 0 {
			delete(s.hub.subs, s.householdID)
		}
		s.hub.mu.Unlock()
	})
}

func (s *Subscription) push(ev Event) {
	s.mu.Lock()
	if existing, ok := s.pending[ev.PlanID]; ok {
		// Two different tabs' events for the same plan collapse to an unknown
		// origin so that neither tab ignores the batch as its own echo.
		if existing.Origin != ev.Origin {
			ev.Origin = ""
		}
		s.pending[ev.PlanID] = ev
	} else {
		s.pending[ev.PlanID] = ev
		s.order = append(s.order, ev.PlanID)
	}
	s.mu.Unlock()

	select {
	case s.notify <- struct{}{}:
	default: // a wake-up is already pending
	}
}
