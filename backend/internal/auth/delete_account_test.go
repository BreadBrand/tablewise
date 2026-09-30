package auth

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func rowExists(t *testing.T, pool *pgxpool.Pool, query string, args ...any) bool {
	t.Helper()
	var exists bool
	if err := pool.QueryRow(context.Background(), "SELECT EXISTS ("+query+")", args...).Scan(&exists); err != nil {
		t.Fatalf("checking %q: %v", query, err)
	}
	return exists
}

func userHousehold(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT household_id FROM household_members WHERE user_id = $1`, userID).Scan(&id); err != nil {
		t.Fatalf("household of %v: %v", userID, err)
	}
	return id
}

// insertHousehold makes a household with no members (an orphan), cleaned up
// when the test ends.
func insertHousehold(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `INSERT INTO households DEFAULT VALUES RETURNING id`).Scan(&id); err != nil {
		t.Fatalf("creating household: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM weekly_plans WHERE household_id = $1`, id)
		_, _ = pool.Exec(context.Background(), `DELETE FROM households WHERE id = $1`, id)
	})
	return id
}

// moveToHousehold puts userID into householdID by raw SQL, the way a completed
// invite would.
func moveToHousehold(t *testing.T, pool *pgxpool.Pool, userID, householdID uuid.UUID) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `UPDATE household_members SET household_id = $1 WHERE user_id = $2`, householdID, userID); err != nil {
		t.Fatalf("moving %v into %v: %v", userID, householdID, err)
	}
}

func insertRecipe(t *testing.T, pool *pgxpool.Pool, owner *uuid.UUID, title string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(context.Background(),
		`INSERT INTO recipes (owner_user_id, title, instructions, servings, source_type)
		 VALUES ($1, $2, ARRAY['N/A'], 1, 'manual') RETURNING id`, owner, title).Scan(&id)
	if err != nil {
		t.Fatalf("creating recipe: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM plan_slots WHERE recipe_id = $1`, id)
		_, _ = pool.Exec(context.Background(), `DELETE FROM recipes WHERE id = $1`, id)
	})
	return id
}

func insertPlan(t *testing.T, pool *pgxpool.Pool, createdBy, householdID uuid.UUID, weekStart string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(context.Background(),
		`INSERT INTO weekly_plans (user_id, household_id, week_start_date) VALUES ($1, $2, $3) RETURNING id`,
		createdBy, householdID, weekStart).Scan(&id)
	if err != nil {
		t.Fatalf("creating plan: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM weekly_plans WHERE id = $1`, id) })
	return id
}

func insertSlot(t *testing.T, pool *pgxpool.Pool, planID, recipeID uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(context.Background(),
		`INSERT INTO plan_slots (weekly_plan_id, day_of_week, meal_type, slot_order, recipe_id, servings_multiplier)
		 VALUES ($1, 0, 'dinner', 0, $2, 1) RETURNING id`, planID, recipeID).Scan(&id)
	if err != nil {
		t.Fatalf("creating slot: %v", err)
	}
	return id
}

func insertList(t *testing.T, pool *pgxpool.Pool, planID uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `INSERT INTO grocery_lists (weekly_plan_id) VALUES ($1) RETURNING id`, planID).Scan(&id); err != nil {
		t.Fatalf("creating grocery list: %v", err)
	}
	return id
}

type recordingDisconnector struct {
	mu  sync.Mutex
	ids []uuid.UUID
}

func (r *recordingDisconnector) DisconnectUser(id uuid.UUID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ids = append(r.ids, id)
}

func (r *recordingDisconnector) disconnected() []uuid.UUID {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]uuid.UUID(nil), r.ids...)
}

func TestDeleteAccount_WrongPasswordChangesNothing(t *testing.T) {
	svc := newTestService(t)
	rec := &recordingDisconnector{}
	svc.WithDisconnector(rec)
	_, _, res := signupTestUser(t, svc)

	err := svc.DeleteAccount(context.Background(), res.User.ID, "not-the-password")
	if !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("DeleteAccount error = %v, want ErrInvalidPassword", err)
	}
	if !rowExists(t, svc.pool, `SELECT 1 FROM users WHERE id = $1`, res.User.ID) {
		t.Error("the user was deleted despite the wrong password")
	}
	if got := rec.disconnected(); len(got) != 0 {
		t.Errorf("streams were disconnected %v after a failed delete", got)
	}
}

