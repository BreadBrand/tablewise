package grocery

import (
	"testing"

	"github.com/google/uuid"
)

var (
	flourID = uuid.New()
	milkID  = uuid.New()
	oatsID  = uuid.New()
	eggID   = uuid.New()

	cupID   = uuid.New()
	tbspID  = uuid.New()
	tspID   = uuid.New()
	gramID  = uuid.New()
	mlID    = uuid.New()
	pieceID = uuid.New()
	sliceID = uuid.New()
)

func baseUnits() map[string]unitRef {
	return map[string]unitRef{
		"volume": {ID: mlID, Name: "milliliter"},
		"weight": {ID: gramID, Name: "gram"},
		"count":  {ID: pieceID, Name: "piece"},
	}
}

func line(ingredientID uuid.UUID, name string, qty, servings float64, unitID uuid.UUID, unitName, unitType string, conv float64, density *float64) rawLine {
	return rawLine{
		IngredientID:       ingredientID,
		IngredientName:     name,
		Quantity:           qty,
		ServingsMultiplier: servings,
		UnitID:             unitID,
		UnitName:           unitName,
		UnitType:           unitType,
		ConversionToBase:   conv,
		DensityGramsPerML:  density,
	}
}

func densityOf(v float64) *float64 { return &v }

func TestAggregateLines_ExactSameUnitSumsInThatUnit(t *testing.T) {
	lines := []rawLine{
		line(flourID, "flour", 2, 1, cupID, "cup", "volume", 236.588, nil),
		line(flourID, "flour", 1, 1, cupID, "cup", "volume", 236.588, nil),
	}

	result := aggregateLines(lines, baseUnits())

	if len(result) != 1 {
		t.Fatalf("result = %+v, want 1 line", result)
	}
	if result[0].UnitID != cupID || result[0].UnitName != "cup" {
		t.Errorf("merged unit = %s (%v), want cup unchanged", result[0].UnitName, result[0].UnitID)
	}
	if result[0].Quantity != 3 {
		t.Errorf("Quantity = %v, want 3 (2+1, no conversion needed)", result[0].Quantity)
	}
}

func TestAggregateLines_AppliesServingsMultiplier(t *testing.T) {
	lines := []rawLine{
		line(flourID, "flour", 2, 1.5, cupID, "cup", "volume", 236.588, nil),
	}

	result := aggregateLines(lines, baseUnits())

	if len(result) != 1 || result[0].Quantity != 3 {
		t.Fatalf("result = %+v, want quantity 3 (2 * 1.5)", result)
	}
}

// Different volume units really are the same physical quantity, so they sum.
// The total is shown in the unit that contributes most, i.e. one the recipes
// already used, not in the base unit (milliliters), which no recipe uses.
func TestAggregateLines_DifferentVolumeUnitsSumInTheLargestContributingUnit(t *testing.T) {
	lines := []rawLine{
		line(flourID, "flour", 1, 1, cupID, "cup", "volume", 236.588, nil),
		line(flourID, "flour", 1, 1, tbspID, "tablespoon", "volume", 14.7868, nil),
	}

	result := aggregateLines(lines, baseUnits())

	if len(result) != 1 {
		t.Fatalf("result = %+v, want 1 merged line", result)
	}
	if result[0].UnitID != cupID || result[0].UnitName != "cup" {
		t.Errorf("merged unit = %v %q, want cup (the unit contributing most), not the base unit", result[0].UnitID, result[0].UnitName)
	}
	want := (236.588 + 14.7868) / 236.588
	if diff := result[0].Quantity - want; diff > 0.0001 || diff < -0.0001 {
		t.Errorf("Quantity = %v, want ~%v cups", result[0].Quantity, want)
	}
}

