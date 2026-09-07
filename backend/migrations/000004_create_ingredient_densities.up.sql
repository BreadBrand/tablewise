CREATE TABLE ingredient_densities (
  ingredient_id uuid PRIMARY KEY REFERENCES ingredients(id) ON DELETE CASCADE,
  grams_per_milliliter numeric NOT NULL
);
