package plans

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tablewise/backend/internal/events"
)

func mustDate(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		t.Fatalf("parsing date %q: %v", s, err)
	}
	return d
}

func TestGetOrCreateWeek_CreatesOnFirstCallAndReturnsSameOnSecond(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	weekStart := mustDate(t, "2026-09-06")

	first, err := svc.GetOrCreateWeek(context.Background(), userID, weekStart)
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	if !first.WeekStartDate.Equal(weekStart) {
		t.Errorf("WeekStartDate = %v, want %v", first.WeekStartDate, weekStart)
	}

	second, err := svc.GetOrCreateWeek(context.Background(), userID, weekStart)
	if err != nil {
		t.Fatalf("GetOrCreateWeek (2nd call) returned error: %v", err)
	}
	if second.ID != first.ID {
		t.Errorf("second call created a new plan (id %v) instead of reusing %v", second.ID, first.ID)
	}
}

func TestGetOrCreateWeek_IsolatedPerUser(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	weekStart := mustDate(t, "2026-09-06")

	planA, err := svc.GetOrCreateWeek(context.Background(), userA, weekStart)
	if err != nil {
		t.Fatalf("GetOrCreateWeek(A) returned error: %v", err)
	}
	planB, err := svc.GetOrCreateWeek(context.Background(), userB, weekStart)
	if err != nil {
		t.Fatalf("GetOrCreateWeek(B) returned error: %v", err)
	}

	if planA.ID == planB.ID {
		t.Error("two different users got the same weekly_plans row for the same week")
	}
}

func TestAddSlot_CreatesSlotAndReturnsItWithRecipeTitle(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")

	slot, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek:          1,
		MealType:           "breakfast",
		SlotOrder:          0,
		RecipeID:           recipeID,
		ServingsMultiplier: 1,
	})
	if err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	if slot.DayOfWeek != 1 || slot.MealType != "breakfast" {
		t.Errorf("slot = %+v, want dayOfWeek=1 mealType=breakfast", slot)
	}
	if slot.Recipe.ID != recipeID || slot.Recipe.Title != "Oatmeal" {
		t.Errorf("slot.Recipe = %+v, want id=%v title=Oatmeal", slot.Recipe, recipeID)
	}

	updated, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek (reload) returned error: %v", err)
	}
	if len(updated.Slots) != 1 {
		t.Fatalf("plan.Slots = %v, want 1 entry", updated.Slots)
	}
}

func TestAddSlot_AllowsMultipleSnackSlotsSameDay(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeA := createTestRecipe(t, pool, &userID, "manual", "Chips")
	recipeB := createTestRecipe(t, pool, &userID, "manual", "Fruit")

	_, err = svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 2, MealType: "snack", SlotOrder: 0, RecipeID: recipeA, ServingsMultiplier: 1,
	})
	if err != nil {
		t.Fatalf("AddSlot (1st snack) returned error: %v", err)
	}
	_, err = svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 2, MealType: "snack", SlotOrder: 1, RecipeID: recipeB, ServingsMultiplier: 1,
	})
	if err != nil {
		t.Fatalf("AddSlot (2nd snack) returned error: %v", err)
	}

	reloaded, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek (reload) returned error: %v", err)
	}
	snackCount := 0
	for _, s := range reloaded.Slots {
		if s.DayOfWeek == 2 && s.MealType == "snack" {
			snackCount++
		}
	}
	if snackCount != 2 {
		t.Errorf("snack slots on day 2 = %d, want 2", snackCount)
	}
}

func TestAddSlot_IsLeftoverPersistsAndDefaultsFalse(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Chili")

	normal, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "dinner", SlotOrder: 0, RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if err != nil {
		t.Fatalf("AddSlot (normal) returned error: %v", err)
	}
	if normal.IsLeftover {
		t.Error("a slot created without IsLeftover set should default to false")
	}

	leftover, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 3, MealType: "dinner", SlotOrder: 0, RecipeID: recipeID, ServingsMultiplier: 1, IsLeftover: true,
	})
	if err != nil {
		t.Fatalf("AddSlot (leftover) returned error: %v", err)
	}
	if !leftover.IsLeftover {
		t.Error("IsLeftover: true should persist as true")
	}

	reloaded, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek (reload) returned error: %v", err)
	}
	var foundLeftover bool
	for _, s := range reloaded.Slots {
		if s.ID == leftover.ID {
			foundLeftover = s.IsLeftover
		}
	}
	if !foundLeftover {
		t.Error("reloaded plan should still show the leftover slot as IsLeftover=true")
	}
}