func TestDeleteAccount_PasswordOverBcryptLimitIsJustWrong(t *testing.T) {
	svc := newTestService(t)
	_, _, res := signupTestUser(t, svc)

	err := svc.DeleteAccount(context.Background(), res.User.ID, strings.Repeat("x", 100))
	if !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("DeleteAccount error = %v, want ErrInvalidPassword (not a 500)", err)
	}
}

func TestDeleteAccount_UnknownUserIsNotFound(t *testing.T) {
	svc := newTestService(t)

	err := svc.DeleteAccount(context.Background(), uuid.New(), "whatever-password")
	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("DeleteAccount error = %v, want ErrUserNotFound", err)
	}
}

func TestDeleteAccount_DeletingTwiceTheSecondIsNotFound(t *testing.T) {
	svc := newTestService(t)
	_, password, res := signupTestUser(t, svc)

	if err := svc.DeleteAccount(context.Background(), res.User.ID, password); err != nil {
		t.Fatalf("first DeleteAccount: %v", err)
	}
	if err := svc.DeleteAccount(context.Background(), res.User.ID, password); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("second DeleteAccount error = %v, want ErrUserNotFound", err)
	}
}

func TestDeleteAccount_BrandNewAccountDeletesCleanly(t *testing.T) {
	svc := newTestService(t)
	rec := &recordingDisconnector{}
	svc.WithDisconnector(rec)
	_, password, res := signupTestUser(t, svc)
	household := userHousehold(t, svc.pool, res.User.ID)

	if err := svc.DeleteAccount(context.Background(), res.User.ID, password); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	if rowExists(t, svc.pool, `SELECT 1 FROM users WHERE id = $1`, res.User.ID) {
		t.Error("user row still exists")
	}
	if rowExists(t, svc.pool, `SELECT 1 FROM households WHERE id = $1`, household) {
		t.Error("the user's solo household still exists")
	}
	if got := rec.disconnected(); len(got) != 1 || got[0] != res.User.ID {
		t.Errorf("disconnected = %v, want exactly [%v]", got, res.User.ID)
	}
}

func TestDeleteAccount_SoloUserLosesEverythingTheyOwned(t *testing.T) {
	svc := newTestService(t)
	pool := svc.pool
	_, password, res := signupTestUser(t, svc)
	uid := res.User.ID
	household := userHousehold(t, pool, uid)

	recipe := insertRecipe(t, pool, &uid, "Mine")
	plan := insertPlan(t, pool, uid, household, "2026-09-06")
	insertSlot(t, pool, plan, recipe)
	list := insertList(t, pool, plan)

	// A plan in the same household created by someone who has since left.
	_, _, formerPartner := signupTestUser(t, svc)
	formerPlan := insertPlan(t, pool, formerPartner.User.ID, household, "2026-09-13")

	if err := svc.DeleteAccount(context.Background(), uid, password); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}

	for _, gone := range []struct {
		name, query string
		id          uuid.UUID
	}{
		{"user", `SELECT 1 FROM users WHERE id = $1`, uid},
		{"household", `SELECT 1 FROM households WHERE id = $1`, household},
		{"plan", `SELECT 1 FROM weekly_plans WHERE id = $1`, plan},
		{"plan slots", `SELECT 1 FROM plan_slots WHERE weekly_plan_id = $1`, plan},
		{"grocery list", `SELECT 1 FROM grocery_lists WHERE id = $1`, list},
		{"recipe", `SELECT 1 FROM recipes WHERE id = $1`, recipe},
		{"former partner's plan", `SELECT 1 FROM weekly_plans WHERE id = $1`, formerPlan},
	} {
		if rowExists(t, pool, gone.query, gone.id) {
			t.Errorf("%s still exists after deleting a solo account", gone.name)
		}
	}
	if !rowExists(t, pool, `SELECT 1 FROM users WHERE id = $1`, formerPartner.User.ID) {
		t.Error("the former partner's account was deleted too")
	}
}

