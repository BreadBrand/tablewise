package household

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tablewise/backend/internal/auth"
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

// TestAccept_ConcurrentAcceptOfSameInviteOnlyOneWins races two Accept calls
// for the same pending invite. Exactly one may succeed; the loser is refused
// with ErrNotFound (it blocked on the invite row until the winner committed,
// then found no pending invite).
func TestAccept_ConcurrentAcceptOfSameInviteOnlyOneWins(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	b, bEmail := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), a, bEmail)
	if err != nil {
		t.Fatalf("Invite returned error: %v", err)
	}

	errs := raceAccepts(t, svc, []acceptCall{{b, invite.ID}, {b, invite.ID}})

	var successes int
	for _, err := range errs {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrNotFound):
		default:
			t.Errorf("loser returned %v, want ErrNotFound", err)
		}
	}
	if successes != 1 {
		t.Errorf("got %d successes, want exactly 1 (errs: %v)", successes, errs)
	}
}

// TestAccept_TwoDifferentInviteesRacingIntoOneSeatOnlyOneWins covers the
// capacity check: the household has one seat left and two invitees accept at
// the same moment. Without a lock both pass the size check and the household
// ends up with three members.
func TestAccept_TwoDifferentInviteesRacingIntoOneSeatOnlyOneWins(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)

	for round := 0; round < 10; round++ {
		a, _ := createTestUser(t, pool)
		b, bEmail := createTestUser(t, pool)
		c, cEmail := createTestUser(t, pool)
		inviteB, err := svc.Invite(context.Background(), a, bEmail)
		if err != nil {
			t.Fatalf("Invite b: %v", err)
		}
		inviteC, err := svc.Invite(context.Background(), a, cEmail)
		if err != nil {
			t.Fatalf("Invite c: %v", err)
		}

		errs := raceAccepts(t, svc, []acceptCall{{b, inviteB.ID}, {c, inviteC.ID}})

		var successes int
		for _, err := range errs {
			if err == nil {
				successes++
			} else if !errors.Is(err, ErrValidation) {
				t.Errorf("round %d: loser returned %v, want ErrValidation", round, err)
			}
		}
		if successes != 1 {
			t.Fatalf("round %d: %d accepts succeeded, want exactly 1 (errs: %v)", round, successes, errs)
		}
		members, err := svc.Members(context.Background(), a)
		if err != nil {
			t.Fatalf("Members: %v", err)
		}
		if len(members) != maxHouseholdSize {
			t.Fatalf("round %d: household has %d members, want %d", round, len(members), maxHouseholdSize)
		}
	}
}

