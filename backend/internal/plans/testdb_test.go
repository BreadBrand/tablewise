package plans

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
	email := fmt.Sprintf("plans-test-%s@example.com", uuid.New())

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

// createTestRecipe seeds a minimal recipe row directly via SQL -- plan
// tests only care about a recipe's id/title/visibility, not its
// ingredients, so this avoids depending on the recipes package.
func createTestRecipe(t *testing.T, pool *pgxpool.Pool, ownerUserID *uuid.UUID, sourceType, title string) uuid.UUID {
	t.Helper()

	var id uuid.UUID
	err := pool.QueryRow(context.Background(),
		`INSERT INTO recipes (owner_user_id, title, instructions, servings, source_type)
		 VALUES ($1, $2, ARRAY['N/A'], 1, $3)
		 RETURNING id`,
		ownerUserID, title, sourceType,
	).Scan(&id)
	if err != nil {
		t.Fatalf("creating test recipe: %v", err)
	}

	t.Cleanup(func() {
		ctx := context.Background()
		// plan_slots.recipe_id has no ON DELETE CASCADE (deliberately --
		// production shouldn't silently cascade-delete plan history), so
		// clear any referencing slots first regardless of test cleanup
		// ordering, or the recipe delete below silently no-ops on an FK
		// violation and leaks the row.
		_, _ = pool.Exec(ctx, `DELETE FROM plan_slots WHERE recipe_id = $1`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM recipes WHERE id = $1`, id)
	})
	return id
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
