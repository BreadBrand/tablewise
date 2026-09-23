package identity

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestCandidatesForJudge_FindsSimilarUnjudgedIngredients(t *testing.T) {
	tx := txForTest(t)
	ctx := context.Background()
	u := uuid.New().String()
	salt := newIngredient(t, tx, "idt-cand-"+u+" salt")
	kosher := newIngredient(t, tx, "idt-cand-"+u+" kosher salt")
	// Deliberately does NOT share the "idt-cand-"+u prefix with salt/kosher: a
	// shared random-UUID prefix would itself dominate trigram similarity and
	// make this ingredient look spuriously similar regardless of the words
	// that actually distinguish it.
	unrelated := newIngredient(t, tx, "idt-unrelated-"+uuid.New().String()+" flour")
	_ = unrelated

	cands, err := CandidatesForJudge(ctx, tx, salt, "idt-cand-"+u+" salt")
	if err != nil {
		t.Fatalf("CandidatesForJudge: %v", err)
	}
	found := false
	for _, c := range cands {
		if c.OtherID == kosher {
			found = true
		}
		if c.OtherID == unrelated {
			t.Errorf("unrelated ingredient %q returned as a candidate", c.OtherName)
		}
	}
	if !found {
		t.Error("similar ingredient (kosher salt) not returned as a candidate")
	}
}

func TestCandidatesForJudge_SkipsAlreadyVerdictedPairs(t *testing.T) {
	tx := txForTest(t)
	ctx := context.Background()
	u := uuid.New().String()
	salt := newIngredient(t, tx, "idt-cand2-"+u+" salt")
	kosher := newIngredient(t, tx, "idt-cand2-"+u+" kosher salt")
	if _, err := RecordJudgeVerdicts(ctx, tx, []JudgedVerdict{
		{AID: salt, BID: kosher, Verdict: "unsure", Reason: "table vs kosher", Model: "test-model", PromptVersion: 1},
	}); err != nil {
		t.Fatalf("seeding a verdict: %v", err)
	}

	cands, err := CandidatesForJudge(ctx, tx, salt, "idt-cand2-"+u+" salt")
	if err != nil {
		t.Fatalf("CandidatesForJudge: %v", err)
	}
	for _, c := range cands {
		if c.OtherID == kosher {
			t.Error("a pair that already has a verdict was returned as a candidate")
		}
	}
}

func TestRecordJudgeVerdicts_NeverOverwritesARulesRow(t *testing.T) {
	tx := txForTest(t)
	ctx := context.Background()
	u := uuid.New().String()
	minced := newIngredient(t, tx, "idt-rv-"+u+" cloves, minced")
	roasted := newIngredient(t, tx, "idt-rv-"+u+" cloves, roasted")
	if _, err := RecordRulesVerdicts(ctx, tx, roasted, "idt-rv-"+u+" cloves, roasted"); err != nil {
		t.Fatalf("seeding a rules verdict: %v", err)
	}
	if v, src, ok := verdictBetween(t, tx, minced, roasted); !ok || v != "same" || src != "rules" {
		t.Fatalf("setup: verdict = %q/%q found=%v, want same/rules", v, src, ok)
	}

	if _, err := RecordJudgeVerdicts(ctx, tx, []JudgedVerdict{
		{AID: minced, BID: roasted, Verdict: "different", Reason: "wrong on purpose", Model: "test-model", PromptVersion: 1},
	}); err != nil {
		t.Fatalf("RecordJudgeVerdicts: %v", err)
	}
	if v, src, ok := verdictBetween(t, tx, minced, roasted); !ok || v != "same" || src != "rules" {
		t.Errorf("verdict = %q/%q found=%v, want the rules row unchanged (same/rules)", v, src, ok)
	}
}

func TestRecordJudgeVerdicts_ReplacesAnOlderLlmRow(t *testing.T) {
	tx := txForTest(t)
	ctx := context.Background()
	u := uuid.New().String()
	a := newIngredient(t, tx, "idt-rv2-"+u+" salt")
	b := newIngredient(t, tx, "idt-rv2-"+u+" kosher salt")
	if _, err := RecordJudgeVerdicts(ctx, tx, []JudgedVerdict{
		{AID: a, BID: b, Verdict: "unsure", Reason: "v1 reason", Model: "test-model", PromptVersion: 1},
	}); err != nil {
		t.Fatalf("first RecordJudgeVerdicts: %v", err)
	}
	if _, err := RecordJudgeVerdicts(ctx, tx, []JudgedVerdict{
		{AID: a, BID: b, Verdict: "same", Reason: "v2 reason", Model: "test-model-2", PromptVersion: 2},
	}); err != nil {
		t.Fatalf("second RecordJudgeVerdicts: %v", err)
	}
	v, src, ok := verdictBetween(t, tx, a, b)
	if !ok || v != "same" || src != "llm" {
		t.Errorf("verdict = %q/%q found=%v, want the newer llm verdict (same/llm)", v, src, ok)
	}
}
