package events

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"

	"github.com/google/uuid"
)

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
	for t, e := range s.tickets {
		if !now.Before(e.expires) {
			delete(s.tickets, t)
		}
	}
	s.tickets[ticket] = ticketEntry{userID: userID, expires: now.Add(s.ttl)}
	return ticket, nil
}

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
