package grocery

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tablewise/backend/internal/events"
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

// AutoMerge records that two ingredients on a list were combined because a stored verdict says
// they are one purchase, so the page can say so after the merged line is gone.
type AutoMerge struct {
	FoldedIngredientID uuid.UUID
	FoldedName         string
	KeptName           string
	Source             string // "rules" or "llm"
}

type List struct {
	ID          uuid.UUID
	GeneratedAt time.Time
	Status      string
	ApprovedAt  *time.Time
	Items       []Item
	// Stale reports that the plan needs something different from what the list
	// was last generated for. AutoRegenerate additionally says regenerating
	// cannot undo anything the user did (see applyStaleness). Both are only
	// filled in by GetForPlan; a list just returned by Generate is fresh.
	Stale          bool
	AutoRegenerate bool
	// AutoMerges lists what the last generation combined automatically (see verdicts.go).
	AutoMerges []AutoMerge
}

type Service struct {
	pool     *pgxpool.Pool
	notifier Notifier
}

// Notifier receives a household-scoped event after a grocery mutation has
// committed. It is optional: a nil notifier makes every publish a no-op.
type Notifier interface {
	Publish(householdID uuid.UUID, ev events.Event)
}

// WithNotifier attaches a Notifier and returns the service for chaining.
func (s *Service) WithNotifier(n Notifier) *Service {
	s.notifier = n
	return s
}

// listTarget resolves a list to the plan and household an event about it
// should be addressed to.
func listTarget(ctx context.Context, q queryer, listID uuid.UUID) (planID, householdID uuid.UUID, err error) {
	err = q.QueryRow(ctx,
		`SELECT wp.id, wp.household_id FROM grocery_lists gl
		 JOIN weekly_plans wp ON wp.id = gl.weekly_plan_id
		 WHERE gl.id = $1`,
		listID,
	).Scan(&planID, &householdID)
	return planID, householdID, err
}

// notify publishes best-effort: the mutation has already committed, so a
// failure here (or a caller that already gave up) must never fail the request.
// The context is detached from cancellation but keeps its values, so the
// origin tag survives.
func (s *Service) notify(ctx context.Context, eventType string, planID, householdID uuid.UUID) {
	if s.notifier == nil {
		return
	}
	s.notifier.Publish(householdID, events.Event{
		Type:   eventType,
		PlanID: planID,
		Origin: events.OriginFromContext(ctx),
	})
}

func (s *Service) notifyListChanged(ctx context.Context, listID uuid.UUID) {
	if s.notifier == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	planID, householdID, err := listTarget(ctx, s.pool, listID)
	if err != nil {
		log.Printf("grocery: resolving list %v for a live-sync event: %v", listID, err)
		return
	}
	s.notify(ctx, events.TypeGroceryListChanged, planID, householdID)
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

	list, err := s.loadList(ctx, listID)
	if err != nil {
		return List{}, err
	}
	if err := s.applyStaleness(ctx, planID, &list); err != nil {
		return List{}, err
	}
	return list, nil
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
	// Resolve where the event goes before the row it is resolved from is gone.
	var planID, householdID uuid.UUID
	var targetErr error
	if s.notifier != nil {
		planID, householdID, targetErr = listTarget(ctx, s.pool, listID)
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM grocery_lists WHERE id = $1`, listID); err != nil {
		return err
	}
	if s.notifier != nil {
		if targetErr != nil {
			log.Printf("grocery: resolving list %v for a live-sync event: %v", listID, targetErr)
		} else {
			s.notify(context.WithoutCancel(ctx), events.TypeGroceryListDeleted, planID, householdID)
		}
	}
	return nil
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

	merges, err := s.pool.Query(ctx,
		`SELECT m.folded_ingredient_id, fi.name, ki.name, m.source
		 FROM grocery_list_auto_merges m
		 JOIN ingredients fi ON fi.id = m.folded_ingredient_id
		 JOIN ingredients ki ON ki.id = m.kept_ingredient_id
		 WHERE m.grocery_list_id = $1
		 ORDER BY ki.name, fi.name`,
		listID,
	)
	if err != nil {
		return List{}, err
	}
	defer merges.Close()
	list.AutoMerges = []AutoMerge{}
	for merges.Next() {
		var m AutoMerge
		if err := merges.Scan(&m.FoldedIngredientID, &m.FoldedName, &m.KeptName, &m.Source); err != nil {
			return List{}, err
		}
		list.AutoMerges = append(list.AutoMerges, m)
	}
	if err := merges.Err(); err != nil {
		return List{}, err
	}

	return list, nil
}
