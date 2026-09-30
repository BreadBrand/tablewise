package judge

import (
	"math/rand"
	"testing"
)

func TestBuildMessage_ContainsEveryPairAndTheJSONSchema(t *testing.T) {
	pairs := []Pair{{ID: 1, A: "salt", B: "kosher salt"}, {ID: 2, A: "flour", B: "bread flour"}}
	msg, shuffled := buildMessage(pairs, rand.New(rand.NewSource(1)))

	if len(shuffled) != 2 {
		t.Fatalf("shuffled has %d pairs, want 2", len(shuffled))
	}
	seen := map[int]bool{}
	for _, p := range shuffled {
		seen[p.ID] = true
	}
	if !seen[1] || !seen[2] {
		t.Errorf("shuffled pairs = %+v, want both original ids present", shuffled)
	}
	for _, want := range []string{"salt", "kosher salt", "flour", "bread flour", `"id"`, `"verdict"`} {
		if !contains(msg, want) {
			t.Errorf("message does not contain %q", want)
		}
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (func() bool {
		for i := 0; i+len(substr) <= len(s); i++ {
			if s[i:i+len(substr)] == substr {
				return true
			}
		}
		return false
	})()
}

func TestParseReply_HappyPath(t *testing.T) {
	raw := `[{"id": 1, "verdict": "same", "reason": "only prep differs"}, {"id": 2, "verdict": "unsure", "reason": "often swapped"}]`
	got := parseReply(raw, map[int]bool{1: true, 2: true})
	if len(got) != 2 {
		t.Fatalf("got %d verdicts, want 2", len(got))
	}
	if got[0].Verdict != "same" || got[1].Verdict != "unsure" {
		t.Errorf("got %+v", got)
	}
}

func TestParseReply_DropsWhatDoesNotFit(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"not json", "not json at all"},
		{"unknown verdict value", `[{"id": 1, "verdict": "maybe", "reason": "x"}]`},
		{"id not among the pairs asked about", `[{"id": 99, "verdict": "same", "reason": "x"}]`},
		{"missing verdict field", `[{"id": 1, "reason": "x"}]`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := parseReply(c.raw, map[int]bool{1: true})
			if len(got) != 0 {
				t.Errorf("parseReply(%q) = %+v, want no verdicts", c.raw, got)
			}
		})
	}
}

func TestParseReply_ExtractsTheArrayFromSurroundingProse(t *testing.T) {
	raw := "Here you go:\n" + `[{"id": 1, "verdict": "same", "reason": "x"}]` + "\nHope that helps!"
	got := parseReply(raw, map[int]bool{1: true})
	if len(got) != 1 || got[0].ID != 1 || got[0].Verdict != "same" || got[0].Reason != "x" {
		t.Errorf("parseReply = %+v, want the single verdict inside the prose", got)
	}
}

func TestParseReply_ExtractsTheArrayFromACodeFence(t *testing.T) {
	raw := "```json\n" + `[{"id": 1, "verdict": "different", "reason": "x"}]` + "\n```"
	got := parseReply(raw, map[int]bool{1: true})
	if len(got) != 1 || got[0].Verdict != "different" {
		t.Errorf("parseReply = %+v, want the verdict inside the fence", got)
	}
}

func TestParseReply_DuplicateIDKeepsTheFirstVerdictOnly(t *testing.T) {
	raw := `[{"id": 1, "verdict": "same", "reason": "a"}, {"id": 1, "verdict": "different", "reason": "b"}]`
	got := parseReply(raw, map[int]bool{1: true})
	if len(got) != 1 || got[0].Verdict != "same" || got[0].Reason != "a" {
		t.Errorf("parseReply = %+v, want exactly the first verdict for the duplicated id", got)
	}
}
