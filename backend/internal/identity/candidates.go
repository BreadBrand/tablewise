package identity

import (
	"context"

	"github.com/google/uuid"
)

// judgeSimilarityThreshold matches grocery's similarityThreshold: the same
// pg_trgm cutoff used to flag a pair as possibly-the-same for a person.
const judgeSimilarityThreshold = 0.4

// maxCandidatesPerIngredient caps one judge call's pair count (spec: "at
// most 40 per call"), ordered by closest match first.
const maxCandidatesPerIngredient = 40

type CandidatePair struct {
	OtherID   uuid.UUID
	OtherName string
}

// CandidatesForJudge returns existing ingredients similar enough to
// ingredientName to be worth a judge call, excluding any that already have
// a stored verdict with ingredientID (from rules or an earlier judge run).
func CandidatesForJudge(ctx context.Context, db DB, ingredientID uuid.UUID, ingredientName string) ([]CandidatePair, error) {
	rows, err := db.Query(ctx,
		`SELECT i.id, i.name
		 FROM ingredients i
		 WHERE i.id <> $1
		   AND similarity(i.name, $2) > $3
		   AND NOT EXISTS (
		     SELECT 1 FROM ingredient_pair_verdicts v
		     WHERE (v.ingredient_a_id = LEAST(i.id, $1) AND v.ingredient_b_id = GREATEST(i.id, $1))
		   )
		 ORDER BY similarity(i.name, $2) DESC
		 LIMIT $4`,
		ingredientID, ingredientName, judgeSimilarityThreshold, maxCandidatesPerIngredient,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CandidatePair
	for rows.Next() {
		var c CandidatePair
		if err := rows.Scan(&c.OtherID, &c.OtherName); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

type JudgedVerdict struct {
	AID, BID      uuid.UUID
	Verdict       string // "same", "different", or "unsure"
	Reason        string
	Model         string
	PromptVersion int
}

// RecordJudgeVerdicts writes each verdict with source 'llm'. A pair whose
// stored row is source 'rules' is left alone (rules are deterministic and
// win); an existing 'llm' row is replaced, which is how re-judging with a
// newer prompt version or model works. Returns how many rows it wrote.
func RecordJudgeVerdicts(ctx context.Context, db DB, verdicts []JudgedVerdict) (int64, error) {
	var written int64
	for _, v := range verdicts {
		lo, hi := OrderedPair(v.AID, v.BID)
		tag, err := db.Exec(ctx,
			`INSERT INTO ingredient_pair_verdicts
			   (ingredient_a_id, ingredient_b_id, verdict, source, reason, model, prompt_version)
			 VALUES ($1, $2, $3, 'llm', $4, $5, $6)
			 ON CONFLICT (ingredient_a_id, ingredient_b_id) DO UPDATE
			 SET verdict = EXCLUDED.verdict, source = 'llm', reason = EXCLUDED.reason,
			     model = EXCLUDED.model, prompt_version = EXCLUDED.prompt_version, created_at = now()
			 WHERE ingredient_pair_verdicts.source <> 'rules'`,
			lo, hi, v.Verdict, v.Reason, v.Model, v.PromptVersion,
		)
		if err != nil {
			return written, err
		}
		written += tag.RowsAffected()
	}
	return written, nil
}
