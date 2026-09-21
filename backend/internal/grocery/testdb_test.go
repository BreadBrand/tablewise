package grocery

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	if os.Getenv("DATABASE_URL") == "" {
		_ = godotenv.Load("../../../.env")
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping test that requires Postgres")
	}

	pool, err := pgxpool.New(context.Background(), dbURL)
	if err != nil {
		t.Fatalf("creating pool: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		t.Fatalf("pinging database: %v", err)
	}

	t.Cleanup(pool.Close)
	return pool
}

func createTestUser(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	email := fmt.Sprintf("grocery-test-%s@example.com", uuid.New())

	var id uuid.UUID
	err := pool.QueryRow(context.Background(),
		`INSERT INTO users (email, password_hash) VALUES ($1, 'x') RETURNING id`,
		email,
	).Scan(&id)
	if err != nil {
		t.Fatalf("creating test user: %v", err)
	}

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, id)
	})
	return id
}

func createTestWeek(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) uuid.UUID {
	t.Helper()
	// A fixed date is safe: each test gets its own fresh user via
	// createTestUser, and weekly_plans is unique per (user_id, week).
	return createTestWeekOn(t, pool, userID, "2026-09-06")
}

func createTestWeekOn(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID, weekStartDate string) uuid.UUID {
	t.Helper()

	var id uuid.UUID
	err := pool.QueryRow(context.Background(),
		`INSERT INTO weekly_plans (user_id, household_id, week_start_date)
		 VALUES ($1, (SELECT household_id FROM household_members WHERE user_id = $1), $2)
		 RETURNING id`,
		userID, weekStartDate,
	).Scan(&id)
	if err != nil {
		t.Fatalf("creating test week: %v", err)
	}
	// weekly_plans -> plan_slots -> grocery_lists all cascade from users on
	// delete, and users are always cleaned up, so no explicit cleanup needed
	// here beyond what createTestUser already registers.
	return id
}

// ensureUnit returns the id of a units row with the given name, creating it
// if it doesn't already exist yet (units are shared seed data, not
// per-test fixtures).
func ensureUnit(t *testing.T, pool *pgxpool.Pool, name, abbreviation, unitType string, conversionToBase float64) uuid.UUID {
	t.Helper()

	var id uuid.UUID
	err := pool.QueryRow(context.Background(), `SELECT id FROM units WHERE name = $1`, name).Scan(&id)
	if err == nil {
		return id
	}

	err = pool.QueryRow(context.Background(),
		`INSERT INTO units (name, abbreviation, unit_type, conversion_to_base) VALUES ($1, $2, $3, $4) RETURNING id`,
		name, abbreviation, unitType, conversionToBase,
	).Scan(&id)
	if err != nil {
		t.Fatalf("creating test unit %q: %v", name, err)
	}
	return id
}

func createTestIngredient(t *testing.T, pool *pgxpool.Pool, name string) uuid.UUID {
	t.Helper()

	var id uuid.UUID
	err := pool.QueryRow(context.Background(),
		`INSERT INTO ingredients (name) VALUES ($1) ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name RETURNING id`,
		name,
	).Scan(&id)
	if err != nil {
		t.Fatalf("creating test ingredient %q: %v", name, err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM ingredients WHERE id = $1`, id)
	})
	return id
}

func setIngredientDensity(t *testing.T, pool *pgxpool.Pool, ingredientID uuid.UUID, gramsPerML float64) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO ingredient_densities (ingredient_id, grams_per_milliliter) VALUES ($1, $2)
		 ON CONFLICT (ingredient_id) DO UPDATE SET grams_per_milliliter = EXCLUDED.grams_per_milliliter`,
		ingredientID, gramsPerML,
	)
	if err != nil {
		t.Fatalf("setting density: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM ingredient_densities WHERE ingredient_id = $1`, ingredientID)
	})
}

// createTestRecipe seeds a minimal owned recipe with one ingredient line.
func createTestRecipeWithIngredient(t *testing.T, pool *pgxpool.Pool, ownerID, ingredientID, unitID uuid.UUID, quantity float64) uuid.UUID {
	t.Helper()
	ctx := context.Background()

	var recipeID uuid.UUID
	err := pool.QueryRow(ctx,
		`INSERT INTO recipes (owner_user_id, title, instructions, servings, source_type)
		 VALUES ($1, 'Test Recipe', ARRAY['N/A'], 1, 'manual') RETURNING id`,
		ownerID,
	).Scan(&recipeID)
	if err != nil {
		t.Fatalf("creating test recipe: %v", err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		// plan_slots.recipe_id has no ON DELETE CASCADE (deliberately --
		// production shouldn't silently cascade-delete plan history), so
		// clear any referencing slots first regardless of test cleanup
		// ordering, or the recipe delete below silently no-ops on an FK
		// violation and leaks the row (same fix as internal/plans).
		_, _ = pool.Exec(ctx, `DELETE FROM plan_slots WHERE recipe_id = $1`, recipeID)
		_, _ = pool.Exec(ctx, `DELETE FROM recipes WHERE id = $1`, recipeID)
	})

	_, err = pool.Exec(ctx,
		`INSERT INTO recipe_ingredients (recipe_id, ingredient_id, quantity, unit_id, display_order, raw_text)
		 SELECT $1, $2, $3, $4, 0, i.name FROM ingredients i WHERE i.id = $2`,
		recipeID, ingredientID, quantity, unitID,
	)
	if err != nil {
		t.Fatalf("creating test recipe_ingredients row: %v", err)
	}

	return recipeID
}

func joinHousehold(t *testing.T, pool *pgxpool.Pool, a, b uuid.UUID) {
	t.Helper()
	var aHousehold uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT household_id FROM household_members WHERE user_id = $1`, a).Scan(&aHousehold); err != nil {
		t.Fatalf("looking up a's household: %v", err)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE household_members SET household_id = $1 WHERE user_id = $2`, aHousehold, b); err != nil {
		t.Fatalf("joining b to a's household: %v", err)
	}
}

func addPlanSlot(t *testing.T, pool *pgxpool.Pool, planID, recipeID uuid.UUID, dayOfWeek int, mealType string, servingsMultiplier float64) uuid.UUID {
	t.Helper()

	var id uuid.UUID
	err := pool.QueryRow(context.Background(),
		`INSERT INTO plan_slots (weekly_plan_id, day_of_week, meal_type, slot_order, recipe_id, servings_multiplier)
		 VALUES ($1, $2, $3, 0, $4, $5) RETURNING id`,
		planID, dayOfWeek, mealType, recipeID, servingsMultiplier,
	).Scan(&id)
	if err != nil {
		t.Fatalf("creating plan slot: %v", err)
	}
	return id
}

func createEmptyList(t *testing.T, pool *pgxpool.Pool, planID uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(context.Background(),
		`INSERT INTO grocery_lists (weekly_plan_id) VALUES ($1) RETURNING id`,
		planID,
	).Scan(&id)
	if err != nil {
		t.Fatalf("creating test grocery list: %v", err)
	}
	// grocery_lists cascades from weekly_plans, which cascades from users.
	return id
}

func householdOf(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT household_id FROM household_members WHERE user_id = $1`, userID).Scan(&id); err != nil {
		t.Fatalf("looking up household: %v", err)
	}
	return id
}
