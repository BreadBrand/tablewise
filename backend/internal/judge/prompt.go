package judge

import (
	"encoding/json"
	"math/rand"
	"regexp"
)

// PromptVersion changes whenever promptPreamble's wording changes in a way
// that could change the model's answers -- a backfill re-judges any stored
// llm verdict with an older version.
const PromptVersion = 1

const promptPreamble = `You help decide whether two ingredient lines from recipes should become ONE line on a shared grocery list.

For each pair, ask: would buying a single item at the grocery store satisfy both lines?
Differences in preparation, cut, size or the words around the ingredient (chopped, melted,
divided, "plus more for serving", "as needed") do not matter. Differences in what you
actually buy do.

Give one verdict per pair:
- "same": one purchase satisfies both.
- "different": you would buy two different things.
- "unsure": it depends, or a person should decide (for example a variety that is only
  sometimes interchangeable, or a line that offers alternatives).

How to think (these are not among the pairs below):
- "mozzarella, shredded" and "mozzarella" -> same (only the preparation differs)
- "rice" and "rice vinegar" -> different (two different products)
- "green onions" and "scallions" -> same (two names for one item)
- "coconut oil" and "coconut" -> different (two different products)
- "breadcrumbs" and "panko" -> unsure (often swapped, but two products; a person should decide)

Return ONLY a JSON array with one object per pair, in this form:
{"id": <number>, "verdict": "same" | "different" | "unsure", "reason": "<a few words>"}

Pairs:
`

type wirePair struct {
	ID int    `json:"id"`
	A  string `json:"a"`
	B  string `json:"b"`
}

// buildMessage shuffles pair order and, within each pair, which name is "a"
// and which is "b" (the experiment's blind setup), and renders the full
// prompt. shuffled carries the same IDs as pairs (unordered), so the caller
// can validate a reply's ids against exactly what was asked.
func buildMessage(pairs []Pair, rng *rand.Rand) (message string, shuffled []Pair) {
	shuffled = make([]Pair, len(pairs))
	copy(shuffled, pairs)
	rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })

	wire := make([]wirePair, len(shuffled))
	for i, p := range shuffled {
		a, b := p.A, p.B
		if rng.Intn(2) == 1 {
			a, b = b, a
		}
		wire[i] = wirePair{ID: p.ID, A: a, B: b}
	}

	var lines []byte
	for _, w := range wire {
		line, _ := json.Marshal(w)
		lines = append(lines, line...)
		lines = append(lines, '\n')
	}
	return promptPreamble + string(lines), shuffled
}

type wireVerdict struct {
	ID      int    `json:"id"`
	Verdict string `json:"verdict"`
	Reason  string `json:"reason"`
}

var validVerdicts = map[string]bool{"same": true, "different": true, "unsure": true}

// jsonArrayPattern finds the first top-level JSON array in a reply, since a
// model sometimes wraps the array in a sentence despite instructions not to.
var jsonArrayPattern = regexp.MustCompile(`(?s)\[.*\]`)

// parseReply extracts whatever verdicts in raw are well-formed and asked
// for. Anything else -- malformed JSON, an unrecognized verdict value, an id
// that was not among pairIDs, a missing field, or a repeated id -- is simply
// left out: that pair gets no verdict, which falls back to asking a person.
// This never returns an error; a completely unusable reply just yields nil.
func parseReply(raw string, pairIDs map[int]bool) []Verdict {
	match := jsonArrayPattern.FindString(raw)
	if match == "" {
		return nil
	}
	var wire []wireVerdict
	if err := json.Unmarshal([]byte(match), &wire); err != nil {
		return nil
	}
	seen := map[int]bool{}
	var out []Verdict
	for _, w := range wire {
		if !pairIDs[w.ID] || !validVerdicts[w.Verdict] || seen[w.ID] {
			continue
		}
		seen[w.ID] = true
		out = append(out, Verdict{ID: w.ID, Verdict: w.Verdict, Reason: w.Reason})
	}
	return out
}
