package identity

import (
	"bytes"
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DB is what the store needs; both pgx.Tx and *pgxpool.Pool satisfy it.
type DB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// OrderedPair orders two ids the way the verdict and decision tables require (a < b).
func OrderedPair(a, b uuid.UUID) (lo, hi uuid.UUID) {
	if bytes.Compare(a[:], b[:]) > 0 {
		return b, a
	}
	return a, b
}

type namedIngredient struct {
	id   uuid.UUID
	name string
}

// loadIngredients reads the whole catalogue first, so no rows are open when the inserts run.
func loadIngredients(ctx context.Context, db DB) ([]namedIngredient, error) {
	rows, err := db.Query(ctx, `SELECT id, name FROM ingredients`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []namedIngredient
	for rows.Next() {
		var n namedIngredient
		if err := rows.Scan(&n.id, &n.name); err != nil {
			return nil, err
		}
		all = append(all, n)
	}
	return all, rows.Err()
}

// recordSame stores a rules verdict of "same" and returns 1 if it wrote or replaced a row. A rules
// row is left alone; a row from any other source is replaced, since rules are deterministic.
func recordSame(ctx context.Context, db DB, a, b uuid.UUID) (int64, error) {
	lo, hi := OrderedPair(a, b)
	tag, err := db.Exec(ctx,
		`INSERT INTO ingredient_pair_verdicts (ingredient_a_id, ingredient_b_id, verdict, source)
		 VALUES ($1, $2, 'same', 'rules')
		 ON CONFLICT (ingredient_a_id, ingredient_b_id) DO UPDATE
		 SET verdict = 'same', source = 'rules', reason = '', model = '', prompt_version = 0, created_at = now()
		 WHERE ingredient_pair_verdicts.source <> 'rules'`,
		lo, hi,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// RecordRulesVerdicts compares a newly created ingredient with every other ingredient and stores a
// "same" verdict for each one whose MatchKey is equal. It returns how many rows it wrote.
func RecordRulesVerdicts(ctx context.Context, db DB, newID uuid.UUID, newName string) (int64, error) {
	key := MatchKey(newName)
	if key == "" {
		return 0, nil
	}
	all, err := loadIngredients(ctx, db)
	if err != nil {
		return 0, err
	}
	var written int64
	for _, other := range all {
		if other.id == newID || MatchKey(other.name) != key {
			continue
		}
		n, err := recordSame(ctx, db, newID, other.id)
		if err != nil {
			return written, err
		}
		written += n
	}
	return written, nil
}

// BackfillResult reports what BackfillRules did.
type BackfillResult struct {
	Ingredients int   // ingredients looked at
	Groups      int   // groups of two or more ingredients sharing a key
	Verdicts    int64 // verdict rows written or replaced
}

// BackfillRules writes a "same" verdict for every pair of existing ingredients that share a key.
// It is safe to run repeatedly: a second run writes nothing.
func BackfillRules(ctx context.Context, db DB) (BackfillResult, error) {
	all, err := loadIngredients(ctx, db)
	if err != nil {
		return BackfillResult{}, err
	}
	result := BackfillResult{Ingredients: len(all)}
	byKey := map[string][]uuid.UUID{}
	for _, ing := range all {
		if key := MatchKey(ing.name); key != "" {
			byKey[key] = append(byKey[key], ing.id)
		}
	}
	for _, ids := range byKey {
		if len(ids) < 2 {
			continue
		}
		result.Groups++
		for i := 0; i < len(ids); i++ {
			for j := i + 1; j < len(ids); j++ {
				n, err := recordSame(ctx, db, ids[i], ids[j])
				if err != nil {
					return result, err
				}
				result.Verdicts += n
			}
		}
	}
	return result, nil
}
