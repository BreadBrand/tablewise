package grocery

import (
	"testing"

	"github.com/google/uuid"
)

var (
	fpFlour = uuid.MustParse("00000000-0000-0000-0000-0000000000a1")
	fpEgg   = uuid.MustParse("00000000-0000-0000-0000-0000000000a2")
	fpCup   = uuid.MustParse("00000000-0000-0000-0000-0000000000b1")
	fpGram  = uuid.MustParse("00000000-0000-0000-0000-0000000000b2")
)

func fpLine() rawLine {
	return rawLine{
		IngredientID: fpFlour, IngredientName: "flour", Quantity: 2, ServingsMultiplier: 1,
		UnitID: fpCup, UnitName: "cup", UnitType: "volume", ConversionToBase: 236.588,
	}
}

func TestPlanFingerprint_EmptyPlanIsStableAndDistinctFromANonEmptyPlan(t *testing.T) {
	if planFingerprint(nil) != emptyPlanFingerprint {
		t.Fatal("planFingerprint(nil) must equal emptyPlanFingerprint")
	}
	if planFingerprint([]rawLine{}) != emptyPlanFingerprint {
		t.Error("an empty slice must hash like nil")
	}
	if planFingerprint([]rawLine{fpLine()}) == emptyPlanFingerprint {
		t.Error("a plan that needs flour must not hash like an empty plan")
	}
}

func TestPlanFingerprint_IgnoresLineOrder(t *testing.T) {
	a := fpLine()
	b := fpLine()
	b.IngredientID, b.IngredientName = fpEgg, "egg"
	if planFingerprint([]rawLine{a, b}) != planFingerprint([]rawLine{b, a}) {
		t.Error("the same lines in a different order must hash the same")
	}
}

func TestPlanFingerprint_OrdersByFullTupleNotJustName(t *testing.T) {
	// Same ingredient, same name, two different units: only the full tuple
	// distinguishes them, and their relative order must not matter.
	cup := fpLine()
	gram := fpLine()
	gram.UnitID, gram.UnitName, gram.UnitType, gram.ConversionToBase, gram.Quantity = fpGram, "gram", "weight", 1, 250
	if planFingerprint([]rawLine{cup, gram}) != planFingerprint([]rawLine{gram, cup}) {
		t.Error("lines that share a name must still hash order-independently")
	}
}

func TestPlanFingerprint_CountsDuplicateLines(t *testing.T) {
	one := planFingerprint([]rawLine{fpLine()})
	two := planFingerprint([]rawLine{fpLine(), fpLine()})
	if one == two {
		t.Error("the same recipe planned twice needs twice as much, so the hash must differ")
	}
}

func TestPlanFingerprint_ChangesWhenWhatIsNeededChanges(t *testing.T) {
	base := planFingerprint([]rawLine{fpLine()})
	density := 0.5
	cases := map[string]func(*rawLine){
		"quantity":            func(l *rawLine) { l.Quantity = 3 },
		"servings multiplier": func(l *rawLine) { l.ServingsMultiplier = 2 },
		"unit":                func(l *rawLine) { l.UnitID, l.UnitType = fpGram, "weight" },
		"unit conversion":     func(l *rawLine) { l.ConversionToBase = 240 },
		"ingredient":          func(l *rawLine) { l.IngredientID = fpEgg },
		"density":             func(l *rawLine) { l.DensityGramsPerML = &density },
		"preferred unit": func(l *rawLine) {
			l.PreferredUnit = &preferredUnit{ID: fpGram, UnitType: "weight", ConversionToBase: 1}
		},
	}
	for name, mutate := range cases {
		line := fpLine()
		mutate(&line)
		if planFingerprint([]rawLine{line}) == base {
			t.Errorf("changing %s must change the fingerprint", name)
		}
	}
}

func TestPlanFingerprint_IgnoresDisplayNames(t *testing.T) {
	renamed := fpLine()
	renamed.IngredientName, renamed.UnitName = "all-purpose flour", "cups"
	if planFingerprint([]rawLine{fpLine()}) != planFingerprint([]rawLine{renamed}) {
		t.Error("renaming an ingredient or unit does not change what must be bought")
	}
}
