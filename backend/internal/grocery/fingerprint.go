package grocery

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
	"strings"
)

// emptyPlanFingerprint is the fingerprint of a plan that needs nothing. A list
// whose stored plan_hash equals it was generated before the plan was filled in.
var emptyPlanFingerprint = planFingerprint(nil)

// planFingerprint summarises what a plan asks the grocery list to contain, so a
// stored value can be compared with the plan as it is now. It hashes the same
// raw lines generation aggregates, not the stored list: the list also holds
// manual items, checked state and removals, none of which are plan changes.
//
// Display names and the day/meal a recipe sits in are left out on purpose. Each
// line is encoded from its full field tuple and the encodings are sorted, so
// the result does not depend on query order, and two lines that share an
// ingredient name cannot swap places.
func planFingerprint(lines []rawLine) string {
	encoded := make([]string, len(lines))
	for i, l := range lines {
		encoded[i] = encodeRawLine(l)
	}
	sort.Strings(encoded)
	sum := sha256.Sum256([]byte(strings.Join(encoded, "\n")))
	return hex.EncodeToString(sum[:])
}

func encodeRawLine(l rawLine) string {
	fields := []string{
		l.IngredientID.String(),
		l.UnitID.String(),
		l.UnitType,
		formatFloat(l.Quantity),
		formatFloat(l.ServingsMultiplier),
		formatFloat(l.ConversionToBase),
		"-",
		"-",
	}
	if l.DensityGramsPerML != nil {
		fields[6] = formatFloat(*l.DensityGramsPerML)
	}
	if l.PreferredUnit != nil {
		p := l.PreferredUnit
		fields[7] = p.ID.String() + "/" + p.UnitType + "/" + formatFloat(p.ConversionToBase)
	}
	return strings.Join(fields, "|")
}

// formatFloat writes the shortest exact text form, so 1.5 and 1.50 cannot hash
// differently.
func formatFloat(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}
