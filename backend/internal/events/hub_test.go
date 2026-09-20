package events

import (
	"testing"

	"github.com/google/uuid"
)

func subscriberCount(h *Hub, householdID uuid.UUID) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs[householdID])
}

func notified(s *Subscription) bool {
	select {
	case <-s.C():
		return true
	default:
		return false
	}
}

func TestHub_PublishReachesOnlySubscribersOfThatHousehold(t *testing.T) {
	hub := NewHub()
	householdA, householdB := uuid.New(), uuid.New()
	subA := hub.Subscribe(uuid.New(), householdA)
	defer subA.Close()
	subB := hub.Subscribe(uuid.New(), householdB)
	defer subB.Close()

	plan := uuid.New()
	hub.Publish(householdA, Event{Type: TypeGroceryListChanged, PlanID: plan, Origin: "tab-1"})

	if !notified(subA) {
		t.Fatal("subscriber in the target household was not notified")
	}
	got := subA.Drain()
	if len(got) != 1 || got[0].PlanID != plan || got[0].Origin != "tab-1" || got[0].Type != TypeGroceryListChanged {
		t.Errorf("Drain() = %+v, want one changed event for plan %v from tab-1", got, plan)
	}
	if notified(subB) {
		t.Error("subscriber in a different household was notified")
	}
}

func TestHub_CoalescesPerPlanAndKeepsDistinctPlans(t *testing.T) {
	hub := NewHub()
	household := uuid.New()
	sub := hub.Subscribe(uuid.New(), household)
	defer sub.Close()

	planA, planB := uuid.New(), uuid.New()
	hub.Publish(household, Event{Type: TypeGroceryListChanged, PlanID: planA, Origin: "x"})
	hub.Publish(household, Event{Type: TypeGroceryListChanged, PlanID: planA, Origin: "x"})
	hub.Publish(household, Event{Type: TypeGroceryListChanged, PlanID: planB, Origin: "x"})

	got := sub.Drain()
	if len(got) != 2 || got[0].PlanID != planA || got[1].PlanID != planB {
		t.Fatalf("Drain() = %+v, want one event per plan, in first-seen order (A then B)", got)
	}
	if again := sub.Drain(); len(again) != 0 {
		t.Errorf("second Drain() = %+v, want empty", again)
	}
}

func TestHub_LatestTypeWinsWithinAPlan(t *testing.T) {
	hub := NewHub()
	household := uuid.New()
	sub := hub.Subscribe(uuid.New(), household)
	defer sub.Close()
	plan := uuid.New()

	// changed then deleted collapses to deleted...
	hub.Publish(household, Event{Type: TypeGroceryListChanged, PlanID: plan, Origin: "x"})
	hub.Publish(household, Event{Type: TypeGroceryListDeleted, PlanID: plan, Origin: "x"})
	if got := sub.Drain(); len(got) != 1 || got[0].Type != TypeGroceryListDeleted {
		t.Fatalf("Drain() = %+v, want a single deleted event", got)
	}

	// ...and delete then regenerate collapses to changed.
	hub.Publish(household, Event{Type: TypeGroceryListDeleted, PlanID: plan, Origin: "x"})
	hub.Publish(household, Event{Type: TypeGroceryListChanged, PlanID: plan, Origin: "x"})
	if got := sub.Drain(); len(got) != 1 || got[0].Type != TypeGroceryListChanged {
		t.Fatalf("Drain() = %+v, want a single changed event", got)
	}
}

func TestHub_ConflictingOriginsCollapseToEmpty(t *testing.T) {
	hub := NewHub()
	household := uuid.New()
	sub := hub.Subscribe(uuid.New(), household)
	defer sub.Close()
	plan := uuid.New()

	// Two different tabs changed the same list before the reader woke up. If
	// the last origin won, the last writer's tab would ignore the batch and
	// miss the other tab's change.
	hub.Publish(household, Event{Type: TypeGroceryListChanged, PlanID: plan, Origin: "tab-1"})
	hub.Publish(household, Event{Type: TypeGroceryListChanged, PlanID: plan, Origin: "tab-2"})

	got := sub.Drain()
	if len(got) != 1 || got[0].Origin != "" {
		t.Errorf("Drain() = %+v, want one event with an empty origin", got)
	}
}

func TestHub_CloseStopsDeliveryAndUnregisters(t *testing.T) {
	hub := NewHub()
	household := uuid.New()
	sub := hub.Subscribe(uuid.New(), household)

	sub.Close()
	sub.Close() // idempotent

	select {
	case <-sub.Done():
	default:
		t.Error("Done() not closed after Close()")
	}
	if got := subscriberCount(hub, household); got != 0 {
		t.Errorf("subscriberCount = %d, want 0", got)
	}
	hub.Publish(household, Event{Type: TypeGroceryListChanged, PlanID: uuid.New()})
	if notified(sub) {
		t.Error("closed subscription was notified")
	}
}

func TestHub_DisconnectUserClosesAllTheirSubscriptionsOnly(t *testing.T) {
	hub := NewHub()
	household := uuid.New()
	me, other := uuid.New(), uuid.New()
	mine1 := hub.Subscribe(me, household)
	mine2 := hub.Subscribe(me, household)
	theirs := hub.Subscribe(other, household)
	defer theirs.Close()

	hub.DisconnectUser(me)

	for i, s := range []*Subscription{mine1, mine2} {
		select {
		case <-s.Done():
		default:
			t.Errorf("subscription %d of the disconnected user is still open", i+1)
		}
	}
	select {
	case <-theirs.Done():
		t.Error("another user's subscription was closed")
	default:
	}
	if got := subscriberCount(hub, household); got != 1 {
		t.Errorf("subscriberCount = %d, want 1", got)
	}
}
