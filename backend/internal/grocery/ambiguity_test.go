package grocery

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

// similarNamePair returns two ingredient names that share a common random
// suffix (so trigram similarity stays high regardless of the base words,
// keeping the test robust to threshold tuning) while remaining unique
// across test runs.
func similarNamePair() (a, b string) {
	token := uuid.New().String()
	return "olive oil " + token, "extra virgin olive oil " + token
}

func TestListAmbiguities_FlagsSimilarNamesWithNoDecision(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	nameA, nameB := similarNamePair()
	ingA := createTestIngredient(t, pool, nameA)
	ingB := createTestIngredient(t, pool, nameB)
	recipeA := createTestRecipeWithIngredient(t, pool, userID, ingA, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, ingB, cupID, 1)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	pairs, err := svc.ListAmbiguities(context.Background(), userID, list.ID)
	if err != nil {
		t.Fatalf("ListAmbiguities returned error: %v", err)
	}
	if len(pairs) != 1 {
		t.Fatalf("pairs = %+v, want 1 ambiguous pair", pairs)
	}
	names := map[string]bool{pairs[0].IngredientA.Name: true, pairs[0].IngredientB.Name: true}
	if !names[nameA] || !names[nameB] {
		t.Errorf("pair = %+v, want %q and %q", pairs[0], nameA, nameB)
	}
}

func TestListAmbiguities_DoesNotFlagDissimilarNames(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	ingA := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	ingB := createTestIngredient(t, pool, "chicken-broth-"+uuid.New().String())
	recipeA := createTestRecipeWithIngredient(t, pool, userID, ingA, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, ingB, cupID, 1)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	pairs, err := svc.ListAmbiguities(context.Background(), userID, list.ID)
	if err != nil {
		t.Fatalf("ListAmbiguities returned error: %v", err)
	}
	if len(pairs) != 0 {
		t.Errorf("pairs = %+v, want none (unrelated names)", pairs)
	}
}

func TestResolveAmbiguity_SeparateStopsFlaggingThePair(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	nameA, nameB := similarNamePair()
	ingA := createTestIngredient(t, pool, nameA)
	ingB := createTestIngredient(t, pool, nameB)
	recipeA := createTestRecipeWithIngredient(t, pool, userID, ingA, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, ingB, cupID, 1)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	pairs, err := svc.ListAmbiguities(context.Background(), userID, list.ID)
	if err != nil || len(pairs) != 1 {
		t.Fatalf("setup: ListAmbiguities = %+v, %v", pairs, err)
	}

	if err := svc.ResolveAmbiguity(context.Background(), userID, list.ID, pairs[0].ID, "separate", nil); err != nil {
		t.Fatalf("ResolveAmbiguity returned error: %v", err)
	}

	after, err := svc.ListAmbiguities(context.Background(), userID, list.ID)
	if err != nil {
		t.Fatalf("ListAmbiguities returned error: %v", err)
	}
	if len(after) != 0 {
		t.Errorf("pairs after separate = %+v, want none", after)
	}

	reloaded, err := svc.GetForPlan(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("GetForPlan returned error: %v", err)
	}
	if len(reloaded.Items) != 2 {
		t.Errorf("Items = %+v, want still 2 separate lines ('separate' doesn't combine them)", reloaded.Items)
	}
}

func TestResolveAmbiguity_MergeCombinesTheTwoLinesImmediately(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	nameA, nameB := similarNamePair()
	ingA := createTestIngredient(t, pool, nameA)
	ingB := createTestIngredient(t, pool, nameB)
	recipeA := createTestRecipeWithIngredient(t, pool, userID, ingA, cupID, 2)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, ingB, cupID, 1)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	pairs, err := svc.ListAmbiguities(context.Background(), userID, list.ID)
	if err != nil || len(pairs) != 1 {
		t.Fatalf("setup: ListAmbiguities = %+v, %v", pairs, err)
	}

	keep := pairs[0].IngredientA
	if err := svc.ResolveAmbiguity(context.Background(), userID, list.ID, pairs[0].ID, "merge", &keep.ID); err != nil {
		t.Fatalf("ResolveAmbiguity returned error: %v", err)
	}

	reloaded, err := svc.GetForPlan(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("GetForPlan returned error: %v", err)
	}
	if len(reloaded.Items) != 1 {
		t.Fatalf("Items = %+v, want 1 combined line", reloaded.Items)
	}
	if reloaded.Items[0].Quantity != 3 {
		t.Errorf("Quantity = %v, want 3 (2+1, same unit)", reloaded.Items[0].Quantity)
	}
	if reloaded.Items[0].IngredientName != keep.Name {
		t.Errorf("IngredientName = %q, want the user-chosen keep name %q", reloaded.Items[0].IngredientName, keep.Name)
	}
}

