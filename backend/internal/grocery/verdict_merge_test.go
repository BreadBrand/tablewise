package grocery

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type verdictFixture struct {
	pool   *pgxpool.Pool
	svc    *Service
	userID uuid.UUID
	planID uuid.UUID
	cupID  uuid.UUID
	suffix string
}

func newVerdictFixture(t *testing.T) verdictFixture {
	t.Helper()
	pool := testPool(t)
	userID := createTestUser(t, pool)
	return verdictFixture{
		pool: pool, svc: NewService(pool), userID: userID,
		planID: createTestWeek(t, pool, userID),
		cupID:  ensureUnit(t, pool, "cup", "c", "volume", 236.588),
		suffix: uuid.New().String(),
	}
}

// planned creates an ingredient and puts a recipe needing qty cups of it on the plan.
func (f verdictFixture) planned(t *testing.T, name string, qty float64) uuid.UUID {
	t.Helper()
	ingredientID := createTestIngredient(t, f.pool, name+"-"+f.suffix)
	recipe := createTestRecipeWithIngredient(t, f.pool, f.userID, ingredientID, f.cupID, qty)
	addPlanSlot(t, f.pool, f.planID, recipe, 0, "dinner", 1)
	return ingredientID
}

func (f verdictFixture) verdict(t *testing.T, a, b uuid.UUID, verdict, source string) {
	t.Helper()
	lo, hi := sortIDs(a, b)
	if _, err := f.pool.Exec(context.Background(),
		`INSERT INTO ingredient_pair_verdicts (ingredient_a_id, ingredient_b_id, verdict, source) VALUES ($1, $2, $3, $4)
		 ON CONFLICT (ingredient_a_id, ingredient_b_id) DO UPDATE SET verdict = EXCLUDED.verdict, source = EXCLUDED.source`,
		lo, hi, verdict, source,
	); err != nil {
		t.Fatalf("storing verdict: %v", err)
	}
}

func (f verdictFixture) verdictWithReason(t *testing.T, a, b uuid.UUID, verdict, source, reason string) {
	t.Helper()
	lo, hi := sortIDs(a, b)
	if _, err := f.pool.Exec(context.Background(),
		`INSERT INTO ingredient_pair_verdicts (ingredient_a_id, ingredient_b_id, verdict, source, reason) VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (ingredient_a_id, ingredient_b_id) DO UPDATE SET verdict = EXCLUDED.verdict, source = EXCLUDED.source, reason = EXCLUDED.reason`,
		lo, hi, verdict, source, reason,
	); err != nil {
		t.Fatalf("storing verdict: %v", err)
	}
}

func (f verdictFixture) personSeparate(t *testing.T, a, b uuid.UUID) {
	t.Helper()
	lo, hi := sortIDs(a, b)
	if _, err := f.pool.Exec(context.Background(),
		`INSERT INTO ingredient_merge_decisions (user_id, ingredient_a_id, ingredient_b_id, decision) VALUES ($1, $2, $3, 'separate')`,
		f.userID, lo, hi,
	); err != nil {
		t.Fatalf("storing decision: %v", err)
	}
}

func (f verdictFixture) generate(t *testing.T) List {
	t.Helper()
	list, err := f.svc.Generate(context.Background(), f.userID, f.planID)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return list
}

func names(items []Item) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.IngredientName
	}
	return out
}

func TestGenerate_MergesIngredientsWithASameVerdictAndKeepsTheShorterName(t *testing.T) {
	f := newVerdictFixture(t)
	short := f.planned(t, "eggs", 2)
	long := f.planned(t, "large eggs", 1)
	f.verdict(t, short, long, "same", "rules")

	list := f.generate(t)

	if len(list.Items) != 1 {
		t.Fatalf("items = %v, want 1 merged line", names(list.Items))
	}
	if list.Items[0].IngredientName != "eggs-"+f.suffix || list.Items[0].Quantity != 3 || list.Items[0].Unit != "cup" {
		t.Errorf("item = %+v, want 3 cup of the shorter name", list.Items[0])
	}
	if len(list.AutoMerges) != 1 {
		t.Fatalf("AutoMerges = %+v, want 1", list.AutoMerges)
	}
	m := list.AutoMerges[0]
	if m.FoldedIngredientID != long || m.FoldedName != "large eggs-"+f.suffix || m.KeptName != "eggs-"+f.suffix || m.Source != "rules" {
		t.Errorf("AutoMerge = %+v, want the long name folded into the short one, source rules", m)
	}
}

func TestGetForPlan_ReturnsWhatWasCombinedAutomatically(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "eggs", 1)
	b := f.planned(t, "large eggs", 1)
	f.verdict(t, a, b, "same", "rules")
	f.generate(t)

	got, err := f.svc.GetForPlan(context.Background(), f.userID, f.planID)
	if err != nil {
		t.Fatalf("GetForPlan: %v", err)
	}
	if len(got.AutoMerges) != 1 {
		t.Errorf("AutoMerges = %+v, want 1 (returned on read, not only on generate)", got.AutoMerges)
	}
}

