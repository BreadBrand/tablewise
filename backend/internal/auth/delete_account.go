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

type SessionDisconnector interface {
	DisconnectUser(userID uuid.UUID)
}

func (s *Service) WithDisconnector(d SessionDisconnector) *Service {
	s.disconnector = d
	return s
}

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

func lockAccountRows(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (householdID uuid.UUID, partnerID *uuid.UUID, err error) {
	if _, err = tx.Exec(ctx,
		`SELECT id FROM household_invites WHERE inviting_user_id = $1 OR invited_user_id = $1 ORDER BY id FOR UPDATE`, userID); err != nil {
		return uuid.Nil, nil, err
	}
	if err = tx.QueryRow(ctx, `SELECT household_id FROM household_members WHERE user_id = $1 FOR UPDATE`, userID).Scan(&householdID); err != nil {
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

func deleteSoloHousehold(ctx context.Context, tx pgx.Tx, userID, householdID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `DELETE FROM weekly_plans WHERE household_id = $1`, householdID); err != nil {
		return err
	}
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

func handOffSharedData(ctx context.Context, tx pgx.Tx, userID, householdID uuid.UUID, partnerID *uuid.UUID) error {
	if _, err := tx.Exec(ctx,
		`UPDATE weekly_plans wp SET user_id = m.user_id
		 FROM (SELECT DISTINCT ON (household_id) household_id, user_id
		       FROM household_members WHERE user_id <> $1
		       ORDER BY household_id, user_id) m
		 WHERE wp.user_id = $1 AND wp.household_id = m.household_id`, userID); err != nil {
		return err
	}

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

	if partnerID != nil {
		if _, err := tx.Exec(ctx, `UPDATE recipes SET owner_user_id = $1 WHERE owner_user_id = $2`, *partnerID, userID); err != nil {
			return err
		}
	}
	return nil
}
