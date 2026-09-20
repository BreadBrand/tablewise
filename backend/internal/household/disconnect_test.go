package household

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
)

type recordingDisconnector struct {
	mu    sync.Mutex
	users []uuid.UUID
}

func (r *recordingDisconnector) DisconnectUser(userID uuid.UUID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.users = append(r.users, userID)
}

func (r *recordingDisconnector) disconnected() []uuid.UUID {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]uuid.UUID(nil), r.users...)
}

func TestAccept_DisconnectsTheAcceptingUsersStreams(t *testing.T) {
	pool := testPool(t)
	d := &recordingDisconnector{}
	svc := NewService(pool).WithDisconnector(d)
	inviter, _ := createTestUser(t, pool)
	invited, invitedEmail := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), inviter, invitedEmail)
	if err != nil {
		t.Fatalf("Invite: %v", err)
	}
	if _, err := svc.Accept(context.Background(), invited, invite.ID); err != nil {
		t.Fatalf("Accept: %v", err)
	}

	got := d.disconnected()
	if len(got) != 1 || got[0] != invited {
		t.Errorf("disconnected = %v, want only the accepting user %v", got, invited)
	}
}

func TestAccept_ByTheWrongUserDisconnectsNobody(t *testing.T) {
	pool := testPool(t)
	d := &recordingDisconnector{}
	svc := NewService(pool).WithDisconnector(d)
	inviter, _ := createTestUser(t, pool)
	_, invitedEmail := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), inviter, invitedEmail)
	if err != nil {
		t.Fatalf("Invite: %v", err)
	}
	if _, err := svc.Accept(context.Background(), inviter, invite.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("Accept by the inviter = %v, want ErrForbidden", err)
	}
	if got := d.disconnected(); len(got) != 0 {
		t.Errorf("disconnected = %v, want nobody", got)
	}
}

func TestLeave_DisconnectsTheLeavingUsersStreams(t *testing.T) {
	pool := testPool(t)
	d := &recordingDisconnector{}
	svc := NewService(pool).WithDisconnector(d)
	user, _ := createTestUser(t, pool)

	if err := svc.Leave(context.Background(), user); err != nil {
		t.Fatalf("Leave: %v", err)
	}
	if got := d.disconnected(); len(got) != 1 || got[0] != user {
		t.Errorf("disconnected = %v, want only %v", got, user)
	}
}

func TestService_WithoutADisconnectorStillWorks(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	user, _ := createTestUser(t, pool)

	if err := svc.Leave(context.Background(), user); err != nil {
		t.Errorf("Leave with no disconnector: %v", err)
	}
}