func TestGenerate_WithoutAVerdictNothingIsMerged(t *testing.T) {
	f := newVerdictFixture(t)
	f.planned(t, "eggs", 1)
	f.planned(t, "large eggs", 1)

	list := f.generate(t)
	if len(list.Items) != 2 || len(list.AutoMerges) != 0 {
		t.Errorf("items = %v, AutoMerges = %+v, want 2 lines and none combined", names(list.Items), list.AutoMerges)
	}
}

func TestGenerate_MergesAConnectedGroupAsAWhole(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "garlic cloves", 1)
	b := f.planned(t, "garlic cloves, minced", 1)
	c := f.planned(t, "garlic cloves, roasted", 1)
	// Only a chain: a~b and b~c. The group is still one purchase.
	f.verdict(t, a, b, "same", "rules")
	f.verdict(t, b, c, "same", "rules")

	list := f.generate(t)

	if len(list.Items) != 1 || list.Items[0].Quantity != 3 {
		t.Fatalf("items = %+v, want one line of 3 cups", list.Items)
	}
	if list.Items[0].IngredientName != "garlic cloves-"+f.suffix {
		t.Errorf("kept name = %q, want the shortest, %q", list.Items[0].IngredientName, "garlic cloves-"+f.suffix)
	}
	if len(list.AutoMerges) != 2 {
		t.Errorf("AutoMerges = %+v, want 2 folded names", list.AutoMerges)
	}
}

func TestGenerate_APersonsKeepSeparateBeatsAVerdict(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "eggs", 1)
	b := f.planned(t, "large eggs", 1)
	f.verdict(t, a, b, "same", "rules")
	f.personSeparate(t, a, b)

	list := f.generate(t)
	if len(list.Items) != 2 || len(list.AutoMerges) != 0 {
		t.Errorf("items = %v, AutoMerges = %+v, want the person's decision to keep 2 lines", names(list.Items), list.AutoMerges)
	}
}

func TestGenerate_LeavesAGroupAloneWhenItContainsADifferentVerdict(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "onion", 1)
	b := f.planned(t, "red onion", 1)
	c := f.planned(t, "yellow onion", 1)
	f.verdict(t, a, b, "same", "rules")
	f.verdict(t, a, c, "same", "rules")
	f.verdict(t, b, c, "different", "llm") // b and c must stay apart, so the group cannot merge as a whole

	list := f.generate(t)
	if len(list.Items) != 3 || len(list.AutoMerges) != 0 {
		t.Errorf("items = %v, AutoMerges = %+v, want the conflicted group left for a person", names(list.Items), list.AutoMerges)
	}
}

func TestGenerate_NeverMergesManualItems(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "eggs", 1)
	b := f.planned(t, "large eggs", 1)
	f.verdict(t, a, b, "same", "rules")
	list := f.generate(t)
	if _, err := f.svc.AddManualItem(context.Background(), f.userID, list.ID, "large eggs-"+f.suffix, 6, ""); err != nil {
		t.Fatalf("AddManualItem: %v", err)
	}

	regenerated := f.generate(t)
	manual := 0
	for _, item := range regenerated.Items {
		if item.IsManual {
			manual++
		}
	}
	if manual != 1 || len(regenerated.Items) != 2 {
		t.Errorf("items = %+v, want the merged plan line plus the untouched manual item", regenerated.Items)
	}
}

func TestGenerate_RebuildsTheAutoMergeRecordEveryTime(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "eggs", 1)
	b := f.planned(t, "large eggs", 1)
	f.verdict(t, a, b, "same", "rules")
	if len(f.generate(t).AutoMerges) != 1 {
		t.Fatal("setup: expected one automatic merge")
	}

	f.personSeparate(t, a, b)
	again := f.generate(t)
	if len(again.AutoMerges) != 0 || len(again.Items) != 2 {
		t.Errorf("items = %v, AutoMerges = %+v, want none after a person said keep separate", names(again.Items), again.AutoMerges)
	}
}

func TestApprove_IsNotBlockedByAutomaticMerges(t *testing.T) {
	f := newVerdictFixture(t)
	// Names similar enough that they would raise a prompt if they were not merged.
	a := f.planned(t, "eggs", 1)
	b := f.planned(t, "large eggs", 1)
	f.verdict(t, a, b, "same", "rules")
	list := f.generate(t)

	approved, err := f.svc.Approve(context.Background(), f.userID, list.ID)
	if err != nil {
		t.Fatalf("Approve: %v", err)
	}
	if approved.Status != "approved" {
		t.Errorf("Status = %q, want approved", approved.Status)
	}
}
