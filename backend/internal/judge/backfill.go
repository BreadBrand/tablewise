package judge

import (
	"context"
	"log"
	"time"

	"github.com/google/uuid"

	"tablewise/backend/internal/identity"
)

// BackfillResult summarizes one BackfillJudge run.
type BackfillResult struct {
	PairsConsidered int
	VerdictsWritten int64
}

type similarPair struct {
	aID, bID     uuid.UUID
	aName, bName string
}

// BackfillJudge judges every existing pair of ingredients similar enough to
// have been flagged (similarity > 0.4) that has no verdict yet, plus every
// stored llm verdict from an older prompt version. It respects the same
// daily cap as the live pipeline and stops early (returning what it has so
// far, with no error) if the cap is reached -- safe to run again later.
func BackfillJudge(ctx context.Context, db identity.DB, j Judge, tracker *StatusTracker, model string) (BackfillResult, error) {
	rows, err := db.Query(ctx,
		`SELECT a.id, a.name, b.id, b.name
		 FROM ingredients a
		 JOIN ingredients b ON b.id > a.id AND similarity(a.name, b.name) > 0.4
		 LEFT JOIN ingredient_pair_verdicts v ON v.ingredient_a_id = a.id AND v.ingredient_b_id = b.id
		 WHERE v.ingredient_a_id IS NULL
		    OR (v.source = 'llm' AND v.prompt_version < $1)`,
		PromptVersion,
	)
	if err != nil {
		return BackfillResult{}, err
	}
	var pairs []similarPair
	for rows.Next() {
		var p similarPair
		if err := rows.Scan(&p.aID, &p.aName, &p.bID, &p.bName); err != nil {
			rows.Close()
			return BackfillResult{}, err
		}
		pairs = append(pairs, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return BackfillResult{}, err
	}
	rows.Close()

	result := BackfillResult{PairsConsidered: len(pairs)}
	const batchSize = 40
	for start := 0; start < len(pairs); start += batchSize {
		end := start + batchSize
		if end > len(pairs) {
			end = len(pairs)
		}
		batch := pairs[start:end]

		if !tracker.TryReserveCall(time.Now()) {
			log.Printf("judge: daily call cap reached, stopping backfill early (%d/%d pairs considered)", start, len(pairs))
			return result, nil // cap reached; re-run later for the rest
		}

		wire := make([]Pair, len(batch))
		for i, p := range batch {
			wire[i] = Pair{ID: i, A: p.aName, B: p.bName}
		}
		verdicts, err := j.JudgePairs(ctx, wire)
		if err != nil {
			return result, err
		}
		tracker.ReportSuccess()

		toStore := make([]identity.JudgedVerdict, 0, len(verdicts))
		for _, v := range verdicts {
			if v.ID < 0 || v.ID >= len(batch) {
				continue
			}
			p := batch[v.ID]
			toStore = append(toStore, identity.JudgedVerdict{
				AID: p.aID, BID: p.bID, Verdict: v.Verdict, Reason: v.Reason,
				Model: model, PromptVersion: PromptVersion,
			})
		}
		written, err := identity.RecordJudgeVerdicts(ctx, db, toStore)
		if err != nil {
			return result, err
		}
		result.VerdictsWritten += written
	}
	return result, nil
}
