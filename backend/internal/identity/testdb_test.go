package identity

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

// txForTest gives every test its own transaction, rolled back at the end, so nothing is left
// in the dev database (which also holds real data).
func txForTest(t *testing.T) pgx.Tx {
	t.Helper()
	if os.Getenv("DATABASE_URL") == "" {
		_ = godotenv.Load("../../../.env")
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set; skipping test that requires Postgres")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("creating pool: %v", err)
	}
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() {
		_ = tx.Rollback(context.Background())
		pool.Close()
	})
	return tx
}

func newIngredient(t *testing.T, tx pgx.Tx, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := tx.QueryRow(context.Background(), `INSERT INTO ingredients (name) VALUES ($1) RETURNING id`, name).Scan(&id); err != nil {
		t.Fatalf("creating ingredient %q: %v", name, err)
	}
	return id
}

func verdictBetween(t *testing.T, tx pgx.Tx, a, b uuid.UUID) (verdict, source string, found bool) {
	t.Helper()
	lo, hi := OrderedPair(a, b)
	err := tx.QueryRow(context.Background(),
		`SELECT verdict, source FROM ingredient_pair_verdicts WHERE ingredient_a_id = $1 AND ingredient_b_id = $2`, lo, hi,
	).Scan(&verdict, &source)
	return verdict, source, err == nil
}
