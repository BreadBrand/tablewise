// Package identity decides when two ingredient names are the same grocery purchase.
// MatchKey is the deterministic, offline half; verdicts are stored by store.go.
package identity

import (
	"regexp"
	"strings"
	"unicode"
)

var parentheticals = regexp.MustCompile(`\([^)]*\)`)

func setOf(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}

// Ordinary cooking preparation words. Chosen from general cooking vocabulary, not from any
// one household's recipes.
var prepWords = setOf(
	"chopped", "minced", "diced", "sliced", "grated", "shredded", "melted", "softened", "divided",
	"cubed", "crushed", "peeled", "sifted", "beaten", "halved", "quartered", "roasted", "toasted",
	"cooked", "drained", "rinsed", "trimmed", "thawed", "packed", "mashed", "pureed", "julienned",
	"cored", "seeded", "pitted", "zested", "juiced", "smashed", "whisked", "warmed", "chilled",
	"finely", "coarsely", "roughly", "thinly", "thickly", "freshly", "lightly", "well",
)

// Words that carry no identity: "plus more for serving", "as needed", "cut into pieces".
var fillerWords = setOf(
	"and", "or", "for", "serving", "to", "taste", "plus", "more", "about", "as", "needed", "if",
	"desired", "at", "room", "temperature", "the", "a", "of", "into", "in", "cut", "optional",
	"pieces", "strips", "cubes", "rings", "wedges", "slices", "chunks", "half", "halves",
)

func tokens(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '/' || r == '.')
	})
}

// isFiller reports whether a word is prep, filler, or a measurement ("1/4-inch", "6-oz").
func isFiller(tok string) bool {
	if prepWords[tok] || fillerWords[tok] {
		return true
	}
	for _, r := range tok {
		if unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func allPrepOrFiller(tail string) bool {
	for _, tok := range tokens(tail) {
		if !isFiller(tok) {
			return false
		}
	}
	return true
}

var keepPlural = setOf("molasses", "hummus", "asparagus", "couscous", "swiss", "watercress", "lemongrass", "grits", "citrus")

func singularWord(word string) string {
	if keepPlural[word] || len(word) <= 3 {
		return word
	}
	switch {
	case strings.HasSuffix(word, "ies"):
		return word[:len(word)-3] + "y"
	case strings.HasSuffix(word, "oes"):
		return word[:len(word)-2]
	case strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss") && !strings.HasSuffix(word, "us") && !strings.HasSuffix(word, "is"):
		return word[:len(word)-1]
	}
	return word
}

// MatchKey reduces an ingredient name to what grocery matching should compare: lower-case,
// parentheses removed, a trailing prep clause cut, the last word made singular. Two names with
// the same key are the same purchase.
//
// The clause after the first comma is cut only when every word in it is prep or filler. A comma
// that is part of the name ("boneless, skinless chicken breasts") is therefore left alone and
// is left for the judge to see. A name containing " or " keeps it, so an alternative ("butter or
// oil") equals only itself and is never merged with a single ingredient.
func MatchKey(name string) string {
	s := strings.ToLower(parentheticals.ReplaceAllString(name, " "))
	s = strings.Join(strings.Fields(s), " ")
	if head, tail, found := strings.Cut(s, ","); found {
		head = strings.TrimSpace(head)
		if head != "" && allPrepOrFiller(tail) {
			s = head
		}
	}
	s = strings.Trim(s, " ,.")
	words := strings.Fields(s)
	if len(words) == 0 {
		return ""
	}
	words[len(words)-1] = singularWord(words[len(words)-1])
	return strings.Join(words, " ")
}
