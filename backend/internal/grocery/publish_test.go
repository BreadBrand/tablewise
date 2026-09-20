package grocery

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tablewise/backend/internal/events"
)

type recordedEvent struct {
	householdID uuid.UUID
	event       events.Event
}

type recordingNotifier struct {
	mu  sync.Mutex
	got []recordedEvent
}

func (r *recordingNotifier) Publish(householdID uuid.UUID, ev events.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got = append(r.got, recordedEvent{householdID, ev})
}

func (r *recordingNotifier) all() []recordedEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]recordedEvent(nil), r.got...)
}

func (r *recordingNotifier) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got = nil
}

func newNotifyingService(pool *pgxpool.Pool) (*Service, *recordingNotifier) {
	n := &recordingNotifier{}
	return NewService(pool).WithNotifier(n), n
}

func assertOneEvent(t *testing.T, n *recordingNotifier, wantType string, planID, householdID uuid.UUID, origin string) {
	t.Helper()
	got := n.all()
	if len(got) != 1 {
		t.Fatalf("published %d events (%+v), want exactly 1", len(got), got)
	}
	if got[0].householdID != householdID {
		t.Errorf("household = %v, want %v", got[0].householdID, householdID)
	}
	want := events.Event{Type: wantType, PlanID: planID, Origin: origin}
	if got[0].event != want {
		t.Errorf("event = %+v, want %+v", got[0].event, want)
	}
}

func TestPublish_AddManualItemPublishesChangedWithOrigin(t *testing.T) {
	pool := testPool(t)
	svc, n := newNotifyingService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	listID := createEmptyList(t, pool, planID)

	ctx := events.ContextWithOrigin(context.Background(), "tab-1")
	if _, err := svc.AddManualItem(ctx, userID, listID, "milk", 1, ""); err != nil {
		t.Fatalf("AddManualItem: %v", err)
	}
	assertOneEvent(t, n, events.TypeGroceryListChanged, planID, householdOf(t, pool, userID), "tab-1")
}

func TestPublish_SetItemCheckedAndRemoveItemPublishChanged(t *testing.T) {
	pool := testPool(t)
	svc, n := newNotifyingService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	listID := createEmptyList(t, pool, planID)
	item, err := svc.AddManualItem(context.Background(), userID, listID, "milk", 1, "")
	if err != nil {
		t.Fatalf("setup AddManualItem: %v", err)
	}
	household := householdOf(t, pool, userID)
	ctx := events.ContextWithOrigin(context.Background(), "tab-2")

	n.reset()
	if _, err := svc.SetItemChecked(ctx, userID, item.ID, true); err != nil {
		t.Fatalf("SetItemChecked: %v", err)
	}
	assertOneEvent(t, n, events.TypeGroceryListChanged, planID, household, "tab-2")

	n.reset()
	if err := svc.RemoveItem(ctx, userID, item.ID); err != nil {
		t.Fatalf("RemoveItem: %v", err)
	}
	assertOneEvent(t, n, events.TypeGroceryListChanged, planID, household, "tab-2")
}

func TestPublish_ApprovePublishesChanged(t *testing.T) {
	pool := testPool(t)
	svc, n := newNotifyingService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	listID := createEmptyList(t, pool, planID)

	if _, err := svc.Approve(context.Background(), userID, listID); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	assertOneEvent(t, n, events.TypeGroceryListChanged, planID, householdOf(t, pool, userID), "")
}

func TestPublish_DeleteListPublishesDeletedWithThePlanIdItResolvedBeforeDeleting(t *testing.T) {
	pool := testPool(t)
	svc, n := newNotifyingService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	listID := createEmptyList(t, pool, planID)

	if err := svc.DeleteList(context.Background(), userID, listID); err != nil {
		t.Fatalf("DeleteList: %v", err)
	}
	assertOneEvent(t, n, events.TypeGroceryListDeleted, planID, householdOf(t, pool, userID), "")
}

func TestPublish_GeneratePublishesChanged(t *testing.T) {
	pool := testPool(t)
	svc, n := newNotifyingService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	flour := createTestIngredient(t, pool, "flour "+uuid.New().String())
	recipe := createTestRecipeWithIngredient(t, pool, userID, flour, cupID, 2)
	addPlanSlot(t, pool, planID, recipe, 0, "breakfast", 1)

	ctx := events.ContextWithOrigin(context.Background(), "tab-3")
	if _, err := svc.Generate(ctx, userID, planID); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	assertOneEvent(t, n, events.TypeGroceryListChanged, planID, householdOf(t, pool, userID), "tab-3")
}

func TestPublish_ResolveAmbiguityPublishesChanged(t *testing.T) {
	pool := testPool(t)
	svc, n := newNotifyingService(pool)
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
		t.Fatalf("setup Generate: %v", err)
	}
	pairs, err := svc.ListAmbiguities(context.Background(), userID, list.ID)
	if err != nil || len(pairs) != 1 {
		t.Fatalf("setup ListAmbiguities = %+v, %v", pairs, err)
	}

	n.reset()
	keep := pairs[0].IngredientA
	if err := svc.ResolveAmbiguity(context.Background(), userID, list.ID, pairs[0].ID, "merge", &keep.ID); err != nil {
		t.Fatalf("ResolveAmbiguity: %v", err)
	}
	assertOneEvent(t, n, events.TypeGroceryListChanged, planID, householdOf(t, pool, userID), "")
}

func TestPublish_ResolveUnitConflictPublishesChanged(t *testing.T) {
	pool := testPool(t)
	svc, n := newNotifyingService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	gramID := ensureUnit(t, pool, "gram", "g", "weight", 1)
	milk := createTestIngredient(t, pool, "milk "+uuid.New().String())
	recipeA := createTestRecipeWithIngredient(t, pool, userID, milk, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, milk, gramID, 50)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("setup Generate: %v", err)
	}

	n.reset()
	if err := svc.ResolveUnitConflict(context.Background(), userID, list.ID, milk, "cup", 240, "cup"); err != nil {
		t.Fatalf("ResolveUnitConflict: %v", err)
	}
	assertOneEvent(t, n, events.TypeGroceryListChanged, planID, householdOf(t, pool, userID), "")
}

func TestPublish_RejectedMutationPublishesNothing(t *testing.T) {
	pool := testPool(t)
	svc, n := newNotifyingService(pool)
	owner := createTestUser(t, pool)
	outsider := createTestUser(t, pool)
	planID := createTestWeek(t, pool, owner)
	listID := createEmptyList(t, pool, planID)

	if _, err := svc.AddManualItem(context.Background(), outsider, listID, "milk", 1, ""); !errors.Is(err, ErrForbidden) {
		t.Fatalf("AddManualItem by outsider = %v, want ErrForbidden", err)
	}
	if got := n.all(); len(got) != 0 {
		t.Errorf("published %+v for a rejected mutation, want nothing", got)
	}
}

func TestPublish_NilNotifierIsANoOp(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool) // no notifier, like every pre-existing test
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	listID := createEmptyList(t, pool, planID)

	if _, err := svc.AddManualItem(context.Background(), userID, listID, "milk", 1, ""); err != nil {
		t.Errorf("AddManualItem with no notifier: %v", err)
	}
}
