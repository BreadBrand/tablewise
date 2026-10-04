package plans

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tablewise/backend/internal/events"
)

var (
	ErrValidation   = errors.New("validation failed")
	ErrNotFound     = errors.New("plan not found")
	ErrForbidden    = errors.New("not permitted to modify this plan")
	ErrPlanNotEmpty = errors.New("plan has recipes or a grocery list")
)

var validMealTypes = map[string]bool{
	"breakfast": true,
	"lunch":     true,
	"dinner":    true,
	"snack":     true,
}

const (
	ModeGrid = "grid"
	ModeList = "list"
)

const maxRecipesPerBatch = 50

const (
	lockShare  = "FOR SHARE"
	lockUpdate = "FOR UPDATE"
)

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...interface{}) pgx.Row
}

type SlotRecipe struct {
	ID    uuid.UUID
	Title string
}

type PlanSlot struct {
	ID                 uuid.UUID
	Scheduled          bool
	DayOfWeek          int
	MealType           string
	SlotOrder          int
	Recipe             SlotRecipe
	ServingsMultiplier float64
	IsLeftover         bool
}

func (p *PlanSlot) setPosition(day *int, meal *string) {
	if day == nil || meal == nil {
		p.Scheduled = false
		return
	}
	p.Scheduled = true
	p.DayOfWeek = *day
	p.MealType = *meal
}

type WeeklyPlan struct {
	ID             uuid.UUID
	WeekStartDate  time.Time
	Mode           string
	ModeLocked     bool
	HasGroceryList bool
	Slots          []PlanSlot
}

type AddSlotInput struct {
	Unscheduled        bool
	DayOfWeek          int
	MealType           string
	SlotOrder          int
	RecipeID           uuid.UUID
	ServingsMultiplier float64
	IsLeftover         bool
}

type AddRecipesInput struct {
	RecipeIDs          []uuid.UUID
	ServingsMultiplier float64
}

type WeeklyPlanSummary struct {
	ID            uuid.UUID
	WeekStartDate time.Time
}

type Service struct {
	pool     *pgxpool.Pool
	notifier Notifier
}

type Notifier interface {
	Publish(householdID uuid.UUID, ev events.Event)
}

func (s *Service) WithNotifier(n Notifier) *Service {
	s.notifier = n
	return s
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func validationErrorf(format string, args ...interface{}) error {
	return fmt.Errorf("%w: %s", ErrValidation, fmt.Sprintf(format, args...))
}

func householdIDForUser(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...interface{}) pgx.Row
}, userID uuid.UUID) (uuid.UUID, error) {
	var householdID uuid.UUID
	err := q.QueryRow(ctx, `SELECT household_id FROM household_members WHERE user_id = $1`, userID).Scan(&householdID)
	return householdID, err
}

func planIsLocked(ctx context.Context, q rowQuerier, planID uuid.UUID) (bool, error) {
	var locked bool
	err := q.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM plan_slots WHERE weekly_plan_id = $1)
		     OR EXISTS (SELECT 1 FROM grocery_list_items gli
		                JOIN grocery_lists gl ON gl.id = gli.grocery_list_id
		                WHERE gl.weekly_plan_id = $1 AND gli.is_manual = false)`,
		planID,
	).Scan(&locked)
	return locked, err
}

func groceryListExists(ctx context.Context, q rowQuerier, planID uuid.UUID) (bool, error) {
	var exists bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM grocery_lists WHERE weekly_plan_id = $1)`, planID).Scan(&exists)
	return exists, err
}

func lockPlanMode(ctx context.Context, tx pgx.Tx, planID uuid.UUID, lock string) (string, error) {
	var mode string
	err := tx.QueryRow(ctx, `SELECT mode FROM weekly_plans WHERE id = $1 `+lock, planID).Scan(&mode)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	return mode, nil
}

