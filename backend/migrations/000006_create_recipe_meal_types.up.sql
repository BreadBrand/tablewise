CREATE TABLE recipe_meal_types (
  recipe_id uuid NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
  meal_type text NOT NULL CHECK (meal_type IN ('breakfast', 'lunch', 'dinner', 'snack')),
  PRIMARY KEY (recipe_id, meal_type)
);
