package household

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestHouseholdIDForUser_ReturnsSoloHouseholdByDefault(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID, _ := createTestUser(t, pool)

	householdID, err := svc.HouseholdIDForUser(context.Background(), userID)
	if err != nil {
		t.Fatalf("HouseholdIDForUser returned error: %v", err)
	}
	if householdID == uuid.Nil {
		t.Error("HouseholdIDForUser returned a nil UUID")
	}
}

func TestInvite_CreatesPendingInviteForExistingEmail(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	inviter, inviterEmail := createTestUser(t, pool)
	_, invitedEmail := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), inviter, invitedEmail)
	if err != nil {
		t.Fatalf("Invite returned error: %v", err)
	}
	if invite.Status != "pending" {
		t.Errorf("Status = %q, want pending", invite.Status)
	}
	if invite.InvitedEmail != invitedEmail {
		t.Errorf("InvitedEmail = %q, want %q", invite.InvitedEmail, invitedEmail)
	}
	if invite.InvitingEmail != inviterEmail {
		t.Errorf("InvitingEmail = %q, want %q", invite.InvitingEmail, inviterEmail)
	}
}

func TestInvite_UnknownEmailReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	inviter, _ := createTestUser(t, pool)

	_, err := svc.Invite(context.Background(), inviter, "nobody-has-this-email@example.com")
	if !errors.Is(err, ErrValidation) {
		t.Errorf("Invite error = %v, want ErrValidation", err)
	}
}

// TestInvite_TargetAlreadyInATwoPersonHouseholdReturnsValidationError is
// commented out until Task 4 adds Service.Accept -- it needs Accept to
// seed a full household before asserting Invite rejects it. Re-enable
// verbatim in Task 4's step 1.
//
// func TestInvite_TargetAlreadyInATwoPersonHouseholdReturnsValidationError(t *testing.T) {
// 	pool := testPool(t)
// 	svc := NewService(pool)
// 	a, _ := createTestUser(t, pool)
// 	b, bEmail := createTestUser(t, pool)
// 	c, _ := createTestUser(t, pool)
//
// 	invite, err := svc.Invite(context.Background(), a, bEmail)
// 	if err != nil {
// 		t.Fatalf("seeding invite a->b: %v", err)
// 	}
// 	if _, err := svc.Accept(context.Background(), b, invite.ID); err != nil {
// 		t.Fatalf("seeding accept: %v", err)
// 	}
//
// 	_, cEmail := createTestUser(t, pool)
// 	_ = cEmail
// 	_, err = svc.Invite(context.Background(), c, bEmail)
// 	if !errors.Is(err, ErrValidation) {
// 		t.Errorf("Invite error = %v, want ErrValidation (target already has 2 members)", err)
// 	}
// }

func TestListInvites_ReturnsSentAndReceived(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	b, bEmail := createTestUser(t, pool)

	if _, err := svc.Invite(context.Background(), a, bEmail); err != nil {
		t.Fatalf("Invite returned error: %v", err)
	}

	sent, received, err := svc.ListInvites(context.Background(), a)
	if err != nil {
		t.Fatalf("ListInvites(a) returned error: %v", err)
	}
	if len(sent) != 1 {
		t.Errorf("a's sent invites = %d, want 1", len(sent))
	}
	if len(received) != 0 {
		t.Errorf("a's received invites = %d, want 0", len(received))
	}

	_, received, err = svc.ListInvites(context.Background(), b)
	if err != nil {
		t.Fatalf("ListInvites(b) returned error: %v", err)
	}
	if len(received) != 1 {
		t.Errorf("b's received invites = %d, want 1", len(received))
	}
}

func TestCancel_InviterCanCancelAPendingInvite(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	_, bEmail := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), a, bEmail)
	if err != nil {
		t.Fatalf("Invite returned error: %v", err)
	}

	if err := svc.Cancel(context.Background(), a, invite.ID); err != nil {
		t.Fatalf("Cancel returned error: %v", err)
	}

	sent, _, err := svc.ListInvites(context.Background(), a)
	if err != nil {
		t.Fatalf("ListInvites returned error: %v", err)
	}
	if len(sent) != 0 {
		t.Errorf("sent invites after cancel = %d, want 0 (canceled invites are excluded)", len(sent))
	}
}