func (s *Service) GetOrCreateWeek(ctx context.Context, userID uuid.UUID, weekStart time.Time) (WeeklyPlan, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return WeeklyPlan{}, err
	}
	defer tx.Rollback(ctx)

	householdID, err := householdIDForUser(ctx, tx, userID)
	if err != nil {
		return WeeklyPlan{}, err
	}

	var plan WeeklyPlan
	err = tx.QueryRow(ctx,
		`INSERT INTO weekly_plans (user_id, household_id, week_start_date, mode)
		 VALUES ($1, $2, $3, (SELECT preferred_plan_mode FROM users WHERE id = $1))
		 ON CONFLICT (household_id, week_start_date) DO UPDATE SET household_id = EXCLUDED.household_id
		 RETURNING id, week_start_date, mode`,
		userID, householdID, weekStart,
	).Scan(&plan.ID, &plan.WeekStartDate, &plan.Mode)
	if err != nil {
		return WeeklyPlan{}, err
	}

	plan.ModeLocked, err = planIsLocked(ctx, tx, plan.ID)
	if err != nil {
		return WeeklyPlan{}, err
	}
	plan.HasGroceryList, err = groceryListExists(ctx, tx, plan.ID)
	if err != nil {
		return WeeklyPlan{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return WeeklyPlan{}, err
	}

	slots, err := s.loadSlots(ctx, plan.ID)
	if err != nil {
		return WeeklyPlan{}, err
	}
	plan.Slots = slots

	return plan, nil
}

func (s *Service) ListWeeks(ctx context.Context, userID uuid.UUID) ([]WeeklyPlanSummary, error) {
	householdID, err := householdIDForUser(ctx, s.pool, userID)
	if err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx,
		`SELECT id, week_start_date FROM weekly_plans WHERE household_id = $1 ORDER BY week_start_date DESC`,
		householdID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	weeks := []WeeklyPlanSummary{}
	for rows.Next() {
		var w WeeklyPlanSummary
		if err := rows.Scan(&w.ID, &w.WeekStartDate); err != nil {
			return nil, err
		}
		weeks = append(weeks, w)
	}
	return weeks, rows.Err()
}

