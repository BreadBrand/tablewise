package events

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestTicketStore_IssuedTicketRedeemsOnceForItsUser(t *testing.T) {
	store := NewTicketStore(30 * time.Second)
	user := uuid.New()

	ticket, err := store.Issue(user)
	if err != nil || ticket == "" {
		t.Fatalf("Issue = %q, %v", ticket, err)
	}

	got, ok := store.Redeem(ticket)
	if !ok || got != user {
		t.Fatalf("first Redeem = %v, %v; want %v, true", got, ok, user)
	}
	if _, ok := store.Redeem(ticket); ok {
		t.Error("second Redeem succeeded; tickets must be single-use")
	}
}

func TestTicketStore_UnknownTicketIsRejected(t *testing.T) {
	store := NewTicketStore(30 * time.Second)
	if _, ok := store.Redeem("not-a-real-ticket"); ok {
		t.Error("Redeem accepted an unknown ticket")
	}
}

func TestTicketStore_ExpiredTicketIsRejected(t *testing.T) {
	store := NewTicketStore(30 * time.Second)
	now := time.Now()
	store.now = func() time.Time { return now }

	ticket, _ := store.Issue(uuid.New())
	now = now.Add(31 * time.Second)

	if _, ok := store.Redeem(ticket); ok {
		t.Error("Redeem accepted a ticket past its expiry")
	}
}

func TestTicketStore_IssueSweepsExpiredTickets(t *testing.T) {
	store := NewTicketStore(30 * time.Second)
	now := time.Now()
	store.now = func() time.Time { return now }

	_, _ = store.Issue(uuid.New()) // never redeemed
	now = now.Add(time.Minute)
	_, _ = store.Issue(uuid.New())

	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.tickets) != 1 {
		t.Errorf("len(tickets) = %d, want 1 (the expired, unredeemed ticket should be swept)", len(store.tickets))
	}
}
