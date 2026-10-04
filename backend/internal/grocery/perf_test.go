package grocery

import (
	"context"
	"testing"
	"time"
)

const (
	perfSlotCount      = 35
	generateTimeBudget = 750 * time.Millisecond
)

func TestPerfGenerateFullWeek(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)

	tag, err := pool.Exec(ctx,
		`INSERT INTO plan_slots (weekly_plan_id, day_of_week, meal_type, slot_order, recipe_id, servings_multiplier, is_leftover)
		 SELECT $1, (n - 1) % 7, (ARRAY['breakfast','lunch','dinner','snack','dinner'])[(n - 1) / 7 + 1], 0, r.id, 1, false
		 FROM (SELECT id, row_number() OVER (ORDER BY id) AS n FROM recipes WHERE source_type = 'starter' LIMIT $2) r`,
		planID, perfSlotCount,
	)
	if err != nil {
		t.Fatalf("seeding slots: %v", err)
	}
	if tag.RowsAffected() < perfSlotCount {
		t.Skipf("only %d starter recipes available, need %d", tag.RowsAffected(), perfSlotCount)
	}

	svc := NewService(pool)

	start := time.Now()
	list, err := svc.Generate(ctx, userID, planID)
	first := time.Since(start)
	if err != nil {
		t.Fatalf("first generate: %v", err)
	}

	start = time.Now()
	if _, err := svc.Generate(ctx, userID, planID); err != nil {
		t.Fatalf("regenerate: %v", err)
	}
	again := time.Since(start)

	t.Logf("generate %d slots -> %d items: first %v, regenerate %v", perfSlotCount, len(list.Items), first, again)
	if first > generateTimeBudget {
		t.Errorf("first generate took %v, budget %v", first, generateTimeBudget)
	}
	if again > generateTimeBudget {
		t.Errorf("regenerate took %v, budget %v", again, generateTimeBudget)
	}
}