func TestResolveAmbiguity_DecisionAppliesSilentlyOnFutureGenerate(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	nameA, nameB := similarNamePair()
	ingA := createTestIngredient(t, pool, nameA)
	ingB := createTestIngredient(t, pool, nameB)
	recipeA := createTestRecipeWithIngredient(t, pool, userID, ingA, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, ingB, cupID, 1)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	pairs, _ := svc.ListAmbiguities(context.Background(), userID, list.ID)
	keep := pairs[0].IngredientA.ID
	if err := svc.ResolveAmbiguity(context.Background(), userID, list.ID, pairs[0].ID, "merge", &keep); err != nil {
		t.Fatalf("ResolveAmbiguity returned error: %v", err)
	}

	// A brand new plan/list for the same user and same two ingredients
	// should merge them automatically, without surfacing the pair again.
	planID2 := createTestWeekOn(t, pool, userID, "2026-09-13")
	recipeA2 := createTestRecipeWithIngredient(t, pool, userID, ingA, cupID, 1)
	recipeB2 := createTestRecipeWithIngredient(t, pool, userID, ingB, cupID, 1)
	addPlanSlot(t, pool, planID2, recipeA2, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID2, recipeB2, 1, "lunch", 1)

	list2, err := svc.Generate(context.Background(), userID, planID2)
	if err != nil {
		t.Fatalf("Generate (2nd plan) returned error: %v", err)
	}

	pairs2, err := svc.ListAmbiguities(context.Background(), userID, list2.ID)
	if err != nil {
		t.Fatalf("ListAmbiguities (2nd plan) returned error: %v", err)
	}
	if len(pairs2) != 0 {
		t.Errorf("pairs2 = %+v, want none -- decision should apply silently", pairs2)
	}
	if len(list2.Items) != 1 {
		t.Errorf("list2.Items = %+v, want 1 merged line", list2.Items)
	}
}

func TestApprove_SucceedsWhenNoAmbiguitiesRemain(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	ingredientID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	recipe := createTestRecipeWithIngredient(t, pool, userID, ingredientID, cupID, 1)
	addPlanSlot(t, pool, planID, recipe, 0, "breakfast", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	approved, err := svc.Approve(context.Background(), userID, list.ID)
	if err != nil {
		t.Fatalf("Approve returned error: %v", err)
	}
	if approved.Status != "approved" {
		t.Errorf("Status = %q, want approved", approved.Status)
	}
	if approved.ApprovedAt == nil {
		t.Error("ApprovedAt = nil, want a timestamp")
	}
}

func TestApprove_FailsWithConflictWhenAmbiguitiesRemain(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	nameA, nameB := similarNamePair()
	ingA := createTestIngredient(t, pool, nameA)
	ingB := createTestIngredient(t, pool, nameB)
	recipeA := createTestRecipeWithIngredient(t, pool, userID, ingA, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, ingB, cupID, 1)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	_, err = svc.Approve(context.Background(), userID, list.ID)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("Approve() error = %v, want ErrConflict", err)
	}
}

func TestApprove_FailsWithConflictWhenUnitConflictsRemain(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	gramID := ensureUnit(t, pool, "gram", "g", "weight", 1)

	milk := createTestIngredient(t, pool, "milk-"+uuid.New().String())
	recipeA := createTestRecipeWithIngredient(t, pool, userID, milk, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, milk, gramID, 50)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	_, err = svc.Approve(context.Background(), userID, list.ID)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("Approve() error = %v, want ErrConflict (unit conflict still unresolved)", err)
	}
}

