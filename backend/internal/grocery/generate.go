package grocery

import (
	"context"

	"github.com/google/uuid"
)

func (s *Service) Generate(ctx context.Context, userID, planID uuid.UUID) (List, error) {
	if err := checkPlanOwnership(ctx, s.pool, userID, planID); err != nil {
		return List{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return List{}, err
	}
	defer tx.Rollback(ctx)

	var listID uuid.UUID
	err = tx.QueryRow(ctx,
		`INSERT INTO grocery_lists (weekly_plan_id) VALUES ($1)
		 ON CONFLICT (weekly_plan_id) DO UPDATE SET generated_at = now()
		 RETURNING id`,
		planID,
	).Scan(&listID)
	if err != nil {
		return List{}, err
	}

	rawLines, err := fetchRawLines(ctx, tx, planID)
	if err != nil {
		return List{}, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE grocery_lists SET plan_hash = $1 WHERE id = $2`,
		planFingerprint(rawLines), listID,
	); err != nil {
		return List{}, err
	}
	baseUnits, err := getBaseUnits(ctx, tx)
	if err != nil {
		return List{}, err
	}
	needed := aggregateLines(rawLines, baseUnits)

	if err := applyDiff(ctx, tx, listID, needed); err != nil {
		return List{}, err
	}

	if err := applyExistingMergeDecisions(ctx, tx, userID, listID); err != nil {
		return List{}, err
	}

	if err := applyVerdictMerges(ctx, tx, userID, listID); err != nil {
		return List{}, err
	}

	if err := revertApprovalIfNewAmbiguity(ctx, tx, userID, listID); err != nil {
		return List{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return List{}, err
	}

	s.notifyListChanged(ctx, listID)
	return s.loadList(ctx, listID)
}

func fetchRawLines(ctx context.Context, q queryer, planID uuid.UUID) ([]rawLine, error) {
	rows, err := q.Query(ctx,
		`SELECT ri.ingredient_id, i.name, ri.quantity, ps.servings_multiplier,
		        ri.unit_id, u.name, u.unit_type, u.conversion_to_base,
		        idens.grams_per_milliliter,
		        pu.id, pu.name, pu.unit_type, pu.conversion_to_base
		 FROM plan_slots ps
		 JOIN recipe_ingredients ri ON ri.recipe_id = ps.recipe_id
		 JOIN ingredients i ON i.id = ri.ingredient_id
		 JOIN units u ON u.id = ri.unit_id
		 LEFT JOIN ingredient_densities idens ON idens.ingredient_id = ri.ingredient_id
		 LEFT JOIN units pu ON pu.id = idens.preferred_unit_id
		 WHERE ps.weekly_plan_id = $1 AND ps.is_leftover = false`,
		planID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var lines []rawLine
	for rows.Next() {
		var l rawLine
		var puID *uuid.UUID
		var puName, puUnitType *string
		var puConversionToBase *float64
		if err := rows.Scan(
			&l.IngredientID, &l.IngredientName, &l.Quantity, &l.ServingsMultiplier,
			&l.UnitID, &l.UnitName, &l.UnitType, &l.ConversionToBase,
			&l.DensityGramsPerML,
			&puID, &puName, &puUnitType, &puConversionToBase,
		); err != nil {
			return nil, err
		}
		if puID != nil {
			l.PreferredUnit = &preferredUnit{
				ID: *puID, Name: *puName, UnitType: *puUnitType, ConversionToBase: *puConversionToBase,
			}
		}
		lines = append(lines, l)
	}
	return lines, rows.Err()
}

type existingRow struct {
	id        uuid.UUID
	quantity  float64
	unitID    uuid.UUID
	isChecked bool
}

func applyDiff(ctx context.Context, tx queryer, listID uuid.UUID, needed []mergedLine) error {
	rows, err := tx.Query(ctx,
		`SELECT gli.id, gli.ingredient_id, u.unit_type, gli.quantity, gli.unit_id, gli.is_checked
		 FROM grocery_list_items gli
		 JOIN units u ON u.id = gli.unit_id
		 WHERE gli.grocery_list_id = $1 AND gli.is_manual = false`,
		listID,
	)
	if err != nil {
		return err
	}
	existing := map[lineKey]existingRow{}
	for rows.Next() {
		var key lineKey
		var row existingRow
		if err := rows.Scan(&row.id, &key.IngredientID, &key.UnitType, &row.quantity, &row.unitID, &row.isChecked); err != nil {
			rows.Close()
			return err
		}
		if key.UnitType == "count" {
			key.UnitID = row.unitID
		}
		existing[key] = row
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()

	seen := map[lineKey]bool{}
	for _, line := range needed {
		seen[line.LineKey] = true
		if row, ok := existing[line.LineKey]; ok {
			if line.Quantity == row.quantity && line.UnitID == row.unitID {
				continue
			}
			changed := row.isChecked
			if _, err := tx.Exec(ctx,
				`UPDATE grocery_list_items
				 SET quantity = $1, unit_id = $2, quantity_updated_since_checked = quantity_updated_since_checked OR $3
				 WHERE id = $4`,
				line.Quantity, line.UnitID, changed, row.id,
			); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO grocery_list_items (grocery_list_id, ingredient_id, quantity, unit_id, is_checked, is_manual)
			 VALUES ($1, $2, $3, $4, false, false)`,
			listID, line.IngredientID, line.Quantity, line.UnitID,
		); err != nil {
			return err
		}
	}

	for key, row := range existing {
		if seen[key] {
			continue
		}
		if row.isChecked {
			if _, err := tx.Exec(ctx, `UPDATE grocery_list_items SET is_manual = true WHERE id = $1`, row.id); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(ctx, `DELETE FROM grocery_list_items WHERE id = $1`, row.id); err != nil {
				return err
			}
		}
	}

	return nil
}
