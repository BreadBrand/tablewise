package grocery

import (
	"context"
	"errors"
	"testing"
)

// TestCheckPlanOwnership_HouseholdMemberCanAccessPartnersGroceryList proves
// that a household member -- not just the plan's original creator -- can
// access a partner's grocery list/plan via checkPlanOwnership, now that
// weekly_plans.household_id (added in Task 7) is the basis for the
// ownership check rather than raw user_id equality.
func TestCheckPlanOwnership_HouseholdMemberCanAccessPartnersGroceryList(t *testing.T) {
	pool := testPool(t)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	joinHousehold(t, pool, userA, userB)

	planID := createTestWeekOn(t, pool, userA, "2026-02-02")

	if err := checkPlanOwnership(context.Background(), pool, userB, planID); err != nil {
		t.Errorf("checkPlanOwnership(userB, partner's plan) = %v, want nil", err)
	}
}

// TestCheckListOwnership_HouseholdMemberCanAccessPartnersList proves the
// list-level check (used by add-manual-item, delete, approve, and the
// ambiguity/unit-conflict endpoints) scopes to the household like the plan-
// and item-level checks do, and still rejects someone outside it.
func TestCheckListOwnership_HouseholdMemberCanAccessPartnersList(t *testing.T) {
	pool := testPool(t)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	outsider := createTestUser(t, pool)
	joinHousehold(t, pool, userA, userB)

	planID := createTestWeekOn(t, pool, userA, "2026-02-09")
	listID := createEmptyList(t, pool, planID)

	if err := checkListOwnership(context.Background(), pool, userB, listID); err != nil {
		t.Errorf("checkListOwnership(userB, partner's list) = %v, want nil", err)
	}
	if err := checkListOwnership(context.Background(), pool, outsider, listID); !errors.Is(err, ErrForbidden) {
		t.Errorf("checkListOwnership(outsider) = %v, want ErrForbidden", err)
	}
}
