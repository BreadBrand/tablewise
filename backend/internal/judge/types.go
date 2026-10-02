package judge

import "context"

type Pair struct {
	ID   int
	A, B string
}

type Verdict struct {
	ID      int
	Verdict string
	Reason  string
}

type Judge interface {
	JudgePairs(ctx context.Context, pairs []Pair) ([]Verdict, error)
}
