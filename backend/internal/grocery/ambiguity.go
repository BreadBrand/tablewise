package grocery

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/google/uuid"
)

// similarityThreshold is the pg_trgm cutoff for two ingredient names being
// flagged as possibly-the-same. Chosen to catch "olive oil" vs. "extra
// virgin olive oil" (the contract's own example) without being so loose it
// flags unrelated ingredients that merely share a common word.
const similarityThreshold = 0.4

type IngredientRef struct {
	ID   uuid.UUID
	Name string
}

// AmbiguousPair is never persisted -- ambiguous_pairs isn't a table. It's
// recomputed by detectAmbiguities every time it's needed, so ID is a
// synthetic, deterministic value derived from the two ingredient ids
// (already sorted low/high) rather than a stored row's primary key.
type AmbiguousPair struct {
	ID          string
	IngredientA IngredientRef
	IngredientB IngredientRef
	// Hint is the judge's own reason when the pair has a stored "unsure"
	// verdict, shown under the prompt; nil when there is no verdict.
	Hint *string
}

func sortIDs(a, b uuid.UUID) (lo, hi uuid.UUID) {
	if bytes.Compare(a[:], b[:]) > 0 {
		return b, a
	}
	return a, b
}

func pairID(a, b uuid.UUID) string {
	lo, hi := sortIDs(a, b)
	return lo.String() + "_" + hi.String()
}

func parsePairID(id string) (a, b uuid.UUID, err error) {
	parts := strings.SplitN(id, "_", 2)
	if len(parts) != 2 {
		return uuid.UUID{}, uuid.UUID{}, fmt.Errorf("malformed pair id")
	}
	a, err = uuid.Parse(parts[0])
	if err != nil {
		return uuid.UUID{}, uuid.UUID{}, fmt.Errorf("malformed pair id: %w", err)
	}
	b, err = uuid.Parse(parts[1])
	if err != nil {
		return uuid.UUID{}, uuid.UUID{}, fmt.Errorf("malformed pair id: %w", err)
	}
	return a, b, nil
}