func TestDeleteAccount_RemovesInvitesSentAndReceived(t *testing.T) {
	svc := newTestService(t)
	pool := svc.pool
	_, password, res := signupTestUser(t, svc)
	uid := res.User.ID
	household := userHousehold(t, pool, uid)
	_, _, invitee := signupTestUser(t, svc)
	_, _, inviter := signupTestUser(t, svc)
	inviterHousehold := userHousehold(t, pool, inviter.User.ID)
	_, _, former := signupTestUser(t, svc)

	for _, row := range []struct {
		household, from, to uuid.UUID
		status              string
	}{
		{household, uid, invitee.User.ID, "pending"},             // sent by the user
		{inviterHousehold, inviter.User.ID, uid, "pending"},      // received by the user
		{household, former.User.ID, invitee.User.ID, "canceled"}, // old invite from a former member of this household
	} {
		if _, err := pool.Exec(context.Background(),
			`INSERT INTO household_invites (household_id, inviting_user_id, invited_user_id, status) VALUES ($1, $2, $3, $4)`,
			row.household, row.from, row.to, row.status); err != nil {
			t.Fatalf("inserting invite: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM household_invites WHERE inviting_user_id = ANY($1)`, []uuid.UUID{inviter.User.ID, former.User.ID})
	})

	if err := svc.DeleteAccount(context.Background(), uid, password); err != nil {
		t.Fatalf("DeleteAccount (a user with invite history must be deletable): %v", err)
	}
	if rowExists(t, pool, `SELECT 1 FROM household_invites WHERE inviting_user_id = $1 OR invited_user_id = $1`, uid) {
		t.Error("an invite referencing the deleted user remains")
	}
	for _, id := range []uuid.UUID{invitee.User.ID, inviter.User.ID, former.User.ID} {
		if !rowExists(t, pool, `SELECT 1 FROM users WHERE id = $1`, id) {
			t.Errorf("user %v was deleted along with the invite", id)
		}
	}
	if !rowExists(t, pool, `SELECT 1 FROM households WHERE id = $1`, inviterHousehold) {
		t.Error("the inviter's household was deleted")
	}
}

func TestDeleteAccount_RefreshTokensStopWorking(t *testing.T) {
	svc := newTestService(t)
	_, password, res := signupTestUser(t, svc)

	if err := svc.DeleteAccount(context.Background(), res.User.ID, password); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	if _, err := svc.RefreshAccessToken(context.Background(), res.RefreshToken); !errors.Is(err, ErrRefreshTokenInvalid) {
		t.Errorf("RefreshAccessToken after deletion = %v, want ErrRefreshTokenInvalid", err)
	}
}

func TestDeleteAccount_ConcurrentDoubleDeleteSecondIsNotFound(t *testing.T) {
	svc := newTestService(t)
	for round := 0; round < 10; round++ {
		_, password, res := signupTestUser(t, svc)

		var wg sync.WaitGroup
		errs := make([]error, 2)
		start := make(chan struct{})
		for i := range errs {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				errs[i] = svc.DeleteAccount(context.Background(), res.User.ID, password)
			}(i)
		}
		close(start)
		wg.Wait()

		nils, notFound := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				nils++
			case errors.Is(err, ErrUserNotFound):
				notFound++
			default:
				t.Errorf("round %d: unexpected error %v", round, err)
			}
		}
		if nils != 1 || notFound != 1 {
			t.Errorf("round %d: got %d successes and %d not-found, want 1 and 1 (errs=%v)", round, nils, notFound, errs)
		}
	}
}

func ownerOf(t *testing.T, pool *pgxpool.Pool, recipeID uuid.UUID) *uuid.UUID {
	t.Helper()
	var owner *uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT owner_user_id FROM recipes WHERE id = $1`, recipeID).Scan(&owner); err != nil {
		t.Fatalf("owner of recipe %v: %v", recipeID, err)
	}
	return owner
}

func creatorOf(t *testing.T, pool *pgxpool.Pool, planID uuid.UUID) uuid.UUID {
	t.Helper()
	var creator uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT user_id FROM weekly_plans WHERE id = $1`, planID).Scan(&creator); err != nil {
		t.Fatalf("creator of plan %v: %v", planID, err)
	}
	return creator
}

