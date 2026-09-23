// Package plans implements the weekly planner (FR12-FR17): one weekly_plans
// row per household per week, holding day/meal-type plan_slots that each
// point at a recipe. Household members share the same plan row.
package plans

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	// ErrValidation wraps a specific, user-facing validation message.
	ErrValidation = errors.New("validation failed")
	ErrNotFound   = errors.New("plan not found")
	ErrForbidden  = errors.New("not permitted to modify this plan")
)

var validMealTypes = map[string]bool{
	"breakfast": true,
	"lunch":     true,
	"dinner":    true,
	"snack":     true,
}

type SlotRecipe struct {
	ID    uuid.UUID
	Title string
}

type PlanSlot struct {
	ID                 uuid.UUID
	DayOfWeek          int
	MealType           string
	SlotOrder          int
	Recipe             SlotRecipe
	ServingsMultiplier float64
	IsLeftover         bool
}

type WeeklyPlan struct {
	ID            uuid.UUID
	WeekStartDate time.Time
	Slots         []PlanSlot
}

type WeeklyPlanSummary struct {
	ID            uuid.UUID
	WeekStartDate time.Time
}

type AddSlotInput struct {
	DayOfWeek          int
	MealType           string
	SlotOrder          int
	RecipeID           uuid.UUID
	ServingsMultiplier float64
	IsLeftover         bool
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func validationErrorf(format string, args ...interface{}) error {
	return fmt.Errorf("%w: %s", ErrValidation, fmt.Sprintf(format, args...))
}

// householdIDForUser resolves the household a user belongs to. Every user
// has exactly one household (solo by default, shared once they accept an
// invite -- see the household package), so this is what every
// weekly_plans lookup/write resolves through instead of the raw userID.
func householdIDForUser(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...interface{}) pgx.Row
}, userID uuid.UUID) (uuid.UUID, error) {
	var householdID uuid.UUID
	err := q.QueryRow(ctx, `SELECT household_id FROM household_members WHERE user_id = $1`, userID).Scan(&householdID)
	return householdID, err
}

// GetOrCreateWeek returns the household's plan for the given week, creating
// an empty one if it doesn't exist yet (FR12, FR17). Household members
// share one weekly_plans row per week, so whichever member calls this
// first creates it and every other member sees the same plan.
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
		`INSERT INTO weekly_plans (user_id, household_id, week_start_date) VALUES ($1, $2, $3)
		 ON CONFLICT (household_id, week_start_date) DO UPDATE SET household_id = EXCLUDED.household_id
		 RETURNING id, week_start_date`,
		userID, householdID, weekStart,
	).Scan(&plan.ID, &plan.WeekStartDate)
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

// ListWeeks returns a summary of every week the user's household has a plan
// for, newest first (FR17).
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

// AddSlot assigns a recipe to a day/meal-type slot on the user's plan
// (FR13). Multiple slots with the same day+mealType are allowed -- that's
// what lets a day's snack slot hold more than one assignment (FR14).
func (s *Service) AddSlot(ctx context.Context, userID, planID uuid.UUID, input AddSlotInput) (PlanSlot, error) {
	if input.DayOfWeek < 0 || input.DayOfWeek > 6 {
		return PlanSlot{}, validationErrorf("dayOfWeek must be between 0 and 6")
	}
	if !validMealTypes[input.MealType] {
		return PlanSlot{}, validationErrorf("invalid meal type %q", input.MealType)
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
		DayOfWeek:          input.DayOfWeek,
		MealType:           input.MealType,
		SlotOrder:          input.SlotOrder,
		ServingsMultiplier: input.ServingsMultiplier,
		Recipe:             SlotRecipe{ID: input.RecipeID, Title: recipeTitle},
		IsLeftover:         input.IsLeftover,
	}
	err = tx.QueryRow(ctx,
		`INSERT INTO plan_slots (weekly_plan_id, day_of_week, meal_type, slot_order, recipe_id, servings_multiplier, is_leftover)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING id`,
		planID, input.DayOfWeek, input.MealType, input.SlotOrder, input.RecipeID, input.ServingsMultiplier, input.IsLeftover,
	).Scan(&slot.ID)
	if err != nil {
		return PlanSlot{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return PlanSlot{}, err
	}
	return slot, nil
}

// UpdateSlotServings adjusts a slot's servings multiplier (FR15).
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
	err = tx.QueryRow(ctx,
		`UPDATE plan_slots SET servings_multiplier = $1
		 WHERE id = $2 AND weekly_plan_id = $3
		 RETURNING id, day_of_week, meal_type, slot_order, recipe_id, servings_multiplier, is_leftover`,
		multiplier, slotID, planID,
	).Scan(&slot.ID, &slot.DayOfWeek, &slot.MealType, &slot.SlotOrder, &recipeID, &slot.ServingsMultiplier, &slot.IsLeftover)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PlanSlot{}, ErrNotFound
		}
		return PlanSlot{}, err
	}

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

// MoveSlot relocates an existing slot to a different day/meal-type/position
// -- dragging a placed recipe from one grid cell to another, rather than
// removing it and re-dragging a fresh assignment from the recipe picker.
// Deliberately separate from UpdateSlotServings (FR15's contract) rather
// than folding day/mealType into that same call: they're different user
// actions (adjusting a serving size vs. relocating the assignment), and
// keeping them apart means neither caller has to pass fields it isn't
// changing.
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

	var slot PlanSlot
	var recipeID uuid.UUID
	err = tx.QueryRow(ctx,
		`UPDATE plan_slots SET day_of_week = $1, meal_type = $2, slot_order = $3
		 WHERE id = $4 AND weekly_plan_id = $5
		 RETURNING id, day_of_week, meal_type, slot_order, recipe_id, servings_multiplier, is_leftover`,
		dayOfWeek, mealType, slotOrder, slotID, planID,
	).Scan(&slot.ID, &slot.DayOfWeek, &slot.MealType, &slot.SlotOrder, &recipeID, &slot.ServingsMultiplier, &slot.IsLeftover)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PlanSlot{}, ErrNotFound
		}
		return PlanSlot{}, err
	}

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

// RemoveSlot deletes a slot from the user's plan (FR16).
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

// ResetWeek clears every slot from a plan (the "start over" escape hatch)
// without deleting the weekly_plans row itself, so its id/week_start_date
// stay stable for anything already referencing it (e.g. a grocery list --
// the next Generate for this plan sees no slots and clears/detaches its
// lines via the existing regenerate-diff rules, so nothing special is
// needed here for that).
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
		if err := rows.Scan(&s.ID, &s.DayOfWeek, &s.MealType, &s.SlotOrder, &s.ServingsMultiplier, &s.IsLeftover, &s.Recipe.ID, &s.Recipe.Title); err != nil {
			return nil, err
		}
		slots = append(slots, s)
	}
	return slots, rows.Err()
}