func checkListOwnership(ctx context.Context, q queryer, userID, listID uuid.UUID) error {
	var planHouseholdID uuid.UUID
	err := q.QueryRow(ctx,
		`SELECT wp.household_id FROM grocery_lists gl
		 JOIN weekly_plans wp ON wp.id = gl.weekly_plan_id
		 WHERE gl.id = $1`,
		listID,
	).Scan(&planHouseholdID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	var callerHouseholdID uuid.UUID
	if err := q.QueryRow(ctx, `SELECT household_id FROM household_members WHERE user_id = $1`, userID).Scan(&callerHouseholdID); err != nil {
		return err
	}
	if planHouseholdID != callerHouseholdID {
		return ErrForbidden
	}
	return nil
}

// detectAmbiguities scans a list's distinct plan-derived ingredients for
// name-similar pairs with no stored merge decision yet for this user. Run
// fresh on every call (at generate time, and whenever the ambiguities
// endpoint is hit) rather than cached, since there's no table to cache it in.
func detectAmbiguities(ctx context.Context, q queryer, userID, listID uuid.UUID) ([]AmbiguousPair, error) {
	rows, err := q.Query(ctx,
		`SELECT a.ingredient_id, ai.name, b.ingredient_id, bi.name, v.reason
		 FROM (SELECT DISTINCT ingredient_id FROM grocery_list_items
		       WHERE grocery_list_id = $1 AND ingredient_id IS NOT NULL) a
		 JOIN ingredients ai ON ai.id = a.ingredient_id
		 JOIN (SELECT DISTINCT ingredient_id FROM grocery_list_items
		       WHERE grocery_list_id = $1 AND ingredient_id IS NOT NULL) b ON b.ingredient_id > a.ingredient_id
		 JOIN ingredients bi ON bi.id = b.ingredient_id
		 LEFT JOIN ingredient_merge_decisions d
		   ON d.user_id = $2 AND d.ingredient_a_id = a.ingredient_id AND d.ingredient_b_id = b.ingredient_id
		 LEFT JOIN ingredient_pair_verdicts v
		   ON v.ingredient_a_id = a.ingredient_id AND v.ingredient_b_id = b.ingredient_id
		 WHERE similarity(ai.name, bi.name) > $3 AND d.id IS NULL
		   AND (v.verdict IS NULL OR v.verdict = 'unsure')`,
		listID, userID, similarityThreshold,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var pairs []AmbiguousPair
	for rows.Next() {
		var a, b IngredientRef
		var reason *string
		if err := rows.Scan(&a.ID, &a.Name, &b.ID, &b.Name, &reason); err != nil {
			return nil, err
		}
		var hint *string
		if reason != nil && *reason != "" {
			hint = reason
		}
		pairs = append(pairs, AmbiguousPair{ID: pairID(a.ID, b.ID), IngredientA: a, IngredientB: b, Hint: hint})
	}
	return pairs, rows.Err()
}

// applyExistingMergeDecisions implements the "runs on every generate, not
// just the first" half of FR20c: any pair the user has already decided to
// merge gets recombined automatically whenever both ingredients land on a
// list, without re-checking the similarity threshold -- the stored decision
// is the authority once it exists, not the discovery heuristic that found
// the pair in the first place.
func applyExistingMergeDecisions(ctx context.Context, tx queryer, userID, listID uuid.UUID) error {
	rows, err := tx.Query(ctx,
		`SELECT d.ingredient_a_id, d.ingredient_b_id, d.keep_ingredient_id
		 FROM ingredient_merge_decisions d
		 WHERE d.user_id = $2 AND d.decision = 'merge'
		   AND EXISTS (SELECT 1 FROM grocery_list_items
		               WHERE grocery_list_id = $1 AND ingredient_id = d.ingredient_a_id AND is_manual = false)
		   AND EXISTS (SELECT 1 FROM grocery_list_items
		               WHERE grocery_list_id = $1 AND ingredient_id = d.ingredient_b_id AND is_manual = false)`,
		listID, userID,
	)
	if err != nil {
		return err
	}
	type decidedPair struct {
		a, b, keep uuid.UUID
	}
	var pairs []decidedPair
	for rows.Next() {
		var a, b uuid.UUID
		var keep *uuid.UUID
		if err := rows.Scan(&a, &b, &keep); err != nil {
			rows.Close()
			return err
		}
		// Decisions saved before keep_ingredient_id existed have no stored
		// choice -- fall back to the lower id, matching the old behavior.
		if keep == nil {
			keep = &a
		}
		pairs = append(pairs, decidedPair{a: a, b: b, keep: *keep})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()

	for _, p := range pairs {
		if err := mergeItemsForIngredients(ctx, tx, listID, []uuid.UUID{p.a, p.b}, p.keep); err != nil {
			return err
		}
	}
	return nil
}

// revertApprovalIfNewAmbiguity reverts an already-approved list back to
// unresolved if a regenerate introduces either kind of fresh, unresolved
// conflict -- a name-ambiguous pair (FR20a) or a unit conflict (FR20's
// other gap) -- keeping this in sync with what Approve itself requires be
// clear before a list can move to 'approved' in the first place.
func revertApprovalIfNewAmbiguity(ctx context.Context, tx queryer, userID, listID uuid.UUID) error {
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM grocery_lists WHERE id = $1`, listID).Scan(&status); err != nil {
		return err
	}
	if status != "approved" {
		return nil
	}

	pairs, err := detectAmbiguities(ctx, tx, userID, listID)
	if err != nil {
		return err
	}
	conflicts, err := detectUnitConflicts(ctx, tx, listID)
	if err != nil {
		return err
	}
	if len(pairs) == 0 && len(conflicts) == 0 {
		return nil
	}

	_, err = tx.Exec(ctx, `UPDATE grocery_lists SET status = 'unresolved', approved_at = NULL WHERE id = $1`, listID)
	return err
}

// ListAmbiguities returns the list's currently-unresolved ambiguous pairs.
func (s *Service) ListAmbiguities(ctx context.Context, userID, listID uuid.UUID) ([]AmbiguousPair, error) {
	if err := checkListOwnership(ctx, s.pool, userID, listID); err != nil {
		return nil, err
	}
	pairs, err := detectAmbiguities(ctx, s.pool, userID, listID)
	if err != nil {
		return nil, err
	}
	if pairs == nil {
		pairs = []AmbiguousPair{}
	}
	return pairs, nil
}

// ResolveAmbiguity implements FR20b/FR20c: records the user's merge/separate
// decision for an ingredient pair (remembered for all future lists), and if
// "merge", immediately recombines the two ingredients' current line items
// under the user-chosen keepIngredientID (which must be one of the pair).
func (s *Service) ResolveAmbiguity(ctx context.Context, userID, listID uuid.UUID, pairIDStr, decision string, keepIngredientID *uuid.UUID) error {
	if err := checkListOwnership(ctx, s.pool, userID, listID); err != nil {
		return err
	}
	if decision != "merge" && decision != "separate" {
		return fmt.Errorf("%w: decision must be \"merge\" or \"separate\"", ErrValidation)
	}

	rawA, rawB, err := parsePairID(pairIDStr)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	lo, hi := sortIDs(rawA, rawB)

	if decision == "merge" {
		if keepIngredientID == nil || (*keepIngredientID != lo && *keepIngredientID != hi) {
			return fmt.Errorf("%w: keepIngredientId must be one of the pair's ingredients", ErrValidation)
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx,
		`INSERT INTO ingredient_merge_decisions (user_id, ingredient_a_id, ingredient_b_id, decision, keep_ingredient_id)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (user_id, ingredient_a_id, ingredient_b_id)
		 DO UPDATE SET decision = EXCLUDED.decision, keep_ingredient_id = EXCLUDED.keep_ingredient_id`,
		userID, lo, hi, decision, keepIngredientID,
	)
	if err != nil {
		return err
	}

	if decision == "merge" {
		if err := mergeItemsForIngredients(ctx, tx, listID, []uuid.UUID{lo, hi}, *keepIngredientID); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.notifyListChanged(ctx, listID)
	return nil
}

// mergeItemsForIngredients recombines the current line items of one or more
// ingredient identities (an ambiguous pair, or a single ingredient split by
// an FR20 unit conflict) under a single, user-chosen identity
// (keepIngredientID, which must be one of ingredientIDs), reusing
// aggregateLines' unit-merge logic so the result respects the same
// density/unit-compatibility rules as a fresh generate.
func mergeItemsForIngredients(ctx context.Context, tx queryer, listID uuid.UUID, ingredientIDs []uuid.UUID, keepIngredientID uuid.UUID) error {
	rows, err := tx.Query(ctx,
		`SELECT gli.id, gli.quantity, gli.unit_id, u.name, u.unit_type, u.conversion_to_base, gli.is_checked
		 FROM grocery_list_items gli
		 JOIN units u ON u.id = gli.unit_id
		 WHERE gli.grocery_list_id = $1 AND gli.is_manual = false
		   AND gli.ingredient_id = ANY($2)`,
		listID, ingredientIDs,
	)
	if err != nil {
		return err
	}

	var toDelete []uuid.UUID
	var synthetic []rawLine
	anyChecked := false
	for rows.Next() {
		var id, unitID uuid.UUID
		var quantity, conversionToBase float64
		var unitName, unitType string
		var isChecked bool
		if err := rows.Scan(&id, &quantity, &unitID, &unitName, &unitType, &conversionToBase, &isChecked); err != nil {
			rows.Close()
			return err
		}
		toDelete = append(toDelete, id)
		anyChecked = anyChecked || isChecked
		synthetic = append(synthetic, rawLine{
			IngredientID: keepIngredientID, Quantity: quantity, ServingsMultiplier: 1,
			UnitID: unitID, UnitName: unitName, UnitType: unitType, ConversionToBase: conversionToBase,
		})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	if len(toDelete) < 2 {
		// Not all of the ingredients are actually on this list (e.g. only
		// one appears in the current plan) -- nothing to combine.
		return nil
	}

	var keepName string
	if err := tx.QueryRow(ctx, `SELECT name FROM ingredients WHERE id = $1`, keepIngredientID).Scan(&keepName); err != nil {
		return err
	}

	var density *float64
	var pu *preferredUnit
	var puID *uuid.UUID
	var puName, puUnitType *string
	var puConversionToBase *float64
	err = tx.QueryRow(ctx,
		`SELECT d.grams_per_milliliter, u.id, u.name, u.unit_type, u.conversion_to_base
		 FROM ingredient_densities d
		 LEFT JOIN units u ON u.id = d.preferred_unit_id
		 WHERE d.ingredient_id = ANY($1) LIMIT 1`,
		ingredientIDs,
	).Scan(&density, &puID, &puName, &puUnitType, &puConversionToBase)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if puID != nil {
		pu = &preferredUnit{ID: *puID, Name: *puName, UnitType: *puUnitType, ConversionToBase: *puConversionToBase}
	}
	for i := range synthetic {
		synthetic[i].IngredientName = keepName
		synthetic[i].DensityGramsPerML = density
		synthetic[i].PreferredUnit = pu
	}

	baseUnits, err := getBaseUnits(ctx, tx)
	if err != nil {
		return err
	}
	merged := aggregateLines(synthetic, baseUnits)

	for _, id := range toDelete {
		if _, err := tx.Exec(ctx, `DELETE FROM grocery_list_items WHERE id = $1`, id); err != nil {
			return err
		}
	}
	for _, line := range merged {
		if _, err := tx.Exec(ctx,
			`INSERT INTO grocery_list_items (grocery_list_id, ingredient_id, quantity, unit_id, is_checked, is_manual)
			 VALUES ($1, $2, $3, $4, $5, false)`,
			listID, keepIngredientID, line.Quantity, line.UnitID, anyChecked,
		); err != nil {
			return err
		}
	}
	return nil
}

// Approve implements FR20d: a list can only move to 'approved' once every
// flagged ambiguous pair has been explicitly resolved.
func (s *Service) Approve(ctx context.Context, userID, listID uuid.UUID) (List, error) {
	if err := checkListOwnership(ctx, s.pool, userID, listID); err != nil {
		return List{}, err
	}

	pairs, err := detectAmbiguities(ctx, s.pool, userID, listID)
	if err != nil {
		return List{}, err
	}
	if len(pairs) > 0 {
		return List{}, ErrConflict
	}

	conflicts, err := detectUnitConflicts(ctx, s.pool, listID)
	if err != nil {
		return List{}, err
	}
	if len(conflicts) > 0 {
		return List{}, ErrConflict
	}

	if _, err := s.pool.Exec(ctx,
		`UPDATE grocery_lists SET status = 'approved', approved_at = now() WHERE id = $1`,
		listID,
	); err != nil {
		return List{}, err
	}

	s.notifyListChanged(ctx, listID)
	return s.loadList(ctx, listID)
}
