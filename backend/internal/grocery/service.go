package grocery

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrForbidden  = errors.New("not permitted to access this plan's grocery list")
	ErrConflict   = errors.New("conflict")
	ErrValidation = errors.New("validation failed")
)

type Item struct {
	ID                          uuid.UUID
	IngredientName              string
	Quantity                    float64
	Unit                        string
	IsChecked                   bool
	IsManual                    bool
	QuantityUpdatedSinceChecked bool
}

type List struct {
	ID          uuid.UUID
	GeneratedAt time.Time
	Status      string
	ApprovedAt  *time.Time
	Items       []Item
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func checkPlanOwnership(ctx context.Context, q queryer, userID, planID uuid.UUID) error {
	var planHouseholdID uuid.UUID
	err := q.QueryRow(ctx, `SELECT household_id FROM weekly_plans WHERE id = $1`, planID).Scan(&planHouseholdID)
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

// queryer is the subset of pgxpool.Pool / pgx.Tx used by helpers shared
// between top-level Service methods and code running inside a transaction.
type queryer interface {
	QueryRow(ctx context.Context, sql string, args ...interface{}) pgx.Row
	Query(ctx context.Context, sql string, args ...interface{}) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...interface{}) (pgconn.CommandTag, error)
}

func getBaseUnits(ctx context.Context, q queryer) (map[string]unitRef, error) {
	rows, err := q.Query(ctx, `SELECT unit_type, id, name FROM units WHERE conversion_to_base = 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := map[string]unitRef{}
	for rows.Next() {
		var unitType string
		var ref unitRef
		if err := rows.Scan(&unitType, &ref.ID, &ref.Name); err != nil {
			return nil, err
		}
		result[unitType] = ref
	}
	return result, rows.Err()
}

// GetForPlan returns the already-generated grocery list for a plan, or
// ErrNotFound if POST .../grocery-list hasn't been called yet.
func (s *Service) GetForPlan(ctx context.Context, userID, planID uuid.UUID) (List, error) {
	if err := checkPlanOwnership(ctx, s.pool, userID, planID); err != nil {
		return List{}, err
	}

	var listID uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT id FROM grocery_lists WHERE weekly_plan_id = $1`, planID).Scan(&listID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return List{}, ErrNotFound
		}
		return List{}, err
	}

	return s.loadList(ctx, listID)
}

// DeleteList removes a plan's grocery list entirely (grocery_list_items
// cascades via its FK). weekly_plan_id is UNIQUE on grocery_lists, so a
// later Generate for the same plan starts fresh rather than colliding with
// a leftover row -- this is the "start over" escape hatch when a list has
// drifted too far from what the user actually wants (wrong items checked,
// stale manual additions, etc.) to fix by editing it in place.
func (s *Service) DeleteList(ctx context.Context, userID, listID uuid.UUID) error {
	if err := checkListOwnership(ctx, s.pool, userID, listID); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM grocery_lists WHERE id = $1`, listID)
	return err
}

func (s *Service) loadList(ctx context.Context, listID uuid.UUID) (List, error) {
	var list List
	list.ID = listID
	err := s.pool.QueryRow(ctx,
		`SELECT generated_at, status, approved_at FROM grocery_lists WHERE id = $1`,
		listID,
	).Scan(&list.GeneratedAt, &list.Status, &list.ApprovedAt)
	if err != nil {
		return List{}, err
	}

	rows, err := s.pool.Query(ctx,
		`SELECT gli.id, COALESCE(i.name, gli.custom_name), gli.quantity, COALESCE(u.name, ''), gli.is_checked, gli.is_manual, gli.quantity_updated_since_checked
		 FROM grocery_list_items gli
		 LEFT JOIN ingredients i ON i.id = gli.ingredient_id
		 LEFT JOIN units u ON u.id = gli.unit_id
		 WHERE gli.grocery_list_id = $1
		 ORDER BY COALESCE(i.name, gli.custom_name)`,
		listID,
	)
	if err != nil {
		return List{}, err
	}
	defer rows.Close()

	items := []Item{}
	for rows.Next() {
		var item Item
		if err := rows.Scan(&item.ID, &item.IngredientName, &item.Quantity, &item.Unit, &item.IsChecked, &item.IsManual, &item.QuantityUpdatedSinceChecked); err != nil {
			return List{}, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return List{}, err
	}
	list.Items = items

	return list, nil
}
