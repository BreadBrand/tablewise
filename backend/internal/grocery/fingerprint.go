package grocery

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
	"strings"
)

var emptyPlanFingerprint = planFingerprint(nil)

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

func formatFloat(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}
