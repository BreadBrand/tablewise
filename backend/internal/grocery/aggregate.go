// Package grocery implements grocery list generation (FR18-FR22): unit
// merging (exact-unit, same-type conversion, and density-based cross-type),
// the FR20 separate-line fallback, regenerate diffing, ambiguity detection
// and resolution, and manual items.
package grocery

import "github.com/google/uuid"

// rawLine is one row of the generation query: a single recipe_ingredients
// line, already joined to its unit and (if any) density.
type rawLine struct {
	IngredientID       uuid.UUID
	IngredientName     string
	Quantity           float64
	ServingsMultiplier float64
	UnitID             uuid.UUID
	UnitName           string
	UnitType           string // "volume" | "weight" | "count"
	ConversionToBase   float64
	DensityGramsPerML  *float64
	// PreferredUnit is the unit a cross-type (volume+weight) merge should
	// target, set by the user via a unit-conflict resolution. Nil means
	// "no preference yet" -- fall back to the weight base unit (grams).
	PreferredUnit *preferredUnit
}

type preferredUnit struct {
	ID               uuid.UUID
	Name             string
	UnitType         string // "volume" | "weight"
	ConversionToBase float64
}

// mergedLine is one aggregated grocery-list line after applying FR19's
// merge rules. LineKey identifies it stably across regenerations (see
// diff.go) since grocery_list_items has no explicit "which merge tier" column.
type mergedLine struct {
	IngredientID   uuid.UUID
	IngredientName string
	Quantity       float64
	UnitID         uuid.UUID
	UnitName       string
	LineKey        lineKey
}

// lineKey identifies one persistent grocery-list line across regenerations:
// an ingredient normally has one line, but FR20 (incompatible units, no
// density) can split it into up to one line per unit_type.
//
// UnitID only matters for unit_type "count" -- left as the zero value for
// volume/weight, where (IngredientID, UnitType) alone is deliberately the
// whole identity, so it stays stable across a preferred-unit change (e.g.
// grams -> cups) and an existing checked-off row gets revised in place
// rather than deleted and recreated. Count units are never converted into
// each other (see aggregateLines), so there can be more than one
// simultaneous count line per ingredient -- e.g. bread as both "slice" and
// "piece" -- and UnitID is what keeps those from colliding into the same
// identity and corrupting each other's row.
type lineKey struct {
	IngredientID uuid.UUID
	UnitType     string
	UnitID       uuid.UUID
}

type unitRef struct {
	ID   uuid.UUID
	Name string
}

type bucket struct {
	unitID           uuid.UUID
	unitName         string
	conversionToBase float64
	qty              float64
}