func (s *Service) AddRecipes(ctx context.Context, userID, planID uuid.UUID, input AddRecipesInput) ([]PlanSlot, error) {
	if input.ServingsMultiplier <= 0 {
		return nil, validationErrorf("servingsMultiplier must be greater than zero")
	}
	if len(input.RecipeIDs) == 0 {
		return nil, validationErrorf("a recipe must be selected")
	}
	if len(input.RecipeIDs) > maxRecipesPerBatch {
		return nil, validationErrorf("at most %d recipes can be added at once", maxRecipesPerBatch)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if err := checkPlanOwnership(ctx, tx, userID, planID); err != nil {
		return nil, err
	}

	mode, err := lockPlanMode(ctx, tx, planID, lockUpdate)
	if err != nil {
		return nil, err
	}
	if mode != ModeList {
		return nil, validationErrorf("this week is planned by day, so a recipe needs a day and a meal")
	}

	titles, err := visibleRecipeTitles(ctx, tx, userID, input.RecipeIDs)
	if err != nil {
		return nil, err
	}
	if len(titles) != len(distinctIDs(input.RecipeIDs)) {
		return nil, validationErrorf("recipe not found")
	}

	var firstOrder int
	err = tx.QueryRow(ctx,
		`SELECT COALESCE(MAX(slot_order) + 1, 0) FROM plan_slots WHERE weekly_plan_id = $1`,
		planID,
	).Scan(&firstOrder)
	if err != nil {
		return nil, err
	}

	rows, err := tx.Query(ctx,
		`INSERT INTO plan_slots (weekly_plan_id, day_of_week, meal_type, slot_order, recipe_id, servings_multiplier, is_leftover)
		 SELECT $1, NULL::integer, NULL::text, $2::integer + (t.position - 1)::integer, t.recipe_id, $4, false
		 FROM unnest($3::uuid[]) WITH ORDINALITY AS t(recipe_id, position)
		 RETURNING id, recipe_id, slot_order`,
		planID, firstOrder, input.RecipeIDs, input.ServingsMultiplier,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	slots := make([]PlanSlot, 0, len(input.RecipeIDs))
	for rows.Next() {
		slot := PlanSlot{ServingsMultiplier: input.ServingsMultiplier}
		if err := rows.Scan(&slot.ID, &slot.Recipe.ID, &slot.SlotOrder); err != nil {
			return nil, err
		}
		slot.Recipe.Title = titles[slot.Recipe.ID]
		slots = append(slots, slot)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	sort.Slice(slots, func(i, j int) bool { return slots[i].SlotOrder < slots[j].SlotOrder })
	return slots, nil
}

func visibleRecipeTitles(ctx context.Context, tx pgx.Tx, userID uuid.UUID, recipeIDs []uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := tx.Query(ctx,
		`SELECT id, title FROM recipes WHERE id = ANY($1::uuid[]) AND (
		   owner_user_id IN (SELECT user_id FROM household_members WHERE household_id = (SELECT household_id FROM household_members WHERE user_id = $2))
		   OR source_type = 'starter'
		 )`,
		recipeIDs, userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	titles := make(map[uuid.UUID]string, len(recipeIDs))
	for rows.Next() {
		var id uuid.UUID
		var title string
		if err := rows.Scan(&id, &title); err != nil {
			return nil, err
		}
		titles[id] = title
	}
	return titles, rows.Err()
}

func distinctIDs(ids []uuid.UUID) map[uuid.UUID]struct{} {
	set := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		set[id] = struct{}{}
	}
	return set
}

func (s *Service) AddSlot(ctx context.Context, userID, planID uuid.UUID, input AddSlotInput) (PlanSlot, error) {
	if input.Unscheduled {
		if input.IsLeftover {
			return PlanSlot{}, validationErrorf("a list week has no leftover slots")
		}
	} else {
		if input.DayOfWeek < 0 || input.DayOfWeek > 6 {
			return PlanSlot{}, validationErrorf("dayOfWeek must be between 0 and 6")
		}
		if !validMealTypes[input.MealType] {
			return PlanSlot{}, validationErrorf("invalid meal type %q", input.MealType)
		}
	}
	if input.ServingsMultiplier <= 0 {
		return PlanSlot{}, validationErrorf("servingsMultiplier must be greater than zero")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return PlanSlot{}, err
	}
	defer tx.Rollback(ctx)

	if err := checkPlanOwnership(ctx, tx, userID, planID); err != nil {
		return PlanSlot{}, err
	}

	mode, err := lockPlanMode(ctx, tx, planID, lockShare)
	if err != nil {
		return PlanSlot{}, err
	}
	if input.Unscheduled && mode != ModeList {
		return PlanSlot{}, validationErrorf("this week is planned by day, so a recipe needs a day and a meal")
	}
	if !input.Unscheduled && mode != ModeGrid {
		return PlanSlot{}, validationErrorf("this week is planned as a list, so a recipe has no day or meal")
	}

	var recipeTitle string
	err = tx.QueryRow(ctx,
		`SELECT title FROM recipes WHERE id = $1 AND (
		   owner_user_id IN (SELECT user_id FROM household_members WHERE household_id = (SELECT household_id FROM household_members WHERE user_id = $2))
		   OR source_type = 'starter'
		 )`,
		input.RecipeID, userID,
	).Scan(&recipeTitle)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PlanSlot{}, validationErrorf("recipe not found")
		}
		return PlanSlot{}, err
	}

	slot := PlanSlot{
		Scheduled:          !input.Unscheduled,
		SlotOrder:          input.SlotOrder,
		ServingsMultiplier: input.ServingsMultiplier,
		Recipe:             SlotRecipe{ID: input.RecipeID, Title: recipeTitle},
		IsLeftover:         input.IsLeftover,
	}
	var day, meal interface{}
	if !input.Unscheduled {
		slot.DayOfWeek = input.DayOfWeek
		slot.MealType = input.MealType
		day = input.DayOfWeek
		meal = input.MealType
	}
	err = tx.QueryRow(ctx,
		`INSERT INTO plan_slots (weekly_plan_id, day_of_week, meal_type, slot_order, recipe_id, servings_multiplier, is_leftover)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING id`,
		planID, day, meal, input.SlotOrder, input.RecipeID, input.ServingsMultiplier, input.IsLeftover,
	).Scan(&slot.ID)
	if err != nil {
		return PlanSlot{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return PlanSlot{}, err
	}
	return slot, nil
}

func (s *Service) UpdateSlotServings(ctx context.Context, userID, planID, slotID uuid.UUID, multiplier float64) (PlanSlot, error) {
	if multiplier <= 0 {
		return PlanSlot{}, validationErrorf("servingsMultiplier must be greater than zero")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return PlanSlot{}, err
	}
	defer tx.Rollback(ctx)

	if err := checkPlanOwnership(ctx, tx, userID, planID); err != nil {
		return PlanSlot{}, err
	}

	var slot PlanSlot
	var recipeID uuid.UUID
	var day *int
	var meal *string
	err = tx.QueryRow(ctx,
		`UPDATE plan_slots SET servings_multiplier = $1
		 WHERE id = $2 AND weekly_plan_id = $3
		 RETURNING id, day_of_week, meal_type, slot_order, recipe_id, servings_multiplier, is_leftover`,
		multiplier, slotID, planID,
	).Scan(&slot.ID, &day, &meal, &slot.SlotOrder, &recipeID, &slot.ServingsMultiplier, &slot.IsLeftover)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PlanSlot{}, ErrNotFound
		}
		return PlanSlot{}, err
	}
	slot.setPosition(day, meal)
	var title string
	if err := tx.QueryRow(ctx, `SELECT title FROM recipes WHERE id = $1`, recipeID).Scan(&title); err != nil {
		return PlanSlot{}, err
	}
	slot.Recipe = SlotRecipe{ID: recipeID, Title: title}

	if err := tx.Commit(ctx); err != nil {
		return PlanSlot{}, err
	}
	return slot, nil
}

