package grocery

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type stalenessFixture struct {
	pool   *pgxpool.Pool
	svc    *Service
	userID uuid.UUID
	planID uuid.UUID
	cupID  uuid.UUID
	flour  uuid.UUID
	egg    uuid.UUID
}

func newStalenessFixture(t *testing.T) stalenessFixture {
	t.Helper()
	pool := testPool(t)
	userID := createTestUser(t, pool)
	return stalenessFixture{
		pool:   pool,
		svc:    NewService(pool),
		userID: userID,
		planID: createTestWeek(t, pool, userID),
		cupID:  ensureUnit(t, pool, "cup", "c", "volume", 236.588),
		flour:  createTestIngredient(t, pool, "flour-"+uuid.New().String()),
		egg:    createTestIngredient(t, pool, "egg-"+uuid.New().String()),
	}
}

func (f stalenessFixture) generate(t *testing.T) List {
	t.Helper()
	list, err := f.svc.Generate(context.Background(), f.userID, f.planID)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return list
}

func (f stalenessFixture) get(t *testing.T) List {
	t.Helper()
	list, err := f.svc.GetForPlan(context.Background(), f.userID, f.planID)
	if err != nil {
		t.Fatalf("GetForPlan: %v", err)
	}
	return list
}

// plan adds a recipe needing `quantity` cups of `ingredient` to the plan.
func (f stalenessFixture) plan(t *testing.T, ingredient uuid.UUID, quantity float64) (recipeID, slotID uuid.UUID) {
	t.Helper()
	recipeID = createTestRecipeWithIngredient(t, f.pool, f.userID, ingredient, f.cupID, quantity)
	slotID = addPlanSlot(t, f.pool, f.planID, recipeID, 0, "dinner", 1)
	return recipeID, slotID
}

func (f stalenessFixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func TestGetForPlan_FreshRightAfterGenerate(t *testing.T) {
	f := newStalenessFixture(t)
	f.plan(t, f.flour, 2)
	f.generate(t)

	got := f.get(t)
	if got.Stale || got.AutoRegenerate {
		t.Errorf("Stale=%v AutoRegenerate=%v, want both false", got.Stale, got.AutoRegenerate)
	}
}

func TestGetForPlan_StaleWhenThePlanGainsARecipe(t *testing.T) {
	f := newStalenessFixture(t)
	f.plan(t, f.flour, 2)
	f.generate(t)
	f.plan(t, f.egg, 1)

	got := f.get(t)
	if !got.Stale {
		t.Error("Stale = false, want true after a recipe was added")
	}
	if got.AutoRegenerate {
		t.Error("AutoRegenerate = true, want false: the list already had plan items")
	}
}

func TestGetForPlan_NotStaleWhenARecipeMovesToAnotherDay(t *testing.T) {
	f := newStalenessFixture(t)
	_, slotID := f.plan(t, f.flour, 2)
	f.generate(t)
	f.exec(t, `UPDATE plan_slots SET day_of_week = 4, meal_type = 'lunch' WHERE id = $1`, slotID)

	if got := f.get(t); got.Stale {
		t.Error("Stale = true, want false: moving a recipe does not change what to buy")
	}
}

func TestGetForPlan_StaleWhenARecipeIngredientQuantityChanges(t *testing.T) {
	f := newStalenessFixture(t)
	recipeID, _ := f.plan(t, f.flour, 2)
	f.generate(t)
	f.exec(t, `UPDATE recipe_ingredients SET quantity = quantity + 1 WHERE recipe_id = $1`, recipeID)

	if got := f.get(t); !got.Stale {
		t.Error("Stale = false, want true after the recipe itself was edited")
	}
}

func TestGetForPlan_AutoRegenerateWhenTheListWasMadeOnAnEmptyPlan(t *testing.T) {
	f := newStalenessFixture(t)
	f.generate(t) // the plan has no slots yet
	f.plan(t, f.flour, 2)

	got := f.get(t)
	if !got.Stale || !got.AutoRegenerate {
		t.Errorf("Stale=%v AutoRegenerate=%v, want both true", got.Stale, got.AutoRegenerate)
	}
}

func TestGetForPlan_NoAutoRegenerateOnceApproved(t *testing.T) {
	f := newStalenessFixture(t)
	list := f.generate(t)
	f.exec(t, `UPDATE grocery_lists SET status = 'approved', approved_at = now() WHERE id = $1`, list.ID)
	f.plan(t, f.flour, 2)

	got := f.get(t)
	if !got.Stale {
		t.Error("Stale = false, want true")
	}
	if got.AutoRegenerate {
		t.Error("AutoRegenerate = true, want false for an approved list")
	}
}

func TestGetForPlan_NoAutoRegenerateWhenTheUserRemovedEveryPlanItem(t *testing.T) {
	f := newStalenessFixture(t)
	f.plan(t, f.flour, 2)
	list := f.generate(t)
	// The user deliberately clears the list. It now looks like a list with no
	// plan items, but it was generated against a non-empty plan.
	f.exec(t, `DELETE FROM grocery_list_items WHERE grocery_list_id = $1`, list.ID)
	f.plan(t, f.egg, 1)

	got := f.get(t)
	if !got.Stale {
		t.Error("Stale = false, want true")
	}
	if got.AutoRegenerate {
		t.Error("AutoRegenerate = true, want false: regenerating would bring back what the user removed")
	}
}

func TestGetForPlan_AdoptsTheCurrentPlanForAListWithNoStoredFingerprint(t *testing.T) {
	f := newStalenessFixture(t)
	f.plan(t, f.flour, 2)
	listID := createEmptyList(t, f.pool, f.planID) // plan_hash is NULL, as for a pre-existing list

	if got := f.get(t); got.Stale || got.AutoRegenerate {
		t.Fatalf("Stale=%v AutoRegenerate=%v, want both false on first read", got.Stale, got.AutoRegenerate)
	}
	var stored *string
	if err := f.pool.QueryRow(context.Background(), `SELECT plan_hash FROM grocery_lists WHERE id = $1`, listID).Scan(&stored); err != nil {
		t.Fatalf("reading plan_hash: %v", err)
	}
	if stored == nil {
		t.Fatal("plan_hash is still NULL, want the current fingerprint stored")
	}

	f.plan(t, f.egg, 1)
	if got := f.get(t); !got.Stale {
		t.Error("Stale = false, want true once the plan changes after adoption")
	}
}

func TestGenerate_ClearsStaleness(t *testing.T) {
	f := newStalenessFixture(t)
	f.plan(t, f.flour, 2)
	f.generate(t)
	f.plan(t, f.egg, 1)
	if !f.get(t).Stale {
		t.Fatal("setup: list should be stale")
	}

	f.generate(t)
	if got := f.get(t); got.Stale || got.AutoRegenerate {
		t.Errorf("Stale=%v AutoRegenerate=%v, want both false after regenerating", got.Stale, got.AutoRegenerate)
	}
}

func TestGenerate_KeepsManualItemsWhenFillingAListMadeOnAnEmptyPlan(t *testing.T) {
	f := newStalenessFixture(t)
	list := f.generate(t) // empty plan
	if _, err := f.svc.AddManualItem(context.Background(), f.userID, list.ID, "ketchup", 1, ""); err != nil {
		t.Fatalf("AddManualItem: %v", err)
	}
	f.plan(t, f.flour, 2)

	filled := f.generate(t)
	var manual, planned int
	for _, item := range filled.Items {
		if item.IsManual {
			manual++
		} else {
			planned++
		}
	}
	if manual != 1 || planned != 1 {
		t.Errorf("items = %+v, want the manual item kept plus one planned item", filled.Items)
	}
}