// aggregateLines applies FR19/FR20: sum exact ingredient+unit matches
// directly (preserving the original unit for a clean display, e.g. "3
// cup"); when the same ingredient appears in different volume or different
// weight units, convert and sum, since those really are the same physical
// quantity under a real conversion ratio -- weight in grams, volume in
// whichever of the recipes' own volume units contributes most (never in the
// base unit, milliliters, which no recipe uses); when it appears in both a
// volume and a weight unit, merge through the ingredient's density if known
// (into the user's preferred unit, else that same volume unit), otherwise
// emit them as separate lines per FR20. Count units never participate in cross-type merging (there's
// no density path for "piece"), and -- unlike volume/weight -- different
// count units are never merged into each other either: two count units
// (e.g. "slice" and "piece") share a unit_type by coincidence, not because
// they're interconvertible, so each stays its own separate line.
func aggregateLines(lines []rawLine, baseUnits map[string]unitRef) []mergedLine {
	type ingredientState struct {
		name          string
		density       *float64
		preferredUnit *preferredUnit
		bucketsByUnit map[uuid.UUID]*bucket
	}

	order := []uuid.UUID{}
	byIngredient := map[uuid.UUID]*ingredientState{}

	for _, l := range lines {
		st, ok := byIngredient[l.IngredientID]
		if !ok {
			st = &ingredientState{name: l.IngredientName, bucketsByUnit: map[uuid.UUID]*bucket{}}
			byIngredient[l.IngredientID] = st
			order = append(order, l.IngredientID)
		}
		if l.DensityGramsPerML != nil {
			st.density = l.DensityGramsPerML
		}
		if l.PreferredUnit != nil {
			st.preferredUnit = l.PreferredUnit
		}

		b, ok := st.bucketsByUnit[l.UnitID]
		if !ok {
			b = &bucket{unitID: l.UnitID, unitName: l.UnitName, conversionToBase: l.ConversionToBase}
			st.bucketsByUnit[l.UnitID] = b
		}
		b.qty += l.Quantity * l.ServingsMultiplier
	}

	// unitType isn't stored on bucket (rawLine has it, but a bucket is
	// keyed by unit, and every raw line for a given unit shares the same
	// type) -- recover it by scanning lines once more, cheaper than
	// threading it through everywhere above.
	unitType := map[uuid.UUID]string{}
	for _, l := range lines {
		unitType[l.UnitID] = l.UnitType
	}

	var result []mergedLine
	for _, ingredientID := range order {
		st := byIngredient[ingredientID]

		byType := map[string][]*bucket{}
		for unitID, b := range st.bucketsByUnit {
			t := unitType[unitID]
			byType[t] = append(byType[t], b)
		}

		// Collapse multiple buckets of the same unit_type into one --
		// legitimate for volume/weight, where every unit of that type really
		// does measure the same physical quantity and conversion_to_base is a
		// real ratio between them. Weight collapses into the base unit
		// (grams). Volume collapses into the volume unit the recipes
		// themselves used the most of (see dominantBucket), because the base
		// unit, milliliters, is not one a cook measures in. Not done for
		// count: two different count units (e.g. "slice" and "piece") only
		// share unit_type by coincidence, not because they're
		// interconvertible -- each stays its own separate line below
		// instead of being forced through an arbitrary shared "base" count
		// unit. A type with exactly one bucket is left as-is either way, so
		// an already-homogeneous ingredient keeps its original unit.
		collapsed := map[string]*bucket{}
		countBuckets := byType["count"]
		for t, buckets := range byType {
			if t == "count" {
				continue
			}
			if len(buckets) == 1 {
				collapsed[t] = buckets[0]
				continue
			}
			total := 0.0
			for _, b := range buckets {
				total += b.qty * b.conversionToBase
			}
			if t == "volume" {
				if dom := dominantBucket(buckets); dom.conversionToBase > 0 {
					collapsed[t] = &bucket{
						unitID: dom.unitID, unitName: dom.unitName,
						conversionToBase: dom.conversionToBase, qty: total / dom.conversionToBase,
					}
					continue
				}
			}
			base := baseUnits[t]
			collapsed[t] = &bucket{unitID: base.ID, unitName: base.Name, conversionToBase: 1, qty: total}
		}

		volume, hasVolume := collapsed["volume"]
		weight, hasWeight := collapsed["weight"]

		if hasVolume && hasWeight && st.density != nil {
			// volume/weight buckets may still be in their original display
			// unit (e.g. "cup") when only one bucket existed for that type
			// -- always re-derive the true base-unit amount here rather
			// than assuming bucket.qty is already in ml/g.
			volumeInML := volume.qty * volume.conversionToBase
			weightInGrams := weight.qty * weight.conversionToBase
			totalGrams := weightInGrams + volumeInML*(*st.density)

			// Target the ingredient's preferred unit if one has been set
			// (via a unit-conflict resolution); otherwise default to volume,
			// since a home cook's usual units are cups/tbsp, not grams --
			// most seeded ingredients
			// have a density but no preferred_unit_id, so this default is
			// what nearly every mixed-unit ingredient hits until a user
			// explicitly picks grams. The unit is the volume unit the
			// recipes already used (volume.unitID -- the only one, or the
			// dominant one after the collapse above), not the base unit:
			// "1 teaspoon", not "4.93 milliliters".
			var targetID uuid.UUID
			var targetName, targetType string
			var targetQty float64
			if pu := st.preferredUnit; pu != nil {
				targetID, targetName, targetType = pu.ID, pu.Name, pu.UnitType
				if pu.UnitType == "volume" {
					totalML := totalGrams / *st.density
					targetQty = totalML / pu.ConversionToBase
				} else {
					targetQty = totalGrams / pu.ConversionToBase
				}
			} else if volume.conversionToBase > 0 {
				targetID, targetName, targetType = volume.unitID, volume.unitName, "volume"
				targetQty = totalGrams / *st.density / volume.conversionToBase
			} else {
				volumeBase := baseUnits["volume"]
				targetID, targetName, targetType = volumeBase.ID, volumeBase.Name, "volume"
				targetQty = totalGrams / *st.density
			}

			result = append(result, mergedLine{
				IngredientID: ingredientID, IngredientName: st.name,
				Quantity: targetQty, UnitID: targetID, UnitName: targetName,
				LineKey: lineKey{IngredientID: ingredientID, UnitType: targetType},
			})
		} else {
			if hasVolume {
				result = append(result, mergedLine{
					IngredientID: ingredientID, IngredientName: st.name,
					Quantity: volume.qty, UnitID: volume.unitID, UnitName: volume.unitName,
					LineKey: lineKey{IngredientID: ingredientID, UnitType: "volume"},
				})
			}
			if hasWeight {
				result = append(result, mergedLine{
					IngredientID: ingredientID, IngredientName: st.name,
					Quantity: weight.qty, UnitID: weight.unitID, UnitName: weight.unitName,
					LineKey: lineKey{IngredientID: ingredientID, UnitType: "weight"},
				})
			}
		}
		// Each distinct count unit is its own line -- see the collapsing
		// comment above for why count buckets are never merged together.
		for _, b := range countBuckets {
			result = append(result, mergedLine{
				IngredientID: ingredientID, IngredientName: st.name,
				Quantity: b.qty, UnitID: b.unitID, UnitName: b.unitName,
				LineKey: lineKey{IngredientID: ingredientID, UnitType: "count", UnitID: b.unitID},
			})
		}
	}

	return result
}

// dominantBucket picks the unit a merged volume line is shown in: the bucket
// that contributes the most volume, measured in base units (5 tsp is a bigger
// number than 1 cup but far less volume). The choice has to be a total order,
// because buckets come from a map and a regenerate must not flip a list line
// between units by chance: on equal contribution the larger unit wins, then
// the lower unit id.
func dominantBucket(buckets []*bucket) *bucket {
	best := buckets[0]
	for _, b := range buckets[1:] {
		bContribution, bestContribution := b.qty*b.conversionToBase, best.qty*best.conversionToBase
		switch {
		case bContribution != bestContribution:
			if bContribution > bestContribution {
				best = b
			}
		case b.conversionToBase != best.conversionToBase:
			if b.conversionToBase > best.conversionToBase {
				best = b
			}
		case b.unitID.String() < best.unitID.String():
			best = b
		}
	}
	return best
}