func (s *Service) MoveSlot(ctx context.Context, userID, planID, slotID uuid.UUID, dayOfWeek int, mealType string, slotOrder int) (PlanSlot, error) {
	if dayOfWeek < 0 || dayOfWeek > 6 {
		return PlanSlot{}, validationErrorf("dayOfWeek must be between 0 and 6")
	}
	if !validMealTypes[mealType] {
		return PlanSlot{}, validationErrorf("invalid meal type %q", mealType)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return PlanSlot{}, err
	}
	defer tx.Rollback(ctx)

	if err := checkPlanOwnership(ctx, tx, userID, planID); err != nil {
		return PlanSlot{}, err
	}

	mode, err := lockPlanMode(ctx, tx, planID, lockShare)
	if err != nil {
		return PlanSlot{}, err
	}
	if mode != ModeGrid {
		return PlanSlot{}, validationErrorf("a list week has no days or meals to move a recipe between")
	}

	var slot PlanSlot
	var recipeID uuid.UUID
	var day *int
	var meal *string
	err = tx.QueryRow(ctx,
		`UPDATE plan_slots SET day_of_week = $1, meal_type = $2, slot_order = $3
		 WHERE id = $4 AND weekly_plan_id = $5
		 RETURNING id, day_of_week, meal_type, slot_order, recipe_id, servings_multiplier, is_leftover`,
		dayOfWeek, mealType, slotOrder, slotID, planID,
	).Scan(&slot.ID, &day, &meal, &slot.SlotOrder, &recipeID, &slot.ServingsMultiplier, &slot.IsLeftover)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PlanSlot{}, ErrNotFound
		}
		return PlanSlot{}, err
	}
	slot.setPosition(day, meal)
	var title string
	if err := tx.QueryRow(ctx, `SELECT title FROM recipes WHERE id = $1`, recipeID).Scan(&title); err != nil {
		return PlanSlot{}, err
	}
	slot.Recipe = SlotRecipe{ID: recipeID, Title: title}

	if err := tx.Commit(ctx); err != nil {
		return PlanSlot{}, err
	}
	return slot, nil
}

