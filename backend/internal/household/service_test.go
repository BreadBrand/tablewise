package household

import (
	"context"
	"errors"
	"sync"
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

func TestInvite_TargetAlreadyInATwoPersonHouseholdReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	b, bEmail := createTestUser(t, pool)
	c, _ := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), a, bEmail)
	if err != nil {
		t.Fatalf("seeding invite a->b: %v", err)
	}
	if _, err := svc.Accept(context.Background(), b, invite.ID); err != nil {
		t.Fatalf("seeding accept: %v", err)
	}

	_, cEmail := createTestUser(t, pool)
	_ = cEmail
	_, err = svc.Invite(context.Background(), c, bEmail)
	if !errors.Is(err, ErrValidation) {
		t.Errorf("Invite error = %v, want ErrValidation (target already has 2 members)", err)
	}
}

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

func TestAccept_MovesInvitedUserIntoInvitingHousehold(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	b, bEmail := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), a, bEmail)
	if err != nil {
		t.Fatalf("Invite returned error: %v", err)
	}

	accepted, err := svc.Accept(context.Background(), b, invite.ID)
	if err != nil {
		t.Fatalf("Accept returned error: %v", err)
	}
	if accepted.Status != "accepted" {
		t.Errorf("Status = %q, want accepted", accepted.Status)
	}

	aHousehold, err := svc.HouseholdIDForUser(context.Background(), a)
	if err != nil {
		t.Fatalf("HouseholdIDForUser(a) returned error: %v", err)
	}
	bHousehold, err := svc.HouseholdIDForUser(context.Background(), b)
	if err != nil {
		t.Fatalf("HouseholdIDForUser(b) returned error: %v", err)
	}
	if aHousehold != bHousehold {
		t.Errorf("a's household (%v) != b's household (%v) after accept", aHousehold, bHousehold)
	}

	members, err := svc.Members(context.Background(), a)
	if err != nil {
		t.Fatalf("Members returned error: %v", err)
	}
	if len(members) != 2 {
		t.Errorf("household members = %d, want 2", len(members))
	}
}

func TestAccept_OnlyTheInvitedUserCanAccept(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	_, bEmail := createTestUser(t, pool)
	c, _ := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), a, bEmail)
	if err != nil {
		t.Fatalf("Invite returned error: %v", err)
	}

	_, err = svc.Accept(context.Background(), c, invite.ID)
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("Accept(wrong user) error = %v, want ErrForbidden", err)
	}
}

// TestAccept_ConcurrentAcceptOfSameInviteReturnsValidationError proves the
// final UPDATE re-asserts status = 'pending': it races two Accept calls for
// the same pending invite against each other. Both calls' initial SELECTs
// can see the invite as pending (neither has committed yet), so only the
// closing "AND status = 'pending'" on the final UPDATE stops the loser from
// silently re-accepting an invite the winner already consumed.
func TestAccept_ConcurrentAcceptOfSameInviteReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	b, bEmail := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), a, bEmail)
	if err != nil {
		t.Fatalf("Invite returned error: %v", err)
	}

	var wg sync.WaitGroup
	errs := make([]error, 2)
	start := make(chan struct{})
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, errs[i] = svc.Accept(context.Background(), b, invite.ID)
		}(i)
	}
	close(start)
	wg.Wait()

	var successes, validationErrs int
	for _, err := range errs {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrValidation):
			validationErrs++
		default:
			t.Errorf("Accept returned unexpected error: %v", err)
		}
	}
	if successes != 1 || validationErrs != 1 {
		t.Errorf("got %d successes and %d ErrValidation errors, want exactly 1 of each (errs: %v)", successes, validationErrs, errs)
	}
}

func TestAccept_SecondAcceptOnceHouseholdIsFullReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	b, bEmail := createTestUser(t, pool)
	d, dEmail := createTestUser(t, pool)

	inviteB, err := svc.Invite(context.Background(), a, bEmail)
	if err != nil {
		t.Fatalf("Invite(a->b) returned error: %v", err)
	}
	inviteD, err := svc.Invite(context.Background(), a, dEmail)
	if err != nil {
		t.Fatalf("Invite(a->d) returned error: %v", err)
	}

	if _, err := svc.Accept(context.Background(), b, inviteB.ID); err != nil {
		t.Fatalf("Accept(b) returned error: %v", err)
	}

	_, err = svc.Accept(context.Background(), d, inviteD.ID)
	if !errors.Is(err, ErrValidation) {
		t.Errorf("Accept(d) error = %v, want ErrValidation (target household already full)", err)
	}

	members, err := svc.Members(context.Background(), a)
	if err != nil {
		t.Fatalf("Members returned error: %v", err)
	}
	if len(members) != 2 {
		t.Errorf("household members = %d, want 2 (d's accept must not have moved them in)", len(members))
	}
}

func TestDecline_MarksInviteDeclinedWithoutMergingHouseholds(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	b, bEmail := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), a, bEmail)
	if err != nil {
		t.Fatalf("Invite returned error: %v", err)
	}

	if err := svc.Decline(context.Background(), b, invite.ID); err != nil {
		t.Fatalf("Decline returned error: %v", err)
	}

	aHousehold, _ := svc.HouseholdIDForUser(context.Background(), a)
	bHousehold, _ := svc.HouseholdIDForUser(context.Background(), b)
	if aHousehold == bHousehold {
		t.Error("households merged after decline, want unchanged")
	}
}

func TestLeave_GivesUserAFreshEmptyHousehold(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	b, bEmail := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), a, bEmail)
	if err != nil {
		t.Fatalf("Invite returned error: %v", err)
	}
	if _, err := svc.Accept(context.Background(), b, invite.ID); err != nil {
		t.Fatalf("Accept returned error: %v", err)
	}

	if err := svc.Leave(context.Background(), b); err != nil {
		t.Fatalf("Leave returned error: %v", err)
	}

	aMembers, err := svc.Members(context.Background(), a)
	if err != nil {
		t.Fatalf("Members(a) returned error: %v", err)
	}
	if len(aMembers) != 1 || aMembers[0].UserID != a {
		t.Errorf("a's household members = %+v, want just a", aMembers)
	}

	bMembers, err := svc.Members(context.Background(), b)
	if err != nil {
		t.Fatalf("Members(b) returned error: %v", err)
	}
	if len(bMembers) != 1 || bMembers[0].UserID != b {
		t.Errorf("b's household members = %+v, want just b", bMembers)
	}
}