func TestDeleteAccount_PartnerKeepsThePlansGroceryListAndRecipes(t *testing.T) {
	svc := newTestService(t)
	pool := svc.pool
	_, password, res := signupTestUser(t, svc)
	_, _, partnerRes := signupTestUser(t, svc)
	uid, partner := res.User.ID, partnerRes.User.ID
	shared := userHousehold(t, pool, uid)
	moveToHousehold(t, pool, partner, shared)

	usedRecipe := insertRecipe(t, pool, &uid, "Used in the plan")
	unusedRecipe := insertRecipe(t, pool, &uid, "Not planned")
	plan := insertPlan(t, pool, uid, shared, "2026-09-06")
	slot := insertSlot(t, pool, plan, usedRecipe)
	list := insertList(t, pool, plan)

	if err := svc.DeleteAccount(context.Background(), uid, password); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}

	if !rowExists(t, pool, `SELECT 1 FROM households WHERE id = $1`, shared) {
		t.Fatal("the shared household was deleted")
	}
	if !rowExists(t, pool, `SELECT 1 FROM plan_slots WHERE id = $1`, slot) {
		t.Error("the partner lost a plan slot")
	}
	if !rowExists(t, pool, `SELECT 1 FROM grocery_lists WHERE id = $1`, list) {
		t.Error("the partner lost the grocery list")
	}
	if got := creatorOf(t, pool, plan); got != partner {
		t.Errorf("plan creator = %v, want the partner %v", got, partner)
	}
	for name, recipe := range map[string]uuid.UUID{"used": usedRecipe, "unused": unusedRecipe} {
		if got := ownerOf(t, pool, recipe); got == nil || *got != partner {
			t.Errorf("the %s recipe owner = %v, want the partner %v", name, got, partner)
		}
	}
	if userHousehold(t, pool, partner) != shared {
		t.Error("the partner is no longer in the shared household")
	}
}

func TestDeleteAccount_FormerHouseholdKeepsPlansAndRecipesItStillUses(t *testing.T) {
	svc := newTestService(t)
	pool := svc.pool
	_, password, res := signupTestUser(t, svc)
	_, _, formerPartnerRes := signupTestUser(t, svc)
	uid, formerPartner := res.User.ID, formerPartnerRes.User.ID
	// The user left this household earlier; the former partner stayed and still
	// plans with things the user created.
	formerHousehold := userHousehold(t, pool, formerPartner)

	recipe := insertRecipe(t, pool, &uid, "Still on the old plan")
	plan := insertPlan(t, pool, uid, formerHousehold, "2026-09-06")
	slot := insertSlot(t, pool, plan, recipe)
	list := insertList(t, pool, plan)

	if err := svc.DeleteAccount(context.Background(), uid, password); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}

	if !rowExists(t, pool, `SELECT 1 FROM weekly_plans WHERE id = $1`, plan) ||
		!rowExists(t, pool, `SELECT 1 FROM plan_slots WHERE id = $1`, slot) ||
		!rowExists(t, pool, `SELECT 1 FROM grocery_lists WHERE id = $1`, list) {
		t.Fatal("the former household lost a plan, slot or grocery list it was still using")
	}
	if got := creatorOf(t, pool, plan); got != formerPartner {
		t.Errorf("plan creator = %v, want the former partner %v", got, formerPartner)
	}
	if got := ownerOf(t, pool, recipe); got == nil || *got != formerPartner {
		t.Errorf("recipe owner = %v, want the former partner %v, who can now open and edit it", got, formerPartner)
	}
}

func TestDeleteAccount_RecipeUsedOnlyByAHouseholdWithNoMembersDoesNotBlockDeletion(t *testing.T) {
	svc := newTestService(t)
	pool := svc.pool
	_, password, res := signupTestUser(t, svc)
	_, _, otherRes := signupTestUser(t, svc)
	uid := res.User.ID

	orphan := insertHousehold(t, pool)
	recipe := insertRecipe(t, pool, &uid, "Referenced from an abandoned household")
	plan := insertPlan(t, pool, otherRes.User.ID, orphan, "2026-09-06")
	insertSlot(t, pool, plan, recipe)

	if err := svc.DeleteAccount(context.Background(), uid, password); err != nil {
		t.Fatalf("DeleteAccount failed on the slot's foreign key: %v", err)
	}
	if !rowExists(t, pool, `SELECT 1 FROM recipes WHERE id = $1`, recipe) {
		t.Error("the recipe was deleted while a plan slot still references it")
	}
	if got := ownerOf(t, pool, recipe); got != nil {
		t.Errorf("recipe owner = %v, want none", *got)
	}
}

