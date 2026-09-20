package grocery

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

// UnitConflict is the FR20 case detectAmbiguities doesn't cover: a single
// ingredient whose plan-derived lines split across volume and weight units
// with no density on file to merge them, so they sit on the list as two
// separate lines with no way for the user to combine them until now. Like
// AmbiguousPair, it's never persisted -- recomputed fresh from the list's
// current items every time it's needed.
type UnitConflict struct {
	IngredientID   uuid.UUID
	IngredientName string
}

// detectUnitConflicts finds ingredients on a list currently split across a
// volume line and a weight line (aggregateLines' FR20 fallback), which only
// happens when the ingredient has no row in ingredient_densities yet.
func detectUnitConflicts(ctx context.Context, q queryer, listID uuid.UUID) ([]UnitConflict, error) {
	rows, err := q.Query(ctx,
		`SELECT gli.ingredient_id, i.name
		 FROM grocery_list_items gli
		 JOIN ingredients i ON i.id = gli.ingredient_id
		 JOIN units u ON u.id = gli.unit_id
		 WHERE gli.grocery_list_id = $1 AND gli.is_manual = false
		   AND gli.ingredient_id IS NOT NULL AND u.unit_type IN ('volume', 'weight')
		 GROUP BY gli.ingredient_id, i.name
		 HAVING COUNT(DISTINCT u.unit_type) = 2
		 ORDER BY i.name`,
		listID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var conflicts []UnitConflict
	for rows.Next() {
		var c UnitConflict
		if err := rows.Scan(&c.IngredientID, &c.IngredientName); err != nil {
			return nil, err
		}
		conflicts = append(conflicts, c)
	}
	return conflicts, rows.Err()
}

// ListUnitConflicts returns the list's currently-unresolved unit conflicts.
func (s *Service) ListUnitConflicts(ctx context.Context, userID, listID uuid.UUID) ([]UnitConflict, error) {
	if err := checkListOwnership(ctx, s.pool, userID, listID); err != nil {
		return nil, err
	}
	conflicts, err := detectUnitConflicts(ctx, s.pool, listID)
	if err != nil {
		return nil, err
	}
	if conflicts == nil {
		conflicts = []UnitConflict{}
	}
	return conflicts, nil
}

// UnitOption is one row of the units table, exposed via ListUnits so
// frontend forms (density resolution, manual items) can offer a dropdown of
// what the backend actually accepts instead of free text -- resolveUnitByName
// below only matches an exact seeded name/abbreviation, so "cups" or "tbsp."
// 400s with no indication of the expected spelling.
type UnitOption struct {
	ID           uuid.UUID
	Name         string
	Abbreviation string
	UnitType     string // "volume" | "weight" | "count"
}

// ListUnits returns every unit the backend knows about, for populating a
// unit-picker dropdown. Not user-scoped -- units are shared seed data, same
// as ingredients.
func (s *Service) ListUnits(ctx context.Context) ([]UnitOption, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, abbreviation, unit_type FROM units ORDER BY unit_type, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	units := []UnitOption{}
	for rows.Next() {
		var u UnitOption
		if err := rows.Scan(&u.ID, &u.Name, &u.Abbreviation, &u.UnitType); err != nil {
			return nil, err
		}
		units = append(units, u)
	}
	return units, rows.Err()
}

// resolveUnitByName looks up a unit the same way AddManualItem does (FR22):
// by name or abbreviation, case-insensitive. Kept free-text (no GET /units
// listing endpoint exists) so the density-entry form matches the manual-
// item form's existing UX rather than requiring a new picker data source.
func resolveUnitByName(ctx context.Context, q queryer, name string) (id uuid.UUID, unitType string, conversionToBase float64, err error) {
	err = q.QueryRow(ctx,
		`SELECT id, unit_type, conversion_to_base FROM units WHERE lower(name) = lower($1) OR lower(abbreviation) = lower($1) LIMIT 1`,
		name,
	).Scan(&id, &unitType, &conversionToBase)
	return id, unitType, conversionToBase, err
}

// ResolveUnitConflict implements the density-entry half of the FR20 gap:
// the user supplies a friendly density reference ("1 [referenceUnit] weighs
// referenceGrams grams") and a unit to keep, which is stored globally in
// ingredient_densities (shared across users, same as seeded data) so it
// also applies automatically to future lists -- then the current list's
// split lines for that ingredient are immediately recombined.
func (s *Service) ResolveUnitConflict(ctx context.Context, userID, listID, ingredientID uuid.UUID, referenceUnitName string, referenceGrams float64, preferredUnitName string) error {
	if err := checkListOwnership(ctx, s.pool, userID, listID); err != nil {
		return err
	}
	if referenceGrams <= 0 {
		return fmt.Errorf("%w: referenceGrams must be greater than zero", ErrValidation)
	}

	_, refUnitType, refConversionToBase, err := resolveUnitByName(ctx, s.pool, referenceUnitName)
	if err != nil {
		return fmt.Errorf("%w: unknown reference unit %q", ErrValidation, referenceUnitName)
	}
	if refUnitType != "volume" {
		return fmt.Errorf("%w: reference unit must be a volume unit", ErrValidation)
	}

	preferredUnitID, preferredUnitType, _, err := resolveUnitByName(ctx, s.pool, preferredUnitName)
	if err != nil {
		return fmt.Errorf("%w: unknown preferred unit %q", ErrValidation, preferredUnitName)
	}
	if preferredUnitType != "volume" && preferredUnitType != "weight" {
		return fmt.Errorf("%w: preferred unit must be a volume or weight unit", ErrValidation)
	}

	densityGramsPerML := referenceGrams / refConversionToBase

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx,
		`INSERT INTO ingredient_densities (ingredient_id, grams_per_milliliter, preferred_unit_id)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (ingredient_id) DO UPDATE
		   SET grams_per_milliliter = EXCLUDED.grams_per_milliliter, preferred_unit_id = EXCLUDED.preferred_unit_id`,
		ingredientID, densityGramsPerML, preferredUnitID,
	); err != nil {
		return err
	}

	if err := mergeItemsForIngredients(ctx, tx, listID, []uuid.UUID{ingredientID}, ingredientID); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.notifyListChanged(ctx, listID)
	return nil
}