func TestAddSlot_InvalidDayOfWeekReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")

	_, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 7, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if !errors.Is(err, ErrValidation) {
		t.Errorf("AddSlot error = %v, want ErrValidation", err)
	}
}

func TestAddSlot_InvalidMealTypeReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")

	_, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "brunch", RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if !errors.Is(err, ErrValidation) {
		t.Errorf("AddSlot error = %v, want ErrValidation", err)
	}
}

func TestAddSlot_NonPositiveServingsMultiplierReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")

	_, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 0,
	})
	if !errors.Is(err, ErrValidation) {
		t.Errorf("AddSlot error = %v, want ErrValidation", err)
	}
}

func TestAddSlot_RecipeNotVisibleToUserReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userA, mustDate(t, "2026-09-06"))
	otherUsersRecipe := createTestRecipe(t, pool, &userB, "manual", "Not Yours")

	_, err := svc.AddSlot(context.Background(), userA, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: otherUsersRecipe, ServingsMultiplier: 1,
	})
	if !errors.Is(err, ErrValidation) {
		t.Errorf("AddSlot error = %v, want ErrValidation", err)
	}
}

func TestAddSlot_StarterRecipeIsAllowed(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	starterRecipe := createTestRecipe(t, pool, nil, "starter", "Starter Oatmeal")

	slot, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: starterRecipe, ServingsMultiplier: 1,
	})
	if err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}
	if slot.Recipe.ID != starterRecipe {
		t.Errorf("slot.Recipe.ID = %v, want %v", slot.Recipe.ID, starterRecipe)
	}
}

func TestAddSlot_PlanNotOwnedByUserReturnsForbidden(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userA, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userB, "manual", "Oatmeal")

	_, err := svc.AddSlot(context.Background(), userB, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("AddSlot error = %v, want ErrForbidden", err)
	}
}

func TestAddSlot_UnknownPlanReturnsNotFound(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")

	_, err := svc.AddSlot(context.Background(), userID, uuid.New(), AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("AddSlot error = %v, want ErrNotFound", err)
	}
}

func TestUpdateSlotServings_UpdatesMultiplier(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	slot, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	updated, err := svc.UpdateSlotServings(context.Background(), userID, plan.ID, slot.ID, 2.5)
	if err != nil {
		t.Fatalf("UpdateSlotServings returned error: %v", err)
	}
	if updated.ServingsMultiplier != 2.5 {
		t.Errorf("ServingsMultiplier = %v, want 2.5", updated.ServingsMultiplier)
	}
}

func TestUpdateSlotServings_NonPositiveReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	slot, _ := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	})

	_, err := svc.UpdateSlotServings(context.Background(), userID, plan.ID, slot.ID, -1)
	if !errors.Is(err, ErrValidation) {
		t.Errorf("UpdateSlotServings error = %v, want ErrValidation", err)
	}
}

func TestUpdateSlotServings_NotOwnedReturnsForbidden(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userA, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userA, "manual", "Oatmeal")
	slot, _ := svc.AddSlot(context.Background(), userA, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	})

	_, err := svc.UpdateSlotServings(context.Background(), userB, plan.ID, slot.ID, 2)
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("UpdateSlotServings error = %v, want ErrForbidden", err)
	}
}

func TestRemoveSlot_DeletesSlot(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	slot, _ := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	})

	if err := svc.RemoveSlot(context.Background(), userID, plan.ID, slot.ID); err != nil {
		t.Fatalf("RemoveSlot returned error: %v", err)
	}

	reloaded, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek (reload) returned error: %v", err)
	}
	if len(reloaded.Slots) != 0 {
		t.Errorf("plan.Slots after RemoveSlot = %v, want empty", reloaded.Slots)
	}
}

func TestMoveSlot_UpdatesDayMealTypeAndOrder(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	slot, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", SlotOrder: 0, RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	moved, err := svc.MoveSlot(context.Background(), userID, plan.ID, slot.ID, 5, "dinner", 2)
	if err != nil {
		t.Fatalf("MoveSlot returned error: %v", err)
	}
	if moved.DayOfWeek != 5 || moved.MealType != "dinner" || moved.SlotOrder != 2 {
		t.Errorf("moved slot = %+v, want DayOfWeek=5 MealType=dinner SlotOrder=2", moved)
	}
	if moved.ServingsMultiplier != 1 {
		t.Errorf("ServingsMultiplier = %v, want unchanged 1 (move shouldn't touch it)", moved.ServingsMultiplier)
	}
	if moved.Recipe.ID != recipeID {
		t.Errorf("Recipe.ID = %v, want unchanged %v", moved.Recipe.ID, recipeID)
	}
}

