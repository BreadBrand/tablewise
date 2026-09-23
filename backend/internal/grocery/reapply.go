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

// reapplyOne mirrors Generate's merge sequence exactly (fetch the plan's
// current lines, applyDiff, applyExistingMergeDecisions, applyVerdictMerges,
// revertApprovalIfNewAmbiguity) rather than running only the last two steps.
//
// Why all four: applyVerdictMerges (verdicts.go) unconditionally deletes
// every grocery_list_auto_merges row for the list and rebuilds the set from
// scratch by reading the list's current items (listIngredients). But
// mergeItemsForIngredients (ambiguity.go), which applyVerdictMerges calls to
// actually fold one ingredient into another, DELETES the folded ingredient's
// item row and inserts a single combined row under the kept ingredient. So
// after the first successful fold of B into A, B no longer has a row on the
// list at all -- it only exists as a grocery_list_auto_merges record. If
// reapplyOne only re-ran applyExistingMergeDecisions + applyVerdictMerges (as
// it used to), a second, unrelated reapply on the same list would: (1) wipe
// every grocery_list_auto_merges row for the list, including A/B's, then (2)
// rebuild groups from listIngredients, which no longer contains B, so the
// {A,B} group can never be rediscovered and B's row is never reinserted.
// Net effect: B stays folded into A's quantity (its item row is still gone),
// but the "combined automatically" record that made that visible and
// undoable is gone too -- a silent, un-undoable merge, contradicting the
// spec's "every automatic merge is visible and undoable" promise.
//
// applyDiff is what keeps listIngredients complete: it rebuilds
// grocery_list_items from the plan's current needed lines every time, so any
// ingredient the plan still calls for is always present as its own row
// before applyExistingMergeDecisions/applyVerdictMerges look at the list --
// exactly as it is on every ordinary Generate. Skipping it is what let a
// previous fold's target quietly vanish from consideration.
//
// revertApprovalIfNewAmbiguity is the fourth step Generate always runs
// after merging; skipping it let a late verdict introduce a fresh, unresolved
// unit conflict (or ambiguity) on an already-approved list without reverting
// its approval, contradicting the approve gate (Approve itself refuses while
// either kind of conflict is unresolved).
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
