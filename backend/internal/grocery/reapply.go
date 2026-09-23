package grocery

import (
	"context"

	"github.com/google/uuid"
)

// ReapplyVerdictsForIngredients re-runs the merge step Generate uses
// (a person's own decisions, then stored verdicts) against every grocery
// list that currently has a non-manual item for one of ingredientIDs, and
// notifies each list's household. This is how a verdict that arrives after
// a list already exists -- including a late judge verdict -- still reaches
// it (spec: "A verdict that arrives after a list exists").
//
// The "person's decisions" step needs some user's perspective; a
// household-shared list has no single owner once generated, so this uses
// the plan's original creator (weekly_plans.user_id), consistent with the
// same pre-existing per-user-decision limitation Undo already documents.
func (s *Service) ReapplyVerdictsForIngredients(ctx context.Context, ingredientIDs []uuid.UUID) error {
	if len(ingredientIDs) == 0 {
		return nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT gli.grocery_list_id, wp.user_id
		 FROM grocery_list_items gli
		 JOIN grocery_lists gl ON gl.id = gli.grocery_list_id
		 JOIN weekly_plans wp ON wp.id = gl.weekly_plan_id
		 WHERE gli.ingredient_id = ANY($1) AND gli.is_manual = false`,
		ingredientIDs,
	)
	if err != nil {
		return err
	}
	type target struct {
		listID, userID uuid.UUID
	}
	var targets []target
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.listID, &t.userID); err != nil {
			rows.Close()
			return err
		}
		targets = append(targets, t)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()

	for _, t := range targets {
		if err := s.reapplyOne(ctx, t.userID, t.listID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) reapplyOne(ctx context.Context, userID, listID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := applyExistingMergeDecisions(ctx, tx, userID, listID); err != nil {
		return err
	}
	if err := applyVerdictMerges(ctx, tx, userID, listID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.notifyListChanged(ctx, listID)
	return nil
}
