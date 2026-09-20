package grocery

import (
	"context"

	"github.com/google/uuid"
)

// applyStaleness compares the plan as it is now with the plan the list was last
// generated for, and sets list.Stale and list.AutoRegenerate.
//
// AutoRegenerate is deliberately narrow: the list is stale, it was generated
// while the plan needed nothing (its stored hash is emptyPlanFingerprint), and
// it is not approved. Then there are no plan-derived items to resurrect and no
// approval to revert, so regenerating cannot undo anything the user did. It
// keys on the stored hash rather than on "the list has no plan items", because
// the latter cannot tell "nothing planned yet" from "the user removed every
// plan item on purpose".
//
// A list created before plan_hash existed has none stored. Adopt the current
// fingerprint and report it fresh; treating NULL as stale would put a banner on
// every existing list at deploy. This is the only write a GET performs, and it
// publishes no event.
func (s *Service) applyStaleness(ctx context.Context, planID uuid.UUID, list *List) error {
	var stored *string
	if err := s.pool.QueryRow(ctx, `SELECT plan_hash FROM grocery_lists WHERE id = $1`, list.ID).Scan(&stored); err != nil {
		return err
	}
	rawLines, err := fetchRawLines(ctx, s.pool, planID)
	if err != nil {
		return err
	}
	current := planFingerprint(rawLines)

	if stored == nil {
		_, err := s.pool.Exec(ctx,
			`UPDATE grocery_lists SET plan_hash = $1 WHERE id = $2 AND plan_hash IS NULL`,
			current, list.ID,
		)
		return err
	}

	list.Stale = *stored != current
	list.AutoRegenerate = list.Stale && *stored == emptyPlanFingerprint && list.Status != "approved"
	return nil
}
