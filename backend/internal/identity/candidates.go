package identity

import (
	"context"

	"github.com/google/uuid"
)

const judgeSimilarityThreshold = 0.4

const maxCandidatesPerIngredient = 40

type CandidatePair struct {
	OtherID   uuid.UUID
	OtherName string
}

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
	Verdict       string
	Reason        string
	Model         string
	PromptVersion int
}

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