// Which unit "contributes most" is measured in base units, not by the raw
// number: 5 teaspoons has the bigger number, but 1 cup is far more volume.
func TestAggregateLines_LargestContributionIsMeasuredInBaseUnits(t *testing.T) {
	lines := []rawLine{
		line(flourID, "flour", 1, 1, cupID, "cup", "volume", 236.588, nil),
		line(flourID, "flour", 5, 1, tspID, "teaspoon", "volume", 4.92892, nil),
	}

	result := aggregateLines(lines, baseUnits())

	if len(result) != 1 || result[0].UnitID != cupID {
		t.Fatalf("result = %+v, want 1 line in cups (1 cup = 236.6 ml outweighs 5 tsp = 24.6 ml)", result)
	}
}

// The unit choice must not depend on map iteration order, or a regenerate could
// flip a list line between units on its own.
func TestAggregateLines_UnitChoiceIsDeterministic(t *testing.T) {
	// Equal contributions: 1 cup and 236.588 ml both come to 236.588 ml.
	for i := 0; i < 50; i++ {
		lines := []rawLine{
			line(flourID, "flour", 1, 1, cupID, "cup", "volume", 236.588, nil),
			line(flourID, "flour", 236.588, 1, mlID, "milliliter", "volume", 1, nil),
		}
		result := aggregateLines(lines, baseUnits())
		if len(result) != 1 || result[0].UnitID != cupID {
			t.Fatalf("run %d: result = %+v, want cup every time (the larger unit wins a tie)", i, result)
		}
	}
}

// TestAggregateLines_CrossTypeMergesViaDensity_DefaultsToVolume covers the
// no-PreferredUnit case: most seeded ingredients (flour, sugar, butter, ...)
// have a density but no preferred_unit_id (backend/cmd/seed/main.go never
// sets one), so this is the default nearly every home-cook mixed-unit
// ingredient hits. It must default to *volume* (a home cook's usual units are
// cups/tbsp, not grams) unless the user has explicitly picked a unit via
// unit-conflict resolution -- see
// TestAggregateLines_CrossTypeMergeTargetsPreferredWeightUnit for the
// explicit-grams case. The volume unit shown is the one the recipes already
// used, never the base unit (milliliters).
func TestAggregateLines_CrossTypeMergesViaDensity_DefaultsToVolume(t *testing.T) {
	density := densityOf(0.5072) // grams per ml, roughly all-purpose flour
	lines := []rawLine{
		line(flourID, "flour", 2, 1, cupID, "cup", "volume", 236.588, density),
		line(flourID, "flour", 100, 1, gramID, "gram", "weight", 1, density),
	}

	result := aggregateLines(lines, baseUnits())

	if len(result) != 1 {
		t.Fatalf("result = %+v, want 1 merged line (density available)", result)
	}
	if result[0].UnitID != cupID {
		t.Errorf("merged unit = %v %q, want cup -- the recipe's own volume unit, not milliliters and not weight", result[0].UnitID, result[0].UnitName)
	}
	wantCups := 2 + 100/0.5072/236.588
	if diff := result[0].Quantity - wantCups; diff > 0.001 || diff < -0.001 {
		t.Errorf("Quantity = %v, want ~%v cups", result[0].Quantity, wantCups)
	}
	if result[0].LineKey.UnitType != "volume" {
		t.Errorf("LineKey.UnitType = %q, want volume", result[0].LineKey.UnitType)
	}
}

// The reported case: 0.5 tsp from one recipe plus 3 g from another, with a
// density on file. It used to show "4.93 milliliters"; it is exactly 1 tsp.
func TestAggregateLines_BakingSodaTeaspoonPlusGramsIsOneTeaspoon(t *testing.T) {
	density := densityOf(1.2173)
	lines := []rawLine{
		line(flourID, "baking soda", 0.5, 1, tspID, "teaspoon", "volume", 4.92892, density),
		line(flourID, "baking soda", 3, 1, gramID, "gram", "weight", 1, density),
	}

	result := aggregateLines(lines, baseUnits())

	if len(result) != 1 || result[0].UnitID != tspID || result[0].UnitName != "teaspoon" {
		t.Fatalf("result = %+v, want 1 line in teaspoons", result)
	}
	if diff := result[0].Quantity - 1; diff > 0.01 || diff < -0.01 {
		t.Errorf("Quantity = %v, want ~1 teaspoon", result[0].Quantity)
	}
}