func TestGenerate_RevertsApprovalWhenNewAmbiguityAppears(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	nameA, nameB := similarNamePair()
	ingA := createTestIngredient(t, pool, nameA)
	recipeA := createTestRecipeWithIngredient(t, pool, userID, ingA, cupID, 1)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	if _, err := svc.Approve(context.Background(), userID, list.ID); err != nil {
		t.Fatalf("Approve returned error: %v", err)
	}

	// Adding a name-similar ingredient's recipe to the same plan should
	// introduce a fresh, undecided ambiguous pair.
	ingB := createTestIngredient(t, pool, nameB)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, ingB, cupID, 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	regenerated, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate (regenerate) returned error: %v", err)
	}
	if regenerated.Status != "unresolved" {
		t.Errorf("Status = %q, want it reverted to unresolved after a new ambiguity appeared", regenerated.Status)
	}
	if regenerated.ApprovedAt != nil {
		t.Error("ApprovedAt should be cleared when reverting to unresolved")
	}
}

func TestDetectAmbiguities_ExcludesAPairVerdictedDifferent(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "ground beef", 1)
	b := f.planned(t, "ground pork", 1)
	f.verdict(t, a, b, "different", "llm")

	pairs, err := f.svc.ListAmbiguities(context.Background(), f.userID, f.generate(t).ID)
	if err != nil {
		t.Fatalf("ListAmbiguities: %v", err)
	}
	for _, p := range pairs {
		if (p.IngredientA.ID == a && p.IngredientB.ID == b) || (p.IngredientA.ID == b && p.IngredientB.ID == a) {
			t.Error("a pair verdicted 'different' still appears as an ambiguity prompt")
		}
	}
}

func TestDetectAmbiguities_AttachesAnUnsureVerdictsReasonAsAHint(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "salt", 1)
	b := f.planned(t, "kosher salt", 1)
	f.verdictWithReason(t, a, b, "unsure", "llm", "table vs kosher salt; often swapped")

	pairs, err := f.svc.ListAmbiguities(context.Background(), f.userID, f.generate(t).ID)
	if err != nil {
		t.Fatalf("ListAmbiguities: %v", err)
	}
	var found *AmbiguousPair
	for i := range pairs {
		if (pairs[i].IngredientA.ID == a && pairs[i].IngredientB.ID == b) || (pairs[i].IngredientA.ID == b && pairs[i].IngredientB.ID == a) {
			found = &pairs[i]
		}
	}
	if found == nil {
		t.Fatal("an 'unsure' pair should still prompt, but was not found")
	}
	if found.Hint == nil || *found.Hint != "table vs kosher salt; often swapped" {
		t.Errorf("Hint = %v, want the stored reason", found.Hint)
	}
}

func TestDetectAmbiguities_NoVerdictHasNoHint(t *testing.T) {
	f := newVerdictFixture(t)
	f.planned(t, "olive oil", 1)
	f.planned(t, "extra virgin olive oil", 1)

	pairs, err := f.svc.ListAmbiguities(context.Background(), f.userID, f.generate(t).ID)
	if err != nil {
		t.Fatalf("ListAmbiguities: %v", err)
	}
	if len(pairs) == 0 {
		t.Fatal("setup: expected a similarity-based ambiguity")
	}
	if pairs[0].Hint != nil {
		t.Errorf("Hint = %v, want nil when no verdict exists", *pairs[0].Hint)
	}
}

func TestGenerate_RevertsApprovalWhenNewUnitConflictAppears(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	gramID := ensureUnit(t, pool, "gram", "g", "weight", 1)

	milk := createTestIngredient(t, pool, "milk-"+uuid.New().String())
	recipeA := createTestRecipeWithIngredient(t, pool, userID, milk, cupID, 1)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	if _, err := svc.Approve(context.Background(), userID, list.ID); err != nil {
		t.Fatalf("Approve returned error: %v", err)
	}

	// Adding a weight-unit line for the same ingredient (no density on
	// file) should introduce a fresh unit conflict.
	recipeB := createTestRecipeWithIngredient(t, pool, userID, milk, gramID, 50)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	regenerated, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate (regenerate) returned error: %v", err)
	}
	if regenerated.Status != "unresolved" {
		t.Error("Status should have reverted to unresolved after a new unit conflict appeared")
	}
	if regenerated.ApprovedAt != nil {
		t.Error("ApprovedAt should be cleared when reverting to unresolved")
	}
}
