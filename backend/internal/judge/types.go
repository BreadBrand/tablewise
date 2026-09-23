// Package judge asks an LLM whether two ingredient names would be
// satisfied by one grocery purchase, for the pairs the deterministic rules
// (internal/identity) can't settle. See
// docs/superpowers/specs/2026-09-21-ingredient-identity-judge-design.md.
package judge

import "context"

// Pair is one question for the judge: do names A and B need one purchase or two?
type Pair struct {
	ID   int
	A, B string
}

// Verdict is the judge's answer to one Pair, by its ID.
type Verdict struct {
	ID      int
	Verdict string // "same", "different", or "unsure"
	Reason  string
}

// Judge is satisfied by the real Anthropic-backed client and by a fake in tests.
type Judge interface {
	JudgePairs(ctx context.Context, pairs []Pair) ([]Verdict, error)
}