// The reported case: 10 tbsp of butter plus 20 g (a merged "butter, melted"
// line), density 0.9552. It used to show "168.81 milliliters".
func TestAggregateLines_ButterTablespoonsPlusGramsStaysInTablespoons(t *testing.T) {
	density := densityOf(0.9552)
	lines := []rawLine{
		line(milkID, "butter", 10, 1, tbspID, "tbls", "volume", 14.7868, density),
		line(milkID, "butter", 20, 1, gramID, "gram", "weight", 1, density),
	}

	result := aggregateLines(lines, baseUnits())

	if len(result) != 1 || result[0].UnitID != tbspID {
		t.Fatalf("result = %+v, want 1 line in tbls", result)
	}
	want := 10 + 20/0.9552/14.7868
	if diff := result[0].Quantity - want; diff > 0.001 || diff < -0.001 {
		t.Errorf("Quantity = %v, want ~%v tbls", result[0].Quantity, want)
	}
}

func TestAggregateLines_CrossTypeMergeTargetsPreferredWeightUnit(t *testing.T) {
	density := densityOf(0.5072)
	kilogramID := uuid.New()
	lines := []rawLine{
		line(flourID, "flour", 2, 1, cupID, "cup", "volume", 236.588, density),
		line(flourID, "flour", 100, 1, gramID, "gram", "weight", 1, density),
	}
	for i := range lines {
		lines[i].PreferredUnit = &preferredUnit{ID: kilogramID, Name: "kilogram", UnitType: "weight", ConversionToBase: 1000}
	}

	result := aggregateLines(lines, baseUnits())

	if len(result) != 1 {
		t.Fatalf("result = %+v, want 1 merged line", result)
	}
	if result[0].UnitID != kilogramID || result[0].UnitName != "kilogram" {
		t.Errorf("merged unit = %s (%v), want kilogram", result[0].UnitName, result[0].UnitID)
	}
	wantKg := (100 + 2*236.588*0.5072) / 1000
	if diff := result[0].Quantity - wantKg; diff > 0.0001 || diff < -0.0001 {
		t.Errorf("Quantity = %v, want ~%v", result[0].Quantity, wantKg)
	}
	if result[0].LineKey.UnitType != "weight" {
		t.Errorf("LineKey.UnitType = %q, want weight (matches the resulting unit's type)", result[0].LineKey.UnitType)
	}
}

func TestAggregateLines_CrossTypeMergeTargetsPreferredVolumeUnit(t *testing.T) {
	density := densityOf(0.5072)
	lines := []rawLine{
		line(flourID, "flour", 2, 1, cupID, "cup", "volume", 236.588, density),
		line(flourID, "flour", 100, 1, gramID, "gram", "weight", 1, density),
	}
	for i := range lines {
		lines[i].PreferredUnit = &preferredUnit{ID: cupID, Name: "cup", UnitType: "volume", ConversionToBase: 236.588}
	}

	result := aggregateLines(lines, baseUnits())

	if len(result) != 1 {
		t.Fatalf("result = %+v, want 1 merged line", result)
	}
	if result[0].UnitID != cupID || result[0].UnitName != "cup" {
		t.Errorf("merged unit = %s (%v), want cup", result[0].UnitName, result[0].UnitID)
	}
	totalGrams := 100 + 2*236.588*0.5072
	wantCups := (totalGrams / 0.5072) / 236.588
	if diff := result[0].Quantity - wantCups; diff > 0.0001 || diff < -0.0001 {
		t.Errorf("Quantity = %v, want ~%v", result[0].Quantity, wantCups)
	}
	if result[0].LineKey.UnitType != "volume" {
		t.Errorf("LineKey.UnitType = %q, want volume (matches the resulting unit's type)", result[0].LineKey.UnitType)
	}
}

