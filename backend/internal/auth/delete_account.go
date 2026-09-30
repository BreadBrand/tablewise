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
	if _, err := tx.Exec(ctx,
		`DELETE FROM recipes WHERE owner_user_id = $1
		   AND NOT EXISTS (SELECT 1 FROM plan_slots ps WHERE ps.recipe_id = recipes.id)`, userID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `DELETE FROM households WHERE id = $1`, householdID)
	return err
}
