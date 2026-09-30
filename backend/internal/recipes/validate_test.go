package recipes

import (
	"errors"
	"testing"
)

func validIngredient() IngredientInput {
	return IngredientInput{IngredientName: "flour", Quantity: 1, Unit: "cup"}
}

func TestValidateRecipeInput(t *testing.T) {
	steps := []string{"mix"}
	meals := []string{"dinner"}
	ings := []IngredientInput{validIngredient()}

	with := func(mod func(*IngredientInput)) []IngredientInput {
		ing := validIngredient()
		mod(&ing)
		return []IngredientInput{ing}
	}

	cases := []struct {
		name    string
		title   string
		steps   []string
		noSteps bool
		serves  int
		meals   []string
		ings    []IngredientInput
		wantErr bool
	}{
		{"valid", "Pasta", steps, false, 2, meals, ings, false},
		{"empty title", "", steps, false, 2, meals, ings, true},
		{"whitespace-only title", "   \t", steps, false, 2, meals, ings, true},
		{"no steps", "Pasta", nil, false, 2, meals, ings, true},
		{"blank steps only", "Pasta", []string{"  ", ""}, false, 2, meals, ings, true},
		{"no steps is fine when flagged", "Pasta", nil, true, 2, meals, ings, false},
		{"zero servings", "Pasta", steps, false, 0, meals, ings, true},
		{"negative servings", "Pasta", steps, false, -1, meals, ings, true},
		{"no meal types", "Pasta", steps, false, 2, nil, ings, true},
		{"unknown meal type", "Pasta", steps, false, 2, []string{"brunch"}, ings, true},
		{"no ingredients", "Pasta", steps, false, 2, meals, nil, true},
		{"ingredient with neither id nor name", "Pasta", steps, false, 2, meals, with(func(i *IngredientInput) { i.IngredientName = "" }), true},
		{"whitespace-only ingredient name", "Pasta", steps, false, 2, meals, with(func(i *IngredientInput) { i.IngredientName = "  " }), true},
		{"zero quantity", "Pasta", steps, false, 2, meals, with(func(i *IngredientInput) { i.Quantity = 0 }), true},
		{"negative quantity", "Pasta", steps, false, 2, meals, with(func(i *IngredientInput) { i.Quantity = -1 }), true},
		{"missing unit", "Pasta", steps, false, 2, meals, with(func(i *IngredientInput) { i.Unit = "" }), true},
		{"whitespace-only unit", "Pasta", steps, false, 2, meals, with(func(i *IngredientInput) { i.Unit = " " }), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validateRecipeInput(c.title, c.steps, c.noSteps, c.serves, c.meals, c.ings)
			if c.wantErr && !errors.Is(err, ErrValidation) {
				t.Errorf("error = %v, want ErrValidation", err)
			}
			if !c.wantErr && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}