func TestMoveSlot_PreservesIsLeftover(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Chili")
	slot, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "dinner", SlotOrder: 0, RecipeID: recipeID, ServingsMultiplier: 1, IsLeftover: true,
	})
	if err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	moved, err := svc.MoveSlot(context.Background(), userID, plan.ID, slot.ID, 5, "dinner", 0)
	if err != nil {
		t.Fatalf("MoveSlot returned error: %v", err)
	}
	if !moved.IsLeftover {
		t.Error("moved.IsLeftover = false, want true -- MoveSlot must not lose the leftover flag in its response")
	}

	reloaded, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek (reload) returned error: %v", err)
	}
	var foundLeftover bool
	for _, s := range reloaded.Slots {
		if s.ID == moved.ID {
			foundLeftover = s.IsLeftover
		}
	}
	if !foundLeftover {
		t.Error("reloaded plan should still show the moved slot as IsLeftover=true")
	}
}

func TestMoveSlot_InvalidDayOfWeekReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	slot, _ := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	})

	_, err := svc.MoveSlot(context.Background(), userID, plan.ID, slot.ID, 7, "dinner", 0)
	if !errors.Is(err, ErrValidation) {
		t.Errorf("MoveSlot error = %v, want ErrValidation", err)
	}
}

func TestMoveSlot_InvalidMealTypeReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	slot, _ := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	})

	_, err := svc.MoveSlot(context.Background(), userID, plan.ID, slot.ID, 1, "brunch", 0)
	if !errors.Is(err, ErrValidation) {
		t.Errorf("MoveSlot error = %v, want ErrValidation", err)
	}
}

func TestMoveSlot_NotOwnedReturnsForbidden(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userA, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userA, "manual", "Oatmeal")
	slot, _ := svc.AddSlot(context.Background(), userA, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	})

	_, err := svc.MoveSlot(context.Background(), userB, plan.ID, slot.ID, 2, "dinner", 0)
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("MoveSlot error = %v, want ErrForbidden", err)
	}
}

func TestResetWeek_RemovesAllSlots(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	if _, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	}); err != nil {
		t.Fatalf("AddSlot: %v", err)
	}
	if _, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 2, MealType: "dinner", RecipeID: recipeID, ServingsMultiplier: 1,
	}); err != nil {
		t.Fatalf("AddSlot: %v", err)
	}

	if err := svc.ResetWeek(context.Background(), userID, plan.ID); err != nil {
		t.Fatalf("ResetWeek returned error: %v", err)
	}

	reloaded, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek (reload) returned error: %v", err)
	}
	if len(reloaded.Slots) != 0 {
		t.Errorf("plan.Slots after ResetWeek = %v, want empty", reloaded.Slots)
	}
	if reloaded.ID != plan.ID {
		t.Errorf("plan.ID after ResetWeek = %v, want unchanged %v (only slots should be cleared)", reloaded.ID, plan.ID)
	}
}

func TestResetWeek_NotOwnedReturnsForbidden(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userA, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userA, "manual", "Oatmeal")
	if _, err := svc.AddSlot(context.Background(), userA, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	}); err != nil {
		t.Fatalf("AddSlot: %v", err)
	}

	err := svc.ResetWeek(context.Background(), userB, plan.ID)
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("ResetWeek error = %v, want ErrForbidden", err)
	}

	reloaded, _ := svc.GetOrCreateWeek(context.Background(), userA, mustDate(t, "2026-09-06"))
	if len(reloaded.Slots) != 1 {
		t.Errorf("plan.Slots after forbidden ResetWeek = %v, want untouched (1 slot)", reloaded.Slots)
	}
}

func TestRemoveSlot_NotOwnedReturnsForbidden(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	plan, _ := svc.GetOrCreateWeek(context.Background(), userA, mustDate(t, "2026-09-06"))
	recipeID := createTestRecipe(t, pool, &userA, "manual", "Oatmeal")
	slot, _ := svc.AddSlot(context.Background(), userA, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	})

	err := svc.RemoveSlot(context.Background(), userB, plan.ID, slot.ID)
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("RemoveSlot error = %v, want ErrForbidden", err)
	}
}

