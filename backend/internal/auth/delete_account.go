package auth

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	ErrInvalidPassword = errors.New("password is incorrect")
	ErrUserNotFound    = errors.New("user not found")
)

// SessionDisconnector closes a user's open live-sync streams. After an account
// is deleted there is nobody to stream to.
type SessionDisconnector interface {
	DisconnectUser(userID uuid.UUID)
}

// WithDisconnector attaches a SessionDisconnector and returns the service for
// chaining. Optional: nil makes disconnecting a no-op.
func (s *Service) WithDisconnector(d SessionDisconnector) *Service {
	s.disconnector = d
	return s
}

// DeleteAccount permanently deletes userID after re-checking their password.
// See docs/superpowers/specs/2026-09-30-account-deletion-design.md for what
// happens to shared household data.
func (s *Service) DeleteAccount(ctx context.Context, userID uuid.UUID, password string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var passwordHash string
	if err := tx.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&passwordHash); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrUserNotFound
		}
		return err
	}
	// Any failure to verify (wrong password, or one bcrypt cannot even hash such
	// as over 72 bytes) is simply "wrong password".
	if CheckPassword(passwordHash, password) != nil {
		return ErrInvalidPassword
	}

	householdID, partnerID, err := lockAccountRows(ctx, tx, userID)
	if err != nil {
		return err
	}

	if err := handOffSharedData(ctx, tx, userID, householdID, partnerID); err != nil {
		return err
	}
	if partnerID == nil {
		if err := deleteSoloHousehold(ctx, tx, userID, householdID); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM household_invites WHERE inviting_user_id = $1 OR invited_user_id = $1`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	if s.disconnector != nil {
		s.disconnector.DisconnectUser(userID)
	}
	return nil
}

// lockAccountRows takes the row locks DeleteAccount needs, in the same order
// household.Accept uses (invites, membership, household) so the two serialize
// instead of deadlocking, then the partner's membership row so a concurrent
// Leave by the partner waits for this transaction. It returns the user's
// household and their partner, or nil when they are alone.
//
// Notes for future changes:
//   - Two partners deleting at the same moment do not deadlock only because
//     their accepted invite row survives and both take invite row locks first,
//     in id order. A future invite-cleanup job must not silently change that.
//   - Members of a FORMER household that receive plans or recipes in
//     handOffSharedData are not locked. If such a member is deleted
//     concurrently, this transaction fails safe on a foreign key, rolls back
//     and can be retried.
//   - Invite takes no locks, so an Invite racing a delete can make one side
//     fail on a foreign key; no data is affected.
func lockAccountRows(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (householdID uuid.UUID, partnerID *uuid.UUID, err error) {
	if _, err = tx.Exec(ctx,
		`SELECT id FROM household_invites WHERE inviting_user_id = $1 OR invited_user_id = $1 ORDER BY id FOR UPDATE`, userID); err != nil {
		return uuid.Nil, nil, err
	}
	if err = tx.QueryRow(ctx, `SELECT household_id FROM household_members WHERE user_id = $1 FOR UPDATE`, userID).Scan(&householdID); err != nil {
		// A concurrent DeleteAccount for the same user may have committed while
		// we waited on this lock; the membership cascaded away with the user.
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, nil, ErrUserNotFound
		}
		return uuid.Nil, nil, err
	}
	if _, err = tx.Exec(ctx, `SELECT 1 FROM households WHERE id = $1 FOR UPDATE`, householdID); err != nil {
		return uuid.Nil, nil, err
	}

	var partner uuid.UUID
	err = tx.QueryRow(ctx,
		`SELECT user_id FROM household_members WHERE household_id = $1 AND user_id <> $2 FOR UPDATE`,
		householdID, userID).Scan(&partner)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return householdID, nil, nil
	case err != nil:
		return uuid.Nil, nil, err
	}
	return householdID, &partner, nil
}

// deleteSoloHousehold removes everything in a household whose only member is
// the user: all its plans (including ones a former member created, which would
// otherwise block deleting the household row), the user's recipes that no plan
// slot still references, and the household itself (its membership and invites
// go by cascade). A recipe still referenced from a household with no members is
// left to the existing ON DELETE SET NULL rather than failing the deletion on
// the slot's foreign key.
func deleteSoloHousehold(ctx context.Context, tx pgx.Tx, userID, householdID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `DELETE FROM weekly_plans WHERE household_id = $1`, householdID); err != nil {
		return err
	}
	// After the hand-off, every plan still created by the user is in a household
	// with no other member (they would cascade with the user row anyway). Remove
	// them now so the recipes they reference are not left ownerless by the
	// recipe delete below.
	if _, err := tx.Exec(ctx, `DELETE FROM weekly_plans WHERE user_id = $1`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`DELETE FROM recipes WHERE owner_user_id = $1
		   AND NOT EXISTS (SELECT 1 FROM plan_slots ps WHERE ps.recipe_id = recipes.id)`, userID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `DELETE FROM households WHERE id = $1`, householdID)
	return err
}

// handOffSharedData gives plans and recipes the user created to the people who
// still use them, so deleting the user row (plans cascade on user_id, recipes
// would be orphaned) does not take a household's data with it.
func handOffSharedData(ctx context.Context, tx pgx.Tx, userID, householdID uuid.UUID, partnerID *uuid.UUID) error {
	// Plans the user created, in any household that has another member: the
	// current one and any earlier one a partner stayed in.
	if _, err := tx.Exec(ctx,
		`UPDATE weekly_plans wp SET user_id = m.user_id
		 FROM (SELECT DISTINCT ON (household_id) household_id, user_id
		       FROM household_members WHERE user_id <> $1
		       ORDER BY household_id, user_id) m
		 WHERE wp.user_id = $1 AND wp.household_id = m.household_id`, userID); err != nil {
		return err
	}

	// Recipes the user owns that some household's plan still uses go to a
	// member of that household. Recipe visibility follows the owner's current
	// household, so a recipe can be used by both the current household and a
	// former one; the current household ($2) wins, so the current partner never
	// loses a recipe on their own plans.
	if _, err := tx.Exec(ctx,
		`UPDATE recipes r SET owner_user_id = m.user_id
		 FROM (SELECT DISTINCT ON (ps.recipe_id) ps.recipe_id, hm.user_id
		       FROM plan_slots ps
		       JOIN recipes ro ON ro.id = ps.recipe_id AND ro.owner_user_id = $1
		       JOIN weekly_plans wp ON wp.id = ps.weekly_plan_id
		       JOIN household_members hm ON hm.household_id = wp.household_id AND hm.user_id <> $1
		       ORDER BY ps.recipe_id, (wp.household_id = $2) DESC, hm.user_id) m
		 WHERE r.id = m.recipe_id`, userID, householdID); err != nil {
		return err
	}

	// Everything else the user owns goes to their partner, if they have one.
	// (Alone, deleteSoloHousehold removes what is left.)
	if partnerID != nil {
		if _, err := tx.Exec(ctx, `UPDATE recipes SET owner_user_id = $1 WHERE owner_user_id = $2`, *partnerID, userID); err != nil {
			return err
		}
	}
	return nil
}
