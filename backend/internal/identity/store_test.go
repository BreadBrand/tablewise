package identity

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestRecordRulesVerdicts_WritesSameOnlyForNamesWithTheSameKey(t *testing.T) {
	tx := txForTest(t)
	ctx := context.Background()
	u := uuid.New().String()
	minced := newIngredient(t, tx, "idt-"+u+" cloves, minced")
	roasted := newIngredient(t, tx, "idt-"+u+" cloves, roasted")
	other := newIngredient(t, tx, "idt-other-"+u)
	added := newIngredient(t, tx, "idt-"+u+" cloves, sliced")

	written, err := RecordRulesVerdicts(ctx, tx, added, "idt-"+u+" cloves, sliced")
	if err != nil {
		t.Fatalf("RecordRulesVerdicts: %v", err)
	}
	if written != 2 {
		t.Errorf("written = %d, want 2 (minced and roasted)", written)
	}
	for _, sibling := range []uuid.UUID{minced, roasted} {
		if v, src, ok := verdictBetween(t, tx, added, sibling); !ok || v != "same" || src != "rules" {
			t.Errorf("verdict with a sibling = %q/%q found=%v, want same/rules", v, src, ok)
		}
	}
	if _, _, ok := verdictBetween(t, tx, added, other); ok {
		t.Error("a verdict was written for an unrelated ingredient")
	}
}

func TestRecordRulesVerdicts_IsRepeatable(t *testing.T) {
	tx := txForTest(t)
	ctx := context.Background()
	u := uuid.New().String()
	newIngredient(t, tx, "idt-"+u+" cloves, minced")
	added := newIngredient(t, tx, "idt-"+u+" cloves, roasted")

	if _, err := RecordRulesVerdicts(ctx, tx, added, "idt-"+u+" cloves, roasted"); err != nil {
		t.Fatalf("first: %v", err)
	}
	written, err := RecordRulesVerdicts(ctx, tx, added, "idt-"+u+" cloves, roasted")
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if written != 0 {
		t.Errorf("second run wrote %d rows, want 0", written)
	}
}

func TestRecordRulesVerdicts_ReplacesAModelVerdict(t *testing.T) {
	tx := txForTest(t)
	ctx := context.Background()
	u := uuid.New().String()
	a := newIngredient(t, tx, "idt-"+u+" cloves, minced")
	b := newIngredient(t, tx, "idt-"+u+" cloves, roasted")
	lo, hi := OrderedPair(a, b)
	if _, err := tx.Exec(ctx,
		`INSERT INTO ingredient_pair_verdicts (ingredient_a_id, ingredient_b_id, verdict, source) VALUES ($1, $2, 'unsure', 'llm')`, lo, hi,
	); err != nil {
		t.Fatalf("seeding llm verdict: %v", err)
	}

	if _, err := RecordRulesVerdicts(ctx, tx, b, "idt-"+u+" cloves, roasted"); err != nil {
		t.Fatalf("RecordRulesVerdicts: %v", err)
	}
	if v, src, _ := verdictBetween(t, tx, a, b); v != "same" || src != "rules" {
		t.Errorf("after rules: %q/%q, want same/rules (rules replace a model verdict)", v, src)
	}
}

func TestRecordRulesVerdicts_DoesNothingForAnEmptyKey(t *testing.T) {
	tx := txForTest(t)
	id := newIngredient(t, tx, "   ")
	written, err := RecordRulesVerdicts(context.Background(), tx, id, "   ")
	if err != nil || written != 0 {
		t.Errorf("written = %d err = %v, want 0 and no error", written, err)
	}
}

func TestBackfillRules_WritesEveryPairInAGroupAndIsRepeatable(t *testing.T) {
	tx := txForTest(t)
	ctx := context.Background()
	u := uuid.New().String()
	a := newIngredient(t, tx, "idb-"+u+" cloves, minced")
	b := newIngredient(t, tx, "idb-"+u+" cloves, roasted")
	c := newIngredient(t, tx, "idb-"+u+" cloves, sliced")
	lone := newIngredient(t, tx, "idb-lone-"+u)

	first, err := BackfillRules(ctx, tx)
	if err != nil {
		t.Fatalf("BackfillRules: %v", err)
	}
	if first.Groups < 1 || first.Verdicts < 3 {
		t.Errorf("result = %+v, want at least the 1 group and 3 pairs made here", first)
	}
	for _, pair := range [][2]uuid.UUID{{a, b}, {a, c}, {b, c}} {
		if v, src, ok := verdictBetween(t, tx, pair[0], pair[1]); !ok || v != "same" || src != "rules" {
			t.Errorf("group pair verdict = %q/%q found=%v, want same/rules", v, src, ok)
		}
	}
	if _, _, ok := verdictBetween(t, tx, a, lone); ok {
		t.Error("a verdict was written for an ingredient outside the group")
	}

	second, err := BackfillRules(ctx, tx)
	if err != nil {
		t.Fatalf("second BackfillRules: %v", err)
	}
	if second.Verdicts != 0 {
		t.Errorf("second run wrote %d rows, want 0", second.Verdicts)
	}
}