func TestGetOrCreateWeek_HouseholdMembersShareTheSamePlan(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	joinHousehold(t, pool, userA, userB)
	weekStart := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)

	planA, err := svc.GetOrCreateWeek(context.Background(), userA, weekStart)
	if err != nil {
		t.Fatalf("GetOrCreateWeek(userA) returned error: %v", err)
	}
	planB, err := svc.GetOrCreateWeek(context.Background(), userB, weekStart)
	if err != nil {
		t.Fatalf("GetOrCreateWeek(userB) returned error: %v", err)
	}
	if planA.ID != planB.ID {
		t.Errorf("planA.ID = %v, planB.ID = %v, want the same plan for household members", planA.ID, planB.ID)
	}
}

func TestAddSlot_HouseholdMemberCanAddToPartnersPlan(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	joinHousehold(t, pool, userA, userB)
	recipeID := createTestRecipe(t, pool, &userA, "manual", "Test Recipe")
	weekStart := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)

	plan, err := svc.GetOrCreateWeek(context.Background(), userA, weekStart)
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	slot, err := svc.AddSlot(context.Background(), userB, plan.ID, AddSlotInput{
		DayOfWeek: 0, MealType: "dinner", SlotOrder: 0, RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if err != nil {
		t.Fatalf("AddSlot(userB, plan owned via household) returned error: %v", err)
	}
	if slot.Recipe.ID != recipeID {
		t.Errorf("slot.Recipe.ID = %v, want %v", slot.Recipe.ID, recipeID)
	}
}

func TestListWeeks_ReturnsOnlyCallingUsersWeeks(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)

	planA1, _ := svc.GetOrCreateWeek(context.Background(), userA, mustDate(t, "2026-09-06"))
	planA2, _ := svc.GetOrCreateWeek(context.Background(), userA, mustDate(t, "2026-09-13"))
	planB, _ := svc.GetOrCreateWeek(context.Background(), userB, mustDate(t, "2026-09-06"))

	weeks, err := svc.ListWeeks(context.Background(), userA)
	if err != nil {
		t.Fatalf("ListWeeks returned error: %v", err)
	}

	ids := map[uuid.UUID]bool{}
	for _, w := range weeks {
		ids[w.ID] = true
	}
	if !ids[planA1.ID] || !ids[planA2.ID] {
		t.Errorf("ListWeeks(A) = %v, missing A's plans", weeks)
	}
	if ids[planB.ID] {
		t.Errorf("ListWeeks(A) = %v, should not include B's plan", weeks)
	}
}

func newListPlan(t *testing.T, svc *Service, userID uuid.UUID) WeeklyPlan {
	t.Helper()
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	setPlanMode(t, svc.pool, plan.ID, ModeList)
	return plan
}

func TestAddSlot_ListPlanStoresARecipeWithNoDayOrMeal(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan := newListPlan(t, svc, userID)
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Chili")

	slot, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		Unscheduled: true, SlotOrder: 0, RecipeID: recipeID, ServingsMultiplier: 2,
	})
	if err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}
	if slot.Scheduled {
		t.Error("Scheduled = true, want false for a list-week slot")
	}

	reloaded, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	if len(reloaded.Slots) != 1 || reloaded.Slots[0].Scheduled || reloaded.Slots[0].Recipe.Title != "Chili" {
		t.Errorf("Slots = %+v, want one unscheduled Chili slot", reloaded.Slots)
	}
}

func TestAddSlot_ListPlanRejectsADayAndMeal(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan := newListPlan(t, svc, userID)
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Chili")

	_, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "dinner", RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if !errors.Is(err, ErrValidation) {
		t.Errorf("err = %v, want ErrValidation", err)
	}
}

func TestAddSlot_GridPlanRejectsAnUnscheduledRecipe(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Chili")

	_, err = svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		Unscheduled: true, RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if !errors.Is(err, ErrValidation) {
		t.Errorf("err = %v, want ErrValidation", err)
	}
}

func TestAddSlot_ListPlanRejectsLeftovers(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan := newListPlan(t, svc, userID)
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Chili")

	_, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		Unscheduled: true, IsLeftover: true, RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if !errors.Is(err, ErrValidation) {
		t.Errorf("err = %v, want ErrValidation", err)
	}
}

