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
	"github.com/jackc/pgx/v5"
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

// waitForBlocked polls until a backend other than excluded is blocked behind
// any of blockers (pg_blocking_pids), and returns its pid. Counting only
// backends blocked behind this test's own transactions keeps the ordering
// independent of unrelated lock waiters in the shared database (other
// packages, other tests), which a plain wait_event_type = 'Lock' count is not.
func waitForBlocked(t *testing.T, pool *pgxpool.Pool, blockers []int32, excluded int32) int32 {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var pid *int32
		if err := pool.QueryRow(context.Background(),
			`SELECT pid FROM pg_stat_activity
			  WHERE datname = current_database() AND wait_event_type = 'Lock'
			    AND pid <> $2 AND pg_blocking_pids(pid) && $1::int[]
			  ORDER BY pid LIMIT 1`, blockers, excluded).Scan(&pid); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("looking for blocked backends: %v", err)
		}
		if pid != nil {
			t.Logf("backend %d is blocked behind %v", *pid, blockers)
			return *pid
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for a backend blocked behind %v", blockers)
	return 0
}

// Deleting an account while the partner leaves must end in one of two
// consistent states, and this test forces each one. The test holds the
// partner's membership row lock, starts operation A, waits until it is blocked
// behind the test's lock, starts operation B, waits until a second backend is
// blocked behind the test's lock or A, then releases the lock.
// Postgres grants a row lock to waiters in queue order, so A runs first.
//
//	delete-first: the delete hands the shared plans and recipes to the partner,
//	  then Leave moves the partner to a fresh household; the shared household
//	  stays behind with no members (Leave's contract: the leaver starts fresh).
//	leave-first: the partner leaves, the delete sees the user alone and removes
//	  the shared household with everything in it.
func TestDeleteAccount_RacingAPartnerLeavingStaysConsistent(t *testing.T) {
	const password = "correct-horse-battery-staple"
	for _, deleteFirst := range []bool{true, false} {
		name := "leave-first"
		if deleteFirst {
			name = "delete-first"
		}
		t.Run(name, func(t *testing.T) {
			for round := 0; round < 3; round++ {
				raceRound(t, deleteFirst, password)
			}
		})
	}
}

