// Package identitytest provides a real-database test fixture for packages
// that need to exercise identity's tables from their own tests (e.g.
// internal/judge), without identity's production package importing "testing".
package identitytest

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

// TxForTest gives the caller a transaction rolled back at test cleanup, so
// nothing it writes persists in the dev database.
func TxForTest(t *testing.T) pgx.Tx {
	t.Helper()
	if os.Getenv("DATABASE_URL") == "" {
		// This path is relative to the calling test binary's working
		// directory, which `go test` sets to the package under test (e.g.
		// backend/internal/judge) -- not to this file's own directory. Every
		// current caller of TxForTest lives at backend/internal/<pkg>, the
		// same depth as backend/internal/identity, so the same "../../../.env"
		// identity's own testdb_test.go uses reaches the repo root here too.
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

// NewIngredient inserts a bare ingredient row for a test fixture.
func NewIngredient(t *testing.T, tx pgx.Tx, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := tx.QueryRow(context.Background(), `INSERT INTO ingredients (name) VALUES ($1) RETURNING id`, name).Scan(&id); err != nil {
		t.Fatalf("creating ingredient %q: %v", name, err)
	}
	return id
}
