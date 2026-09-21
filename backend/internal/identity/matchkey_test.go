package identity

import "testing"

func TestMatchKey(t *testing.T) {
	cases := []struct{ name, want string }{
		// Prep clauses are cut, and the last word is made singular.
		{"garlic cloves, minced", "garlic clove"},
		{"garlic cloves, roasted", "garlic clove"},
		{"garlic cloves, grated or minced", "garlic clove"},
		{"garlic, minced", "garlic"},
		{"garlic clove", "garlic clove"},
		{"large eggs, beaten", "large egg"},
		{"large eggs", "large egg"},
		{"eggs", "egg"},
		{"butter, melted", "butter"},
		{"kosher salt, divided", "kosher salt"},
		{"olive oil, divided, as needed", "olive oil"},
		{"extra virgin olive oil, as needed", "extra virgin olive oil"},
		{"ground black pepper, plus more to taste", "ground black pepper"},
		{"ground black pepper, divided", "ground black pepper"},
		{"pecorino Romano cheese, grated, plus more for serving", "pecorino romano cheese"},
		{"lemon, juiced and zested", "lemon"},
		{"large red bell peppers, sliced into 1/4-inch strips", "large red bell pepper"},
		{"chicken (about 3 lb), cubed", "chicken"},
		{"  Garlic Cloves,   Minced ", "garlic clove"},

		// A comma that is part of the name is left alone: only a tail made entirely of
		// prep or filler words is cut.
		{"boneless, skinless chicken breasts", "boneless, skinless chicken breast"},
		{"tomato paste, 6-oz can", "tomato paste, 6-oz can"},

		// Alternatives keep their "or", so they equal only themselves.
		{"butter or oil", "butter or oil"},
		{"red or yellow onion, sliced", "red or yellow onion"},

		// Singularizing is conservative.
		{"tomatoes", "tomato"},
		{"berries", "berry"},
		{"molasses", "molasses"},
		{"hummus", "hummus"},
		{"asparagus", "asparagus"},
		{"glass", "glass"},
		{"cheese", "cheese"},

		{"", ""},
	}
	for _, tc := range cases {
		if got := MatchKey(tc.name); got != tc.want {
			t.Errorf("MatchKey(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestMatchKey_IsIdempotent(t *testing.T) {
	for _, name := range []string{
		"garlic cloves, minced", "boneless, skinless chicken breasts", "tomato paste, 6-oz can",
		"butter or oil", "large red bell peppers, sliced into 1/4-inch strips", "berries", "olive oil, divided, as needed",
	} {
		once := MatchKey(name)
		if twice := MatchKey(once); twice != once {
			t.Errorf("MatchKey is not idempotent for %q: %q then %q", name, once, twice)
		}
	}
}

func TestMatchKey_PrepVariantsShareAKeyButDifferentIngredientsDoNot(t *testing.T) {
	same := [][2]string{
		{"garlic cloves, minced", "garlic cloves, roasted"},
		{"garlic cloves, sliced", "garlic cloves, smashed"},
		{"large eggs", "large eggs, beaten"},
		{"kosher salt", "kosher salt, divided"},
	}
	for _, pair := range same {
		if MatchKey(pair[0]) != MatchKey(pair[1]) {
			t.Errorf("%q and %q should share a key: %q vs %q", pair[0], pair[1], MatchKey(pair[0]), MatchKey(pair[1]))
		}
	}
	different := [][2]string{
		{"butter", "buttermilk"},
		{"butter", "peanut butter"},
		{"butter", "butter or oil"},
		{"ground beef", "ground pork"},
		{"kosher salt", "salt"}, // a variety merge: for the judge in phase 2, not for rules
		{"red onion", "red or yellow onion"},
	}
	for _, pair := range different {
		if MatchKey(pair[0]) == MatchKey(pair[1]) {
			t.Errorf("%q and %q must not share a key (%q)", pair[0], pair[1], MatchKey(pair[0]))
		}
	}
}
