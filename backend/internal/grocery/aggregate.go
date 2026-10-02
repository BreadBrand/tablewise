package grocery

import "github.com/google/uuid"

type rawLine struct {
	IngredientID       uuid.UUID
	IngredientName     string
	Quantity           float64
	ServingsMultiplier float64
	UnitID             uuid.UUID
	UnitName           string
	UnitType           string
	ConversionToBase   float64
	DensityGramsPerML  *float64
	PreferredUnit      *preferredUnit
}

type preferredUnit struct {
	ID               uuid.UUID
	Name             string
	UnitType         string
	ConversionToBase float64
}

type mergedLine struct {
	IngredientID   uuid.UUID
	IngredientName string
	Quantity       float64
	UnitID         uuid.UUID
	UnitName       string
	LineKey        lineKey
}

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
			volumeInML := volume.qty * volume.conversionToBase
			weightInGrams := weight.qty * weight.conversionToBase
			totalGrams := weightInGrams + volumeInML*(*st.density)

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
