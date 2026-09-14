package grocery

import (
	"context"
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
