package grocery

import (
	"context"
	"errors"
	"testing"
)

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
