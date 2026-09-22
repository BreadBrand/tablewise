package grocery

import (
	"bytes"
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type idPair struct{ lo, hi uuid.UUID }

func pairOf(a, b uuid.UUID) idPair {
	lo, hi := sortIDs(a, b)
	return idPair{lo, hi}
}

type verdictEdge struct {
	a, b   uuid.UUID
	source string
}

// listIngredients returns the ingredient of every plan-derived (non-manual) item on the list.
func listIngredients(ctx context.Context, tx queryer, listID uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := tx.Query(ctx,
		`SELECT DISTINCT gli.ingredient_id, i.name
		 FROM grocery_list_items gli JOIN ingredients i ON i.id = gli.ingredient_id
		 WHERE gli.grocery_list_id = $1 AND gli.is_manual = false`,
		listID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := map[uuid.UUID]string{}
	for rows.Next() {
		var id uuid.UUID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		names[id] = name
	}
	return names, rows.Err()
}

// loadVerdicts returns the "same" edges and the pairs that must stay apart, among the given ingredients.
func loadVerdicts(ctx context.Context, tx queryer, ids []uuid.UUID) (same []verdictEdge, apart map[idPair]bool, err error) {
	apart = map[idPair]bool{}
	rows, err := tx.Query(ctx,
		`SELECT ingredient_a_id, ingredient_b_id, verdict, source FROM ingredient_pair_verdicts
		 WHERE ingredient_a_id = ANY($1) AND ingredient_b_id = ANY($1)`,
		ids,
	)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a, b uuid.UUID
		var verdict, source string
		if err := rows.Scan(&a, &b, &verdict, &source); err != nil {
			return nil, nil, err
		}
		switch verdict {
		case "same":
			same = append(same, verdictEdge{a, b, source})
		case "different":
			apart[pairOf(a, b)] = true
		}
	}
	return same, apart, rows.Err()
}

// loadPersonSeparates returns the pairs this person has said to keep separate, and also adds them
// to apart, since a group containing one cannot be merged as a whole.
func loadPersonSeparates(ctx context.Context, tx queryer, userID uuid.UUID, ids []uuid.UUID, apart map[idPair]bool) (map[idPair]bool, error) {
	separates := map[idPair]bool{}
	rows, err := tx.Query(ctx,
		`SELECT ingredient_a_id, ingredient_b_id FROM ingredient_merge_decisions
		 WHERE user_id = $1 AND decision = 'separate' AND ingredient_a_id = ANY($2) AND ingredient_b_id = ANY($2)`,
		userID, ids,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a, b uuid.UUID
		if err := rows.Scan(&a, &b); err != nil {
			return nil, err
		}
		separates[pairOf(a, b)] = true
		apart[pairOf(a, b)] = true
	}
	return separates, rows.Err()
}

// shorterName reports whether ingredient a's name should win over b's: fewer words, then fewer
// characters, then the lower id, so the choice is stable.
func shorterName(names map[uuid.UUID]string, a, b uuid.UUID) bool {
	wa, wb := len(strings.Fields(names[a])), len(strings.Fields(names[b]))
	if wa != wb {
		return wa < wb
	}
	if len(names[a]) != len(names[b]) {
		return len(names[a]) < len(names[b])
	}
	return bytes.Compare(a[:], b[:]) < 0
}

// applyVerdictMerges combines the ingredients on the list that stored "same" verdicts connect, as
// whole groups, and records what it combined. It runs after a person's own merge decisions have been
// applied. A person's "keep separate" beats a verdict, and a group that contains a pair that must stay
// apart (a person's keep-separate or a "different" verdict) is left alone for a person to decide.
func applyVerdictMerges(ctx context.Context, tx queryer, userID, listID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `DELETE FROM grocery_list_auto_merges WHERE grocery_list_id = $1`, listID); err != nil {
		return err
	}

	names, err := listIngredients(ctx, tx, listID)
	if err != nil || len(names) < 2 {
		return err
	}
	ids := make([]uuid.UUID, 0, len(names))
	for id := range names {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return bytes.Compare(ids[i][:], ids[j][:]) < 0 })

	same, apart, err := loadVerdicts(ctx, tx, ids)
	if err != nil {
		return err
	}
	separates, err := loadPersonSeparates(ctx, tx, userID, ids, apart)
	if err != nil {
		return err
	}

	// Union-find over the "same" edges a person has not vetoed.
	parent := map[uuid.UUID]uuid.UUID{}
	var find func(uuid.UUID) uuid.UUID
	find = func(x uuid.UUID) uuid.UUID {
		p, ok := parent[x]
		if !ok {
			parent[x] = x
			return x
		}
		if p == x {
			return x
		}
		parent[x] = find(p)
		return parent[x]
	}
	var used []verdictEdge
	for _, e := range same {
		if separates[pairOf(e.a, e.b)] {
			continue
		}
		used = append(used, e)
		if ra, rb := find(e.a), find(e.b); ra != rb {
			parent[ra] = rb
		}
	}

	groups := map[uuid.UUID][]uuid.UUID{}
	for _, id := range ids {
		if _, ok := parent[id]; ok {
			groups[find(id)] = append(groups[find(id)], id)
		}
	}
	nonRules := map[uuid.UUID]bool{}
	for _, e := range used {
		if e.source != "rules" {
			nonRules[find(e.a)] = true
		}
	}

	roots := make([]uuid.UUID, 0, len(groups))
	for root := range groups {
		roots = append(roots, root)
	}
	sort.Slice(roots, func(i, j int) bool { return bytes.Compare(roots[i][:], roots[j][:]) < 0 })

	for _, root := range roots {
		members := groups[root]
		if len(members) < 2 {
			continue
		}
		conflict := false
		for i := 0; i < len(members) && !conflict; i++ {
			for j := i + 1; j < len(members); j++ {
				if apart[pairOf(members[i], members[j])] {
					conflict = true
					break
				}
			}
		}
		if conflict {
			continue
		}

		keep := members[0]
		for _, m := range members[1:] {
			if shorterName(names, m, keep) {
				keep = m
			}
		}
		if err := mergeItemsForIngredients(ctx, tx, listID, members, keep); err != nil {
			return err
		}
		source := "rules"
		if nonRules[root] {
			source = "llm"
		}
		for _, m := range members {
			if m == keep {
				continue
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO grocery_list_auto_merges (grocery_list_id, folded_ingredient_id, kept_ingredient_id, source) VALUES ($1, $2, $3, $4)`,
				listID, m, keep, source,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

// UndoAutoMerge splits an automatic merge. It records "keep separate" for the folded and kept
// ingredients for every current member of the caller's household (a person's decisions are stored
// per user, so recording it only for the caller would let a partner's next regeneration merge the
// pair again), then regenerates the list. It does not cover a member who joins later.
func (s *Service) UndoAutoMerge(ctx context.Context, userID, listID, foldedIngredientID uuid.UUID) (List, error) {
	if err := checkListOwnership(ctx, s.pool, userID, listID); err != nil {
		return List{}, err
	}
	var keptID uuid.UUID
	err := s.pool.QueryRow(ctx,
		`SELECT kept_ingredient_id FROM grocery_list_auto_merges WHERE grocery_list_id = $1 AND folded_ingredient_id = $2`,
		listID, foldedIngredientID,
	).Scan(&keptID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return List{}, ErrNotFound
		}
		return List{}, err
	}

	lo, hi := sortIDs(foldedIngredientID, keptID)
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO ingredient_merge_decisions (user_id, ingredient_a_id, ingredient_b_id, decision, keep_ingredient_id)
		 SELECT hm.user_id, $2, $3, 'separate', NULL
		 FROM household_members hm
		 WHERE hm.household_id = (SELECT household_id FROM household_members WHERE user_id = $1)
		 ON CONFLICT (user_id, ingredient_a_id, ingredient_b_id)
		 DO UPDATE SET decision = 'separate', keep_ingredient_id = NULL`,
		userID, lo, hi,
	); err != nil {
		return List{}, err
	}

	planID, _, err := listTarget(ctx, s.pool, listID)
	if err != nil {
		return List{}, err
	}
	return s.Generate(ctx, userID, planID)
}