func TestUpdateSlotServings_WorksOnAnUnscheduledSlot(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan := newListPlan(t, svc, userID)
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Chili")
	slot, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		Unscheduled: true, RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	updated, err := svc.UpdateSlotServings(context.Background(), userID, plan.ID, slot.ID, 3)
	if err != nil {
		t.Fatalf("UpdateSlotServings returned error: %v", err)
	}
	if updated.ServingsMultiplier != 3 || updated.Scheduled {
		t.Errorf("updated = %+v, want multiplier 3 and unscheduled", updated)
	}
}

func TestMoveSlot_IsRefusedOnAListPlan(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan := newListPlan(t, svc, userID)
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Chili")
	slot, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		Unscheduled: true, RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	_, err = svc.MoveSlot(context.Background(), userID, plan.ID, slot.ID, 1, "dinner", 0)
	if !errors.Is(err, ErrValidation) {
		t.Errorf("err = %v, want ErrValidation", err)
	}
}

func TestGetOrCreateWeek_ReportsTheModeAndWhetherItIsLocked(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	if plan.Mode != ModeGrid || plan.ModeLocked {
		t.Fatalf("new plan = mode %q locked %v, want grid and unlocked", plan.Mode, plan.ModeLocked)
	}

	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	if _, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 0, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	}); err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}
	locked, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	if !locked.ModeLocked {
		t.Error("ModeLocked = false after a recipe was added, want true")
	}

	if err := svc.ResetWeek(context.Background(), userID, plan.ID); err != nil {
		t.Fatalf("ResetWeek returned error: %v", err)
	}
	reset, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	if reset.ModeLocked {
		t.Error("ModeLocked = true after the plan was reset with no grocery list, want false")
	}
}

type recordingNotifier struct {
	households []uuid.UUID
	events     []events.Event
}

func (n *recordingNotifier) Publish(householdID uuid.UUID, ev events.Event) {
	n.households = append(n.households, householdID)
	n.events = append(n.events, ev)
}

func insertGroceryList(t *testing.T, pool *pgxpool.Pool, planID uuid.UUID) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO grocery_lists (weekly_plan_id) VALUES ($1)`, planID); err != nil {
		t.Fatalf("inserting grocery list: %v", err)
	}
}

func countRows(t *testing.T, pool *pgxpool.Pool, query string, args ...interface{}) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("counting rows: %v", err)
	}
	return n
}

func TestSetMode_ChangesAnEmptyWeekWithoutClearing(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	updated, err := svc.SetMode(context.Background(), userID, plan.ID, ModeList, false)
	if err != nil {
		t.Fatalf("SetMode returned error: %v", err)
	}
	if updated.Mode != ModeList || updated.ModeLocked || len(updated.Slots) != 0 {
		t.Errorf("updated = %+v, want an unlocked empty list week", updated)
	}
}

func TestSetMode_RefusesAWeekThatHasRecipes(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	if _, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 0, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	}); err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	_, err = svc.SetMode(context.Background(), userID, plan.ID, ModeList, false)

	if !errors.Is(err, ErrPlanNotEmpty) {
		t.Fatalf("err = %v, want ErrPlanNotEmpty", err)
	}
	after, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	if after.Mode != ModeGrid || len(after.Slots) != 1 {
		t.Errorf("week = mode %q with %d slots, want it left as a grid week with 1 slot", after.Mode, len(after.Slots))
	}
}

func TestSetMode_RefusesWhenOnlyRecipeItemsRemainOnTheGroceryList(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	insertGroceryList(t, pool, plan.ID)
	insertGroceryItem(t, pool, plan.ID, false)

	_, err = svc.SetMode(context.Background(), userID, plan.ID, ModeList, false)

	if !errors.Is(err, ErrPlanNotEmpty) {
		t.Errorf("err = %v, want ErrPlanNotEmpty", err)
	}
}

func TestSetMode_ClearRemovesRecipesAndTheGroceryListThenSwitches(t *testing.T) {
	pool := testPool(t)
	notifier := &recordingNotifier{}
	svc := NewService(pool).WithNotifier(notifier)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	if _, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 0, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	}); err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}
	insertGroceryList(t, pool, plan.ID)

	updated, err := svc.SetMode(context.Background(), userID, plan.ID, ModeList, true)
	if err != nil {
		t.Fatalf("SetMode returned error: %v", err)
	}

	if updated.Mode != ModeList || updated.ModeLocked || len(updated.Slots) != 0 {
		t.Errorf("updated = %+v, want an unlocked empty list week", updated)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM grocery_lists WHERE weekly_plan_id = $1`, plan.ID); n != 0 {
		t.Errorf("grocery lists left = %d, want 0", n)
	}
	if len(notifier.events) != 1 || notifier.events[0].Type != events.TypeGroceryListDeleted || notifier.events[0].PlanID != plan.ID {
		t.Errorf("events = %+v, want one groceryList.deleted for the plan", notifier.events)
	}
}

