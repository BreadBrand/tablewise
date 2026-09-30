package judge

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"

	"tablewise/backend/internal/identity"
)

// ListReapplier is satisfied by *grocery.Service. judge never imports
// grocery (that would be a needless coupling for a background worker); the
// interface is defined on the consuming side, matched structurally.
type ListReapplier interface {
	ReapplyVerdictsForIngredients(ctx context.Context, ingredientIDs []uuid.UUID) error
}

// Pipeline is the in-process, one-worker queue described in the spec's
// "Producing verdicts (background)": a small buffered channel, no
// persistence -- if the process restarts mid-job, the pair simply falls
// back to asking a person. There is no automatic re-queue when a list is
// built; an operator re-runs the `-backfill-identity` command to judge any
// pairs a dropped job, a restart, a 401 pause or a daily cap left unjudged
// (grocery.ReapplyVerdictsForIngredients only pushes an already-stored
// verdict onto a list; it never causes one to be produced).
type Pipeline struct {
	db        identity.DB
	judge     Judge
	tracker   *StatusTracker
	model     string
	reapplier ListReapplier
	queue     chan []uuid.UUID
}

func NewPipeline(db identity.DB, j Judge, tracker *StatusTracker, model string, reapplier ListReapplier) *Pipeline {
	return &Pipeline{
		db: db, judge: j, tracker: tracker, model: model, reapplier: reapplier,
		queue: make(chan []uuid.UUID, 256),
	}
}

// Enqueue is non-blocking: a full queue drops the batch and logs it rather
// than stalling the recipe-save request path that calls it. In practice the
// queue only fills under a very large batch import with no worker running.
func (p *Pipeline) Enqueue(ingredientIDs []uuid.UUID) {
	if len(ingredientIDs) == 0 {
		return
	}
	select {
	case p.queue <- ingredientIDs:
	default:
		log.Printf("judge: pipeline queue full, dropping a batch of %d ingredient(s)", len(ingredientIDs))
	}
}

// Start launches the single worker goroutine and returns immediately. The
// worker exits when ctx is cancelled; the returned channel is closed once it
// has, so callers can wait for in-flight work to finish.
func (p *Pipeline) Start(ctx context.Context) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-ctx.Done():
				return
			case batch := <-p.queue:
				for _, id := range batch {
					if err := p.judgeOne(ctx, id); err != nil {
						log.Printf("judge: judging ingredient %v: %v", id, err)
					}
				}
			}
		}
	}()
	return done
}

// ingredientName looks up a single ingredient's current name. identity.DB
// only exposes Query/Exec (both pgx.Tx and *pgxpool.Pool satisfy it), so a
// single-row lookup goes through Query rather than QueryRow.
func ingredientName(ctx context.Context, db identity.DB, ingredientID uuid.UUID) (string, error) {
	rows, err := db.Query(ctx, `SELECT name FROM ingredients WHERE id = $1`, ingredientID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return "", err
		}
		return "", fmt.Errorf("judge: ingredient %v not found", ingredientID)
	}
	var name string
	if err := rows.Scan(&name); err != nil {
		return "", err
	}
	return name, rows.Err()
}

// judgeOne is the per-ingredient unit of work: find unjudged similar
// candidates, ask the judge (respecting the daily cap), store what comes
// back, and reapply to any list already holding the pair.
func (p *Pipeline) judgeOne(ctx context.Context, ingredientID uuid.UUID) error {
	name, err := ingredientName(ctx, p.db, ingredientID)
	if err != nil {
		return err
	}

	candidates, err := identity.CandidatesForJudge(ctx, p.db, ingredientID, name)
	if err != nil {
		return err
	}
	if len(candidates) == 0 {
		return nil
	}
	if !p.tracker.TryReserveCall(time.Now()) {
		log.Printf("judge: daily call cap reached, skipping %q", name)
		return nil // paused or capped for the day; the pair stays unjudged, a person is asked
	}

	pairs := make([]Pair, len(candidates))
	byID := make(map[int]identity.CandidatePair, len(candidates))
	for i, c := range candidates {
		pairs[i] = Pair{ID: i, A: name, B: c.OtherName}
		byID[i] = c
	}

	verdicts, err := p.judge.JudgePairs(ctx, pairs)
	if err != nil {
		if errors.Is(err, ErrUnauthorized) {
			p.tracker.ReportUnauthorized(time.Now())
		}
		return err
	}
	p.tracker.ReportSuccess()
	if len(verdicts) == 0 {
		return nil
	}

	toStore := make([]identity.JudgedVerdict, 0, len(verdicts))
	affected := make([]uuid.UUID, 0, len(verdicts)+1)
	affected = append(affected, ingredientID)
	for _, v := range verdicts {
		c, ok := byID[v.ID]
		if !ok {
			continue
		}
		toStore = append(toStore, identity.JudgedVerdict{
			AID: ingredientID, BID: c.OtherID, Verdict: v.Verdict, Reason: v.Reason,
			Model: p.model, PromptVersion: PromptVersion,
		})
		affected = append(affected, c.OtherID)
	}
	if _, err := identity.RecordJudgeVerdicts(ctx, p.db, toStore); err != nil {
		return err
	}

	log.Printf("judge: batch of %d pair(s) for %q: %d verdict(s) stored", len(pairs), name, len(toStore))
	return p.reapplier.ReapplyVerdictsForIngredients(ctx, affected)
}