func raceRound(t *testing.T, deleteFirst bool, password string) {
	ctx := context.Background()
	pool := testPool(t)
	svc := NewService(pool)
	authSvc := auth.NewService(pool, []byte("test-secret"), 15*time.Minute, time.Hour)

	var users []uuid.UUID
	var households []uuid.UUID
	t.Cleanup(func() {
		exec := func(q string, args ...any) {
			if _, err := pool.Exec(ctx, q, args...); err != nil {
				t.Logf("cleanup leaked rows (%s): %v", q, err)
			}
		}
		// Households the partner ended up in (Leave creates one).
		for _, u := range users {
			var h uuid.UUID
			if err := pool.QueryRow(ctx, `SELECT household_id FROM household_members WHERE user_id = $1`, u).Scan(&h); err == nil {
				households = append(households, h)
			}
		}
		exec(`DELETE FROM weekly_plans WHERE household_id = ANY($1) OR user_id = ANY($2)`, households, users)
		exec(`DELETE FROM recipes WHERE owner_user_id = ANY($1)`, users)
		exec(`DELETE FROM household_invites WHERE inviting_user_id = ANY($1) OR invited_user_id = ANY($1) OR household_id = ANY($2)`, users, households)
		exec(`DELETE FROM users WHERE id = ANY($1)`, users)
		exec(`DELETE FROM households WHERE id = ANY($1)`, households)
	})

	signup := func(label string) (uuid.UUID, string) {
		email := fmt.Sprintf("race-%s-%s@example.com", label, uuid.NewString())
		res, err := authSvc.Signup(ctx, email, password, "test")
		if err != nil {
			t.Fatalf("Signup: %v", err)
		}
		users = append(users, res.User.ID)
		return res.User.ID, email
	}
	deleter, _ := signup("deleter")
	partner, partnerEmail := signup("partner")

	partnerStart, err := svc.HouseholdIDForUser(ctx, partner)
	if err != nil {
		t.Fatalf("HouseholdIDForUser: %v", err)
	}
	households = append(households, partnerStart)

	invite, err := svc.Invite(ctx, deleter, partnerEmail)
	if err != nil {
		t.Fatalf("Invite: %v", err)
	}
	if _, err := svc.Accept(ctx, partner, invite.ID); err != nil {
		t.Fatalf("Accept: %v", err)
	}
	shared, err := svc.HouseholdIDForUser(ctx, deleter)
	if err != nil {
		t.Fatalf("HouseholdIDForUser: %v", err)
	}
	households = append(households, shared)

	var planID, recipeID uuid.UUID
	if err := pool.QueryRow(ctx,
		`INSERT INTO weekly_plans (user_id, household_id, week_start_date) VALUES ($1, $2, '2026-01-05') RETURNING id`,
		deleter, shared).Scan(&planID); err != nil {
		t.Fatalf("seeding plan: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO recipes (owner_user_id, title, instructions, servings, source_type)
		 VALUES ($1, 'race recipe', ARRAY['N/A'], 1, 'manual') RETURNING id`, deleter).Scan(&recipeID); err != nil {
		t.Fatalf("seeding recipe: %v", err)
	}

	// Hold the partner's membership row so both operations queue behind it.
	lockTx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	var wg sync.WaitGroup
	// Registered after the row cleanup above, so it runs first (LIFO): on every
	// exit path, including a fatal in a wait loop, release the lock and wait for
	// the goroutines before any cleanup DELETE runs.
	t.Cleanup(func() {
		_ = lockTx.Rollback(ctx)
		wg.Wait()
	})
	var holderPid int32
	if err := lockTx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&holderPid); err != nil {
		t.Fatalf("backend pid: %v", err)
	}
	if _, err := lockTx.Exec(ctx, `SELECT 1 FROM household_members WHERE user_id = $1 FOR UPDATE`, partner); err != nil {
		t.Fatalf("locking partner membership: %v", err)
	}

	del := func() error { return authSvc.DeleteAccount(ctx, deleter, password) }
	leave := func() error { return svc.Leave(ctx, partner) }
	first, second := leave, del
	if deleteFirst {
		first, second = del, leave
	}
	var firstErr, secondErr error
	wg.Add(1)
	go func() { defer wg.Done(); firstErr = first() }()
	// A is the only operation started, so the only backend blocked behind the
	// holder is A's. B then queues behind the holder (or A's locks).
	aPid := waitForBlocked(t, pool, []int32{holderPid}, 0)
	wg.Add(1)
	go func() { defer wg.Done(); secondErr = second() }()
	waitForBlocked(t, pool, []int32{holderPid, aPid}, aPid)
	if err := lockTx.Commit(ctx); err != nil {
		t.Fatalf("releasing lock: %v", err)
	}
	wg.Wait()

	if firstErr != nil || secondErr != nil {
		t.Fatalf("first op error = %v, second op error = %v, want both nil", firstErr, secondErr)
	}
	exists := func(q string, id uuid.UUID) bool {
		var b bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS (`+q+`)`, id).Scan(&b); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return b
	}
	if exists(`SELECT 1 FROM users WHERE id = $1`, deleter) {
		t.Fatal("the deleted user still exists")
	}
	partnerHH, err := svc.HouseholdIDForUser(ctx, partner)
	if err != nil {
		t.Fatalf("the partner has no household afterwards: %v", err)
	}
	households = append(households, partnerHH)
	if partnerHH == shared {
		t.Fatal("the partner is still in the shared household")
	}

	if deleteFirst {
		if !exists(`SELECT 1 FROM households WHERE id = $1`, shared) {
			t.Error("shared household should remain (empty) when the delete came first")
		}
		if exists(`SELECT 1 FROM household_members WHERE household_id = $1`, shared) {
			t.Error("shared household should have no members")
		}
		var planUser uuid.UUID
		if err := pool.QueryRow(ctx, `SELECT user_id FROM weekly_plans WHERE id = $1`, planID).Scan(&planUser); err != nil {
			t.Fatalf("seeded plan missing: %v", err)
		}
		if planUser != partner {
			t.Errorf("plan user = %v, want handed off to partner %v", planUser, partner)
		}
		var owner *uuid.UUID
		if err := pool.QueryRow(ctx, `SELECT owner_user_id FROM recipes WHERE id = $1`, recipeID).Scan(&owner); err != nil {
			t.Fatalf("seeded recipe missing: %v", err)
		}
		if owner == nil || *owner != partner {
			t.Errorf("recipe owner = %v, want handed off to partner %v", owner, partner)
		}
		return
	}
	if exists(`SELECT 1 FROM households WHERE id = $1`, shared) {
		t.Error("shared household should be gone when the partner left first")
	}
	if exists(`SELECT 1 FROM weekly_plans WHERE id = $1`, planID) {
		t.Error("seeded plan should be gone when the partner left first")
	}
	if exists(`SELECT 1 FROM recipes WHERE id = $1`, recipeID) {
		t.Error("seeded recipe should be gone when the partner left first")
	}
}