func TestSetMode_ClearWithNoGroceryListPublishesNothing(t *testing.T) {
	pool := testPool(t)
	notifier := &recordingNotifier{}
	svc := NewService(pool).WithNotifier(notifier)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	if _, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 0, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	}); err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	if _, err := svc.SetMode(context.Background(), userID, plan.ID, ModeList, true); err != nil {
		t.Fatalf("SetMode returned error: %v", err)
	}

	if len(notifier.events) != 0 {
		t.Errorf("events = %+v, want none when no list was deleted", notifier.events)
	}
}

func TestSetMode_ToTheSameModeLeavesEverythingAlone(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	if _, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 0, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	}); err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	updated, err := svc.SetMode(context.Background(), userID, plan.ID, ModeGrid, true)
	if err != nil {
		t.Fatalf("SetMode returned error: %v", err)
	}

	if updated.Mode != ModeGrid || len(updated.Slots) != 1 || !updated.ModeLocked {
		t.Errorf("updated = %+v, want the grid week untouched and still locked", updated)
	}
}

func TestSetMode_RejectsAnUnknownMode(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	_, err = svc.SetMode(context.Background(), userID, plan.ID, "table", false)

	if !errors.Is(err, ErrValidation) {
		t.Errorf("err = %v, want ErrValidation", err)
	}
}

func TestSetMode_ForbidsAnotherHouseholdsPlan(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	owner := createTestUser(t, pool)
	stranger := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), owner, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	_, err = svc.SetMode(context.Background(), stranger, plan.ID, ModeList, false)

	if !errors.Is(err, ErrForbidden) {
		t.Errorf("err = %v, want ErrForbidden", err)
	}
}

func TestSetMode_WaitsForAnInFlightAddSlotAndThenRefuses(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")

	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("beginning transaction: %v", err)
	}
	defer tx.Rollback(ctx)
	if _, err := lockPlanMode(ctx, tx, plan.ID, lockShare); err != nil {
		t.Fatalf("locking plan: %v", err)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO plan_slots (weekly_plan_id, day_of_week, meal_type, slot_order, recipe_id) VALUES ($1, 0, 'dinner', 0, $2)`,
		plan.ID, recipeID,
	); err != nil {
		t.Fatalf("inserting slot: %v", err)
	}

	result := make(chan error, 1)
	go func() {
		_, err := svc.SetMode(ctx, userID, plan.ID, ModeList, false)
		result <- err
	}()
	select {
	case err := <-result:
		t.Fatalf("SetMode returned %v before the in-flight add committed", err)
	case <-time.After(300 * time.Millisecond):
	}

	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("committing the add: %v", err)
	}
	if err := <-result; !errors.Is(err, ErrPlanNotEmpty) {
		t.Errorf("err = %v, want ErrPlanNotEmpty once the add committed", err)
	}
}

func TestPlanModePreference_DefaultsToGridAndCanBeChanged(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)

	initial, err := svc.GetPlanModePreference(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetPlanModePreference returned error: %v", err)
	}
	if initial != ModeGrid {
		t.Errorf("initial = %q, want grid", initial)
	}

	if err := svc.SetPlanModePreference(context.Background(), userID, ModeList); err != nil {
		t.Fatalf("SetPlanModePreference returned error: %v", err)
	}
	changed, err := svc.GetPlanModePreference(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetPlanModePreference returned error: %v", err)
	}
	if changed != ModeList {
		t.Errorf("changed = %q, want list", changed)
	}
}

func TestSetPlanModePreference_RejectsAnUnknownMode(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)

	err := svc.SetPlanModePreference(context.Background(), userID, "table")

	if !errors.Is(err, ErrValidation) {
		t.Errorf("err = %v, want ErrValidation", err)
	}
}

func TestGetOrCreateWeek_ANewWeekStartsInThePreferredMode(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	if err := svc.SetPlanModePreference(context.Background(), userID, ModeList); err != nil {
		t.Fatalf("SetPlanModePreference returned error: %v", err)
	}

	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	if plan.Mode != ModeList {
		t.Errorf("Mode = %q, want list", plan.Mode)
	}
}

func TestGetOrCreateWeek_ChangingThePreferenceLeavesAnExistingWeekAlone(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	if _, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06")); err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	if err := svc.SetPlanModePreference(context.Background(), userID, ModeList); err != nil {
		t.Fatalf("SetPlanModePreference returned error: %v", err)
	}

	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	if plan.Mode != ModeGrid {
		t.Errorf("Mode = %q, want the existing week to stay grid", plan.Mode)
	}
}

func TestGetOrCreateWeek_AnExistingWeekKeepsItsModeForTheOtherMember(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	creator := createTestUser(t, pool)
	other := createTestUser(t, pool)
	joinHousehold(t, pool, creator, other)
	if err := svc.SetPlanModePreference(context.Background(), other, ModeList); err != nil {
		t.Fatalf("SetPlanModePreference returned error: %v", err)
	}
	if _, err := svc.GetOrCreateWeek(context.Background(), creator, mustDate(t, "2026-09-06")); err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	plan, err := svc.GetOrCreateWeek(context.Background(), other, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	if plan.Mode != ModeGrid {
		t.Errorf("Mode = %q, want the creator's grid mode", plan.Mode)
	}
}

func insertGroceryItem(t *testing.T, pool *pgxpool.Pool, planID uuid.UUID, manual bool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO grocery_list_items (grocery_list_id, custom_name, quantity, is_manual)
		 SELECT id, 'flour', 1, $2 FROM grocery_lists WHERE weekly_plan_id = $1`,
		planID, manual,
	); err != nil {
		t.Fatalf("inserting grocery item: %v", err)
	}
}

