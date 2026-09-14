package recipes

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

// testPool returns a pool against the real dev Postgres instance. Recipe
// CRUD is tested end-to-end against the actual schema (constraints, unique
// ingredient names, cascade deletes) rather than mocked.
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
	email := fmt.Sprintf("recipes-test-%s@example.com", uuid.New())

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

// ensureUnit returns the id of a units row with the given name, creating it
// if it doesn't already exist (units are seed data shared across tests, not
// per-test fixtures to clean up).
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

func cleanupRecipe(t *testing.T, pool *pgxpool.Pool, recipeID uuid.UUID) {
	t.Helper()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM recipes WHERE id = $1`, recipeID)
	})
}

// cleanupUnit removes a units row by name. Unlike ensureUnit's shared seed
// units, a unit a test auto-creates via resolveUnit's unknown-unit fallback
// (a random uuid-suffixed name, never reused) is a genuine per-test
// artifact that would otherwise accumulate in the shared dev database
// across every test run.
func cleanupUnit(t *testing.T, pool *pgxpool.Pool, name string) {
	t.Helper()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM units WHERE name = $1`, name)
	})
}

// joinHousehold merges b into a's household, the same end-state Accept
// produces -- used directly by SQL here so recipes/plans/grocery tests
// don't need to depend on the household package.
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
