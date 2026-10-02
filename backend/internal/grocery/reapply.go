package grocery

import (
	"context"

	"github.com/google/uuid"
)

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

	planID, _, err := listTarget(ctx, tx, listID)
	if err != nil {
		return err
	}

	rawLines, err := fetchRawLines(ctx, tx, planID)
	if err != nil {
		return err
	}
	baseUnits, err := getBaseUnits(ctx, tx)
	if err != nil {
		return err
	}
	needed := aggregateLines(rawLines, baseUnits)

	if err := applyDiff(ctx, tx, listID, needed); err != nil {
		return err
	}
	if err := applyExistingMergeDecisions(ctx, tx, userID, listID); err != nil {
		return err
	}
	if err := applyVerdictMerges(ctx, tx, userID, listID); err != nil {
		return err
	}
	if err := revertApprovalIfNewAmbiguity(ctx, tx, userID, listID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.notifyListChanged(ctx, listID)
	return nil
}
