package grocery

import (
	"context"

	"github.com/google/uuid"
)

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