func TestGetOrCreateWeek_AnEmptyGroceryListDoesNotLockTheWeek(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	insertGroceryList(t, pool, plan.ID)

	reloaded, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	if reloaded.ModeLocked {
		t.Error("ModeLocked = true for a list with no items, want false")
	}
}

func TestGetOrCreateWeek_AListOfOnlyManualItemsDoesNotLockTheWeek(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	insertGroceryList(t, pool, plan.ID)
	insertGroceryItem(t, pool, plan.ID, true)

	reloaded, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	if reloaded.ModeLocked {
		t.Error("ModeLocked = true for a list with only manual items, want false")
	}
}

func TestGetOrCreateWeek_AListWithRecipeItemsLocksAWeekThatHasNoRecipes(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	insertGroceryList(t, pool, plan.ID)
	insertGroceryItem(t, pool, plan.ID, false)

	reloaded, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	if !reloaded.ModeLocked || len(reloaded.Slots) != 0 {
		t.Errorf("ModeLocked = %v with %d slots, want locked with none", reloaded.ModeLocked, len(reloaded.Slots))
	}
}

func TestSetMode_SwitchesAWeekWhoseListHasNoRecipeItemsAndKeepsTheList(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	insertGroceryList(t, pool, plan.ID)
	insertGroceryItem(t, pool, plan.ID, true)

	updated, err := svc.SetMode(context.Background(), userID, plan.ID, ModeList, false)
	if err != nil {
		t.Fatalf("SetMode returned error: %v", err)
	}

	if updated.Mode != ModeList {
		t.Errorf("Mode = %q, want list", updated.Mode)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM grocery_list_items gli JOIN grocery_lists gl ON gl.id = gli.grocery_list_id WHERE gl.weekly_plan_id = $1`, plan.ID); n != 1 {
		t.Errorf("grocery items left = %d, want the manual item kept", n)
	}
}

func TestSetMode_ClearDeletesAListThatOnlyHoldsRecipeItems(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	insertGroceryList(t, pool, plan.ID)
	insertGroceryItem(t, pool, plan.ID, false)

	updated, err := svc.SetMode(context.Background(), userID, plan.ID, ModeList, true)
	if err != nil {
		t.Fatalf("SetMode returned error: %v", err)
	}

	if updated.Mode != ModeList || updated.ModeLocked {
		t.Errorf("updated = %+v, want an unlocked list week", updated)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM grocery_lists WHERE weekly_plan_id = $1`, plan.ID); n != 0 {
		t.Errorf("grocery lists left = %d, want 0", n)
	}
}