func TestAccept_FailsOnceTheInviterHasLeftTheHousehold(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	b, bEmail := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), a, bEmail)
	if err != nil {
		t.Fatalf("Invite: %v", err)
	}
	bBefore, _ := svc.HouseholdIDForUser(context.Background(), b)

	// Move the inviter by raw SQL: bypassing the service means only Accept's
	// own validation stands between b and a household a is no longer in.
	var elsewhere uuid.UUID
	if err := pool.QueryRow(context.Background(), `INSERT INTO households DEFAULT VALUES RETURNING id`).Scan(&elsewhere); err != nil {
		t.Fatalf("creating household: %v", err)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE household_members SET household_id = $1 WHERE user_id = $2`, elsewhere, a); err != nil {
		t.Fatalf("moving inviter: %v", err)
	}

	_, err = svc.Accept(context.Background(), b, invite.ID)
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("Accept error = %v, want ErrValidation", err)
	}
	if got, _ := svc.HouseholdIDForUser(context.Background(), b); got != bBefore {
		t.Errorf("b was moved to %v despite the failed accept", got)
	}
}

func TestLeave_CancelsInvitesTheUserSentFromTheHouseholdTheyLeft(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	b, bEmail := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), a, bEmail)
	if err != nil {
		t.Fatalf("Invite: %v", err)
	}
	if err := svc.Leave(context.Background(), a); err != nil {
		t.Fatalf("Leave: %v", err)
	}

	_, received, err := svc.ListInvites(context.Background(), b)
	if err != nil {
		t.Fatalf("ListInvites: %v", err)
	}
	if len(received) != 0 {
		t.Errorf("b still sees %d pending invite(s) from a household a left", len(received))
	}
	if _, err := svc.Accept(context.Background(), b, invite.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Accept error = %v, want ErrNotFound", err)
	}
}

func TestAccept_CancelsInvitesTheAccepterSentFromTheirOldHousehold(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	b, bEmail := createTestUser(t, pool)
	c, _ := createTestUser(t, pool)

	fromA, err := svc.Invite(context.Background(), a, bEmail) // a invites b from a's solo household
	if err != nil {
		t.Fatalf("Invite b: %v", err)
	}
	fromC, err := svc.Invite(context.Background(), c, emailOf(t, pool, a))
	if err != nil {
		t.Fatalf("Invite a: %v", err)
	}
	if _, err := svc.Accept(context.Background(), a, fromC.ID); err != nil { // a joins c's household
		t.Fatalf("Accept: %v", err)
	}

	if _, err := svc.Accept(context.Background(), b, fromA.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("b accepting a's old invite: error = %v, want ErrNotFound", err)
	}
}

func TestAccept_FailsWhenTheInviteeNowSharesAHouseholdWithSomeoneElse(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	b, bEmail := createTestUser(t, pool)
	c, _ := createTestUser(t, pool)

	fromA, err := svc.Invite(context.Background(), a, bEmail)
	if err != nil {
		t.Fatalf("Invite from a: %v", err)
	}
	fromC, err := svc.Invite(context.Background(), c, bEmail)
	if err != nil {
		t.Fatalf("Invite from c: %v", err)
	}
	if _, err := svc.Accept(context.Background(), b, fromC.ID); err != nil {
		t.Fatalf("Accept c's invite: %v", err)
	}
	inC, _ := svc.HouseholdIDForUser(context.Background(), b)

	_, err = svc.Accept(context.Background(), b, fromA.ID)
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("Accept error = %v, want ErrValidation (b already shares a household)", err)
	}
	if got, _ := svc.HouseholdIDForUser(context.Background(), b); got != inC {
		t.Errorf("b was pulled out of c's household")
	}
}

type acceptCall struct{ user, invite uuid.UUID }

// raceAccepts runs every call at once and returns their errors in order.
func raceAccepts(t *testing.T, svc *Service, calls []acceptCall) []error {
	t.Helper()
	var wg sync.WaitGroup
	errs := make([]error, len(calls))
	start := make(chan struct{})
	for i, c := range calls {
		wg.Add(1)
		go func(i int, c acceptCall) {
			defer wg.Done()
			<-start
			_, errs[i] = svc.Accept(context.Background(), c.user, c.invite)
		}(i, c)
	}
	close(start)
	wg.Wait()
	return errs
}

func emailOf(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) string {
	t.Helper()
	var email string
	if err := pool.QueryRow(context.Background(), `SELECT email FROM users WHERE id = $1`, userID).Scan(&email); err != nil {
		t.Fatalf("reading email: %v", err)
	}
	return email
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

	// The two households differed before Decline ran, so the check above
	// can't tell a working Decline from a no-op. The invite leaving the
	// pending lists and becoming unacceptable can.
	sent, received, err := svc.ListInvites(context.Background(), b)
	if err != nil {
		t.Fatalf("ListInvites: %v", err)
	}
	if len(sent)+len(received) != 0 {
		t.Errorf("declined invite still pending: sent=%v received=%v", sent, received)
	}
	if _, err := svc.Accept(context.Background(), b, invite.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Accept after Decline: error = %v, want ErrNotFound", err)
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

func TestInvite_MatchesTheEmailRegardlessOfCase(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	_, bEmail := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), a, " "+strings.ToUpper(bEmail)+" ")
	if err != nil {
		t.Fatalf("Invite with a differently-cased email: %v", err)
	}
	if invite.InvitedEmail != bEmail {
		t.Errorf("InvitedEmail = %q, want the stored %q", invite.InvitedEmail, bEmail)
	}
}

// Deleting an account while the partner leaves at the same moment must end in
// one of two consistent states: the partner left first (they have a fresh
// household, the deleted user's household is gone) or the delete came first
// (the partner still owns the shared data). Never an error, never a partner
// with no household.
func TestDeleteAccount_RacingAPartnerLeavingStaysConsistent(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	authSvc := auth.NewService(pool, []byte("test-secret"), 15*time.Minute, time.Hour)

	signup := func(label string) (uuid.UUID, string, string) {
		email := fmt.Sprintf("race-%s-%s@example.com", label, uuid.NewString())
		res, err := authSvc.Signup(context.Background(), email, "correct-horse-battery-staple", "test")
		if err != nil {
			t.Fatalf("Signup: %v", err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, res.User.ID) })
		return res.User.ID, email, "correct-horse-battery-staple"
	}

	for round := 0; round < 10; round++ {
		leaver, _, leaverPassword := signup("deleter")
		partner, partnerEmail, _ := signup("partner")

		invite, err := svc.Invite(context.Background(), leaver, partnerEmail)
		if err != nil {
			t.Fatalf("round %d Invite: %v", round, err)
		}
		if _, err := svc.Accept(context.Background(), partner, invite.ID); err != nil {
			t.Fatalf("round %d Accept: %v", round, err)
		}

		var wg sync.WaitGroup
		var deleteErr, leaveErr error
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			deleteErr = authSvc.DeleteAccount(context.Background(), leaver, leaverPassword)
		}()
		go func() { defer wg.Done(); <-start; leaveErr = svc.Leave(context.Background(), partner) }()
		close(start)
		wg.Wait()

		if deleteErr != nil || leaveErr != nil {
			t.Fatalf("round %d: DeleteAccount error = %v, Leave error = %v, want both nil", round, deleteErr, leaveErr)
		}
		if _, err := svc.HouseholdIDForUser(context.Background(), partner); err != nil {
			t.Fatalf("round %d: the partner has no household afterwards: %v", round, err)
		}
		var stillThere bool
		if err := pool.QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1)`, leaver).Scan(&stillThere); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		if stillThere {
			t.Fatalf("round %d: the deleted user still exists", round)
		}
	}
}