func TestDeleteAccount_OnlyTheDeletedUsersMergeDecisionsGo(t *testing.T) {
	svc := newTestService(t)
	pool := svc.pool
	_, password, res := signupTestUser(t, svc)
	_, _, partnerRes := signupTestUser(t, svc)
	uid, partner := res.User.ID, partnerRes.User.ID
	moveToHousehold(t, pool, partner, userHousehold(t, pool, uid))

	var a, b uuid.UUID
	for _, id := range []*uuid.UUID{&a, &b} {
		if err := pool.QueryRow(context.Background(),
			`INSERT INTO ingredients (name) VALUES ($1) RETURNING id`, "del-test-"+uuid.NewString()).Scan(id); err != nil {
			t.Fatalf("creating ingredient: %v", err)
		}
		ingredient := *id
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM ingredients WHERE id = $1`, ingredient) })
	}
	lo, hi := a, b
	if lo.String() > hi.String() {
		lo, hi = hi, lo
	}
	for _, owner := range []uuid.UUID{uid, partner} {
		if _, err := pool.Exec(context.Background(),
			`INSERT INTO ingredient_merge_decisions (user_id, ingredient_a_id, ingredient_b_id, decision) VALUES ($1, $2, $3, 'separate')`,
			owner, lo, hi); err != nil {
			t.Fatalf("inserting merge decision: %v", err)
		}
	}

	if err := svc.DeleteAccount(context.Background(), uid, password); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	if rowExists(t, pool, `SELECT 1 FROM ingredient_merge_decisions WHERE user_id = $1`, uid) {
		t.Error("the deleted user's merge decision remains")
	}
	if !rowExists(t, pool, `SELECT 1 FROM ingredient_merge_decisions WHERE user_id = $1`, partner) {
		t.Error("the partner's merge decision was removed")
	}
}

func TestDeleteAccount_SoloUsersRecipeUsedOnlyByTheirOwnAbandonedHouseholdIsDeleted(t *testing.T) {
	svc := newTestService(t)
	pool := svc.pool
	_, password, res := signupTestUser(t, svc)
	uid := res.User.ID

	// A household the user left behind when they joined someone else's: no
	// members, but their own plan, slot and grocery list remain in it.
	abandoned := insertHousehold(t, pool)
	recipe := insertRecipe(t, pool, &uid, "Planned in the abandoned household")
	plan := insertPlan(t, pool, uid, abandoned, "2026-09-06")
	slot := insertSlot(t, pool, plan, recipe)
	list := insertList(t, pool, plan)

	if err := svc.DeleteAccount(context.Background(), uid, password); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	for _, gone := range []struct {
		name, query string
		id          uuid.UUID
	}{
		{"recipe", `SELECT 1 FROM recipes WHERE id = $1`, recipe},
		{"plan", `SELECT 1 FROM weekly_plans WHERE id = $1`, plan},
		{"plan slot", `SELECT 1 FROM plan_slots WHERE id = $1`, slot},
		{"grocery list", `SELECT 1 FROM grocery_lists WHERE id = $1`, list},
	} {
		if rowExists(t, pool, gone.query, gone.id) {
			t.Errorf("the %s survived as ownerless data after deleting the account", gone.name)
		}
	}
}

func TestDeleteAccount_RecipeUsedByCurrentAndFormerHouseholdGoesToCurrentPartner(t *testing.T) {
	svc := newTestService(t)
	pool := svc.pool

	for round := 0; round < 4; round++ {
		_, password, res := signupTestUser(t, svc)
		_, _, a := signupTestUser(t, svc)
		_, _, b := signupTestUser(t, svc)
		uid := res.User.ID
		// Whichever of a and b has the lower id is the former partner, so a
		// hand-off that picks by id order would pick the wrong household.
		former, current := a.User.ID, b.User.ID
		if current.String() < former.String() {
			former, current = current, former
		}
		shared := userHousehold(t, pool, uid)
		moveToHousehold(t, pool, current, shared)
		formerHousehold := userHousehold(t, pool, former)

		recipe := insertRecipe(t, pool, &uid, "Planned in both households")
		insertSlot(t, pool, insertPlan(t, pool, uid, formerHousehold, "2026-09-06"), recipe)
		insertSlot(t, pool, insertPlan(t, pool, current, shared, "2026-09-13"), recipe)

		if err := svc.DeleteAccount(context.Background(), uid, password); err != nil {
			t.Fatalf("round %d DeleteAccount: %v", round, err)
		}
		if got := ownerOf(t, pool, recipe); got == nil || *got != current {
			t.Errorf("round %d: recipe owner = %v, want the current partner %v (former partner is %v)", round, got, current, former)
		}
	}
}
