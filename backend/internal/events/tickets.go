package events

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"

	"github.com/google/uuid"
)

// EventSource cannot send an Authorization header, so a stream authenticates
// with a short-lived, single-use ticket the client obtains through the normal
// authenticated API and puts in the stream URL. The URL ends up in Caddy's
// access log; a ticket that is spent and expired within seconds is worthless
// by the time anyone reads it.
type TicketStore struct {
	mu      sync.Mutex
	ttl     time.Duration
	now     func() time.Time
	tickets map[string]ticketEntry
}

type ticketEntry struct {
	userID  uuid.UUID
	expires time.Time
}

func NewTicketStore(ttl time.Duration) *TicketStore {
	return &TicketStore{ttl: ttl, now: time.Now, tickets: map[string]ticketEntry{}}
}

func (s *TicketStore) Issue(userID uuid.UUID) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	ticket := base64.RawURLEncoding.EncodeToString(buf)

	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	// Sweep tickets that were issued but never redeemed so the map can't grow
	// without bound.
	for t, e := range s.tickets {
		if !now.Before(e.expires) {
			delete(s.tickets, t)
		}
	}
	s.tickets[ticket] = ticketEntry{userID: userID, expires: now.Add(s.ttl)}
	return ticket, nil
}

// Redeem consumes the ticket: it works once, and only before it expires.
func (s *TicketStore) Redeem(ticket string) (uuid.UUID, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.tickets[ticket]
	if !ok {
		return uuid.Nil, false
	}
	delete(s.tickets, ticket)
	if !s.now().Before(entry.expires) {
		return uuid.Nil, false
	}
	return entry.userID, true
}
