package grocery

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func checkItemOwnership(ctx context.Context, q queryer, userID, itemID uuid.UUID) (listID uuid.UUID, err error) {
	var planHouseholdID uuid.UUID
	err = q.QueryRow(ctx,
		`SELECT gl.id, wp.household_id
		 FROM grocery_list_items gli
		 JOIN grocery_lists gl ON gl.id = gli.grocery_list_id
		 JOIN weekly_plans wp ON wp.id = gl.weekly_plan_id
		 WHERE gli.id = $1`,
		itemID,
	).Scan(&listID, &planHouseholdID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.UUID{}, ErrNotFound
		}
		return uuid.UUID{}, err
	}
	var callerHouseholdID uuid.UUID
	if err := q.QueryRow(ctx, `SELECT household_id FROM household_members WHERE user_id = $1`, userID).Scan(&callerHouseholdID); err != nil {
		return uuid.UUID{}, err
	}
	if planHouseholdID != callerHouseholdID {
		return uuid.UUID{}, ErrForbidden
	}
	return listID, nil
}

func scanItem(row pgx.Row) (Item, error) {
	var item Item
	err := row.Scan(&item.ID, &item.IngredientName, &item.Quantity, &item.Unit, &item.IsChecked, &item.IsManual, &item.QuantityUpdatedSinceChecked)
	return item, err
}

// SetItemChecked implements FR21 -- checked state is just a column, so
// "persists across page reloads" falls out of it being stored server-side.
// Toggling either direction also clears quantity_updated_since_checked: the
// user has now seen the item's current quantity, whether they're
// acknowledging a drift (checking again) or resetting it (unchecking).
func (s *Service) SetItemChecked(ctx context.Context, userID, itemID uuid.UUID, isChecked bool) (Item, error) {
	listID, err := checkItemOwnership(ctx, s.pool, userID, itemID)
	if err != nil {
		return Item{}, err
	}

	// UPDATE ... RETURNING can't reach the joined ingredients/units names
	// directly, so update first and re-fetch the fully-joined row.
	if _, err := s.pool.Exec(ctx,
		`UPDATE grocery_list_items SET is_checked = $1, quantity_updated_since_checked = false WHERE id = $2`,
		isChecked, itemID,
	); err != nil {
		return Item{}, err
	}
	s.notifyListChanged(ctx, listID)
	return s.getItem(ctx, itemID)
}

func (s *Service) getItem(ctx context.Context, itemID uuid.UUID) (Item, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT gli.id, COALESCE(i.name, gli.custom_name), gli.quantity, COALESCE(u.name, ''), gli.is_checked, gli.is_manual, gli.quantity_updated_since_checked
		 FROM grocery_list_items gli
		 LEFT JOIN ingredients i ON i.id = gli.ingredient_id
		 LEFT JOIN units u ON u.id = gli.unit_id
		 WHERE gli.id = $1`,
		itemID,
	)
	return scanItem(row)
}

// AddManualItem implements FR22: an item not derived from any recipe.
func (s *Service) AddManualItem(ctx context.Context, userID, listID uuid.UUID, customName string, quantity float64, unit string) (Item, error) {
	if err := checkListOwnership(ctx, s.pool, userID, listID); err != nil {
		return Item{}, err
	}
	if customName == "" {
		return Item{}, fmt.Errorf("%w: customName is required", ErrValidation)
	}
	if quantity <= 0 {
		return Item{}, fmt.Errorf("%w: quantity must be greater than zero", ErrValidation)
	}

	var unitID *uuid.UUID
	if unit != "" {
		var id uuid.UUID
		err := s.pool.QueryRow(ctx,
			`SELECT id FROM units WHERE lower(name) = lower($1) OR lower(abbreviation) = lower($1) LIMIT 1`,
			unit,
		).Scan(&id)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return Item{}, fmt.Errorf("%w: unknown unit %q", ErrValidation, unit)
			}
			return Item{}, err
		}
		unitID = &id
	}

	var itemID uuid.UUID
	err := s.pool.QueryRow(ctx,
		`INSERT INTO grocery_list_items (grocery_list_id, custom_name, quantity, unit_id, is_checked, is_manual)
		 VALUES ($1, $2, $3, $4, false, true)
		 RETURNING id`,
		listID, customName, quantity, unitID,
	).Scan(&itemID)
	if err != nil {
		return Item{}, err
	}

	s.notifyListChanged(ctx, listID)
	return s.getItem(ctx, itemID)
}

// RemoveItem deletes a grocery-list item -- used for both removing a
// manually-added item (FR22) and, generally, any item the user wants gone.
func (s *Service) RemoveItem(ctx context.Context, userID, itemID uuid.UUID) error {
	listID, err := checkItemOwnership(ctx, s.pool, userID, itemID)
	if err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM grocery_list_items WHERE id = $1`, itemID); err != nil {
		return err
	}
	s.notifyListChanged(ctx, listID)
	return nil
}