func TestAddRecipes_ListPlanAddsEveryRecipeInTheOrderGivenAfterTheExistingOnes(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan := newListPlan(t, svc, userID)
	existing := createTestRecipe(t, pool, &userID, "manual", "Soup")
	first := createTestRecipe(t, pool, &userID, "manual", "Chili")
	second := createTestRecipe(t, pool, &userID, "manual", "Tacos")
	_, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		Unscheduled: true, SlotOrder: 4, RecipeID: existing, ServingsMultiplier: 1,
	})
	if err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	slots, err := svc.AddRecipes(context.Background(), userID, plan.ID, AddRecipesInput{
		RecipeIDs: []uuid.UUID{second, first, second}, ServingsMultiplier: 2,
	})
	if err != nil {
		t.Fatalf("AddRecipes returned error: %v", err)
	}

	if len(slots) != 3 {
		t.Fatalf("AddRecipes returned %d slots, want 3", len(slots))
	}
	wantTitles := []string{"Tacos", "Chili", "Tacos"}
	for i, slot := range slots {
		if slot.SlotOrder != 5+i || slot.Recipe.Title != wantTitles[i] || slot.Scheduled || slot.ServingsMultiplier != 2 {
			t.Errorf("slots[%d] = %+v, want order %d, title %s, unscheduled, servings 2", i, slot, 5+i, wantTitles[i])
		}
	}

	reloaded, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	if len(reloaded.Slots) != 4 {
		t.Errorf("plan has %d slots, want 4", len(reloaded.Slots))
	}
}

func TestAddRecipes_AnUnknownRecipeAddsNothing(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	otherUser := createTestUser(t, pool)
	plan := newListPlan(t, svc, userID)
	mine := createTestRecipe(t, pool, &userID, "manual", "Chili")
	theirs := createTestRecipe(t, pool, &otherUser, "manual", "Private")

	_, err := svc.AddRecipes(context.Background(), userID, plan.ID, AddRecipesInput{
		RecipeIDs: []uuid.UUID{mine, theirs}, ServingsMultiplier: 1,
	})
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("AddRecipes error = %v, want ErrValidation", err)
	}

	reloaded, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	if len(reloaded.Slots) != 0 {
		t.Errorf("plan has %d slots after a rejected batch, want 0", len(reloaded.Slots))
	}
}

func TestAddRecipes_GridWeekIsRejected(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Chili")

	_, err = svc.AddRecipes(context.Background(), userID, plan.ID, AddRecipesInput{
		RecipeIDs: []uuid.UUID{recipeID}, ServingsMultiplier: 1,
	})
	if !errors.Is(err, ErrValidation) {
		t.Errorf("AddRecipes error = %v, want ErrValidation", err)
	}
}

func TestAddRecipes_RejectsAnEmptyOrOversizedBatch(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan := newListPlan(t, svc, userID)
	tooMany := make([]uuid.UUID, maxRecipesPerBatch+1)
	for i := range tooMany {
		tooMany[i] = uuid.New()
	}

	for name, ids := range map[string][]uuid.UUID{"empty": nil, "oversized": tooMany} {
		_, err := svc.AddRecipes(context.Background(), userID, plan.ID, AddRecipesInput{RecipeIDs: ids, ServingsMultiplier: 1})
		if !errors.Is(err, ErrValidation) {
			t.Errorf("%s batch: error = %v, want ErrValidation", name, err)
		}
	}
}

func TestGetOrCreateWeek_ReportsWhetherAGroceryListExists(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	if plan.HasGroceryList {
		t.Fatal("HasGroceryList = true before any list exists, want false")
	}

	insertGroceryList(t, pool, plan.ID)
	reloaded, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	if !reloaded.HasGroceryList {
		t.Error("HasGroceryList = false for a week with an empty list, want true: an empty list still exists")
	}
}

func TestSetMode_ClearingTheWeekReportsNoGroceryList(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	insertGroceryList(t, pool, plan.ID)
	insertGroceryItem(t, pool, plan.ID, false)

	updated, err := svc.SetMode(context.Background(), userID, plan.ID, ModeList, true)
	if err != nil {
		t.Fatalf("SetMode returned error: %v", err)
	}

	if updated.HasGroceryList {
		t.Error("HasGroceryList = true after clearing the week, want false")
	}
}
