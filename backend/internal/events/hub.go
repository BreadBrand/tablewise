package events

import (
	"sync"

	"github.com/google/uuid"
)

const (
	TypeGroceryListChanged = "groceryList.changed"
	TypeGroceryListDeleted = "groceryList.deleted"
)

type Event struct {
	Type   string
	PlanID uuid.UUID
	Origin string
}

type Hub struct {
	mu   sync.Mutex
	subs map[uuid.UUID]map[*Subscription]struct{}
}

func NewHub() *Hub {
	return &Hub{subs: map[uuid.UUID]map[*Subscription]struct{}{}}
}

type Subscription struct {
	hub         *Hub
	userID      uuid.UUID
	householdID uuid.UUID

	notify chan struct{}
	done   chan struct{}
	once   sync.Once

	mu      sync.Mutex
	pending map[uuid.UUID]Event
	order   []uuid.UUID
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

func (s *Subscription) C() <-chan struct{} { return s.notify }

func (s *Subscription) Done() <-chan struct{} { return s.done }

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
	default:
	}
}