func TestAggregateLines_CrossTypeWithoutDensityStaysSeparate(t *testing.T) {
	lines := []rawLine{
		line(milkID, "milk", 1, 1, cupID, "cup", "volume", 236.588, nil),
		line(milkID, "milk", 50, 1, gramID, "gram", "weight", 1, nil),
	}

	result := aggregateLines(lines, baseUnits())

	if len(result) != 2 {
		t.Fatalf("result = %+v, want 2 separate lines (no density)", result)
	}
	units := map[uuid.UUID]bool{result[0].UnitID: true, result[1].UnitID: true}
	if !units[cupID] || !units[gramID] {
		t.Errorf("result units = %+v, want one cup line and one gram line, unchanged", result)
	}
}

func TestAggregateLines_CountNeverMergesAcrossTypes(t *testing.T) {
	density := densityOf(1.0)
	lines := []rawLine{
		line(eggID, "eggs", 2, 1, pieceID, "piece", "count", 1, density),
		line(eggID, "eggs", 100, 1, gramID, "gram", "weight", 1, density),
	}

	result := aggregateLines(lines, baseUnits())

	if len(result) != 2 {
		t.Fatalf("result = %+v, want 2 lines (count never merges, even with density set)", result)
	}
}

// Two different count units for the same ingredient (e.g. "slice" and
// "piece" of bread) aren't interconvertible just because they share
// unit_type "count" -- each must stay its own separate line rather than
// being summed together as if 1 slice == 1 piece (BUG-5 follow-up,
// docs/bugs.md).
func TestAggregateLines_DifferentCountUnitsStaySeparate(t *testing.T) {
	lines := []rawLine{
		line(eggID, "bread", 2, 1, sliceID, "slice", "count", 1, nil),
		line(eggID, "bread", 1, 1, pieceID, "piece", "count", 1, nil),
	}

	result := aggregateLines(lines, baseUnits())

	if len(result) != 2 {
		t.Fatalf("result = %+v, want 2 separate lines (different count units, not interconvertible)", result)
	}
	byUnit := map[uuid.UUID]mergedLine{}
	for _, r := range result {
		byUnit[r.UnitID] = r
	}
	if byUnit[sliceID].Quantity != 2 {
		t.Errorf("slice line = %+v, want quantity 2, untouched", byUnit[sliceID])
	}
	if byUnit[pieceID].Quantity != 1 {
		t.Errorf("piece line = %+v, want quantity 1, untouched", byUnit[pieceID])
	}
	if byUnit[sliceID].LineKey == byUnit[pieceID].LineKey {
		t.Errorf("slice and piece lines share a LineKey (%+v) -- they'd collide in applyDiff", byUnit[sliceID].LineKey)
	}
}

// Same count unit, multiple lines: this one still legitimately sums (2
// existing test above covers "different" -- this covers "same" stays
// summed exactly as before the count-unit-separation fix).
func TestAggregateLines_SameCountUnitStillSums(t *testing.T) {
	lines := []rawLine{
		line(eggID, "eggs", 2, 1, pieceID, "piece", "count", 1, nil),
		line(eggID, "eggs", 3, 1, pieceID, "piece", "count", 1, nil),
	}

	result := aggregateLines(lines, baseUnits())

	if len(result) != 1 || result[0].Quantity != 5 || result[0].UnitID != pieceID {
		t.Errorf("result = %+v, want 1 line, quantity 5, unit piece", result)
	}
}

func TestAggregateLines_DistinctIngredientsNeverCombine(t *testing.T) {
	lines := []rawLine{
		line(flourID, "flour", 1, 1, cupID, "cup", "volume", 236.588, nil),
		line(oatsID, "oats", 1, 1, cupID, "cup", "volume", 236.588, nil),
	}

	result := aggregateLines(lines, baseUnits())

	if len(result) != 2 {
		t.Fatalf("result = %+v, want 2 lines, one per ingredient", result)
	}
}