func (s *Service) RemoveSlot(ctx context.Context, userID, planID, slotID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := checkPlanOwnership(ctx, tx, userID, planID); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM plan_slots WHERE id = $1 AND weekly_plan_id = $2`, slotID, planID); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (s *Service) ResetWeek(ctx context.Context, userID, planID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := checkPlanOwnership(ctx, tx, userID, planID); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM plan_slots WHERE weekly_plan_id = $1`, planID); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (s *Service) SetMode(ctx context.Context, userID, planID uuid.UUID, mode string, clear bool) (WeeklyPlan, error) {
	if mode != ModeGrid && mode != ModeList {
		return WeeklyPlan{}, validationErrorf("mode must be %q or %q", ModeGrid, ModeList)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return WeeklyPlan{}, err
	}
	defer tx.Rollback(ctx)

	if err := checkPlanOwnership(ctx, tx, userID, planID); err != nil {
		return WeeklyPlan{}, err
	}

	current, err := lockPlanMode(ctx, tx, planID, lockUpdate)
	if err != nil {
		return WeeklyPlan{}, err
	}

	deletedList := false
	if current != mode {
		locked, err := planIsLocked(ctx, tx, planID)
		if err != nil {
			return WeeklyPlan{}, err
		}
		if locked && !clear {
			return WeeklyPlan{}, ErrPlanNotEmpty
		}
		if locked {
			tag, err := tx.Exec(ctx, `DELETE FROM grocery_lists WHERE weekly_plan_id = $1`, planID)
			if err != nil {
				return WeeklyPlan{}, err
			}
			deletedList = tag.RowsAffected() > 0
			if _, err := tx.Exec(ctx, `DELETE FROM plan_slots WHERE weekly_plan_id = $1`, planID); err != nil {
				return WeeklyPlan{}, err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE weekly_plans SET mode = $1 WHERE id = $2`, mode, planID); err != nil {
			return WeeklyPlan{}, err
		}
	}

	var plan WeeklyPlan
	var householdID uuid.UUID
	err = tx.QueryRow(ctx,
		`SELECT id, week_start_date, mode, household_id FROM weekly_plans WHERE id = $1`,
		planID,
	).Scan(&plan.ID, &plan.WeekStartDate, &plan.Mode, &householdID)
	if err != nil {
		return WeeklyPlan{}, err
	}
	plan.ModeLocked, err = planIsLocked(ctx, tx, planID)
	if err != nil {
		return WeeklyPlan{}, err
	}
	plan.HasGroceryList, err = groceryListExists(ctx, tx, planID)
	if err != nil {
		return WeeklyPlan{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return WeeklyPlan{}, err
	}

	if deletedList && s.notifier != nil {
		s.notifier.Publish(householdID, events.Event{
			Type:   events.TypeGroceryListDeleted,
			PlanID: planID,
			Origin: events.OriginFromContext(ctx),
		})
	}

	slots, err := s.loadSlots(ctx, planID)
	if err != nil {
		log.Printf("plans: loading slots after a mode change for plan %v: %v", planID, err)
		return WeeklyPlan{}, err
	}
	plan.Slots = slots
	return plan, nil
}

func (s *Service) GetPlanModePreference(ctx context.Context, userID uuid.UUID) (string, error) {
	var mode string
	err := s.pool.QueryRow(ctx, `SELECT preferred_plan_mode FROM users WHERE id = $1`, userID).Scan(&mode)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	return mode, nil
}

func (s *Service) SetPlanModePreference(ctx context.Context, userID uuid.UUID, mode string) error {
	if mode != ModeGrid && mode != ModeList {
		return validationErrorf("planMode must be %q or %q", ModeGrid, ModeList)
	}
	tag, err := s.pool.Exec(ctx, `UPDATE users SET preferred_plan_mode = $1 WHERE id = $2`, mode, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func checkPlanOwnership(ctx context.Context, tx pgx.Tx, userID, planID uuid.UUID) error {
	var planHouseholdID uuid.UUID
	err := tx.QueryRow(ctx, `SELECT household_id FROM weekly_plans WHERE id = $1`, planID).Scan(&planHouseholdID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	callerHouseholdID, err := householdIDForUser(ctx, tx, userID)
	if err != nil {
		return err
	}
	if planHouseholdID != callerHouseholdID {
		return ErrForbidden
	}
	return nil
}

func (s *Service) loadSlots(ctx context.Context, planID uuid.UUID) ([]PlanSlot, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT ps.id, ps.day_of_week, ps.meal_type, ps.slot_order, ps.servings_multiplier, ps.is_leftover,
		        r.id, r.title
		 FROM plan_slots ps
		 JOIN recipes r ON r.id = ps.recipe_id
		 WHERE ps.weekly_plan_id = $1
		 ORDER BY ps.day_of_week, ps.meal_type, ps.slot_order`,
		planID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	slots := []PlanSlot{}
	for rows.Next() {
		var s PlanSlot
		var day *int
		var meal *string
		if err := rows.Scan(&s.ID, &day, &meal, &s.SlotOrder, &s.ServingsMultiplier, &s.IsLeftover, &s.Recipe.ID, &s.Recipe.Title); err != nil {
			return nil, err
		}
		s.setPosition(day, meal)
		slots = append(slots, s)
	}
	return slots, rows.Err()
}
