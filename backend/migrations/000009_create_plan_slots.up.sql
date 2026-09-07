CREATE TABLE plan_slots (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  weekly_plan_id uuid NOT NULL REFERENCES weekly_plans(id) ON DELETE CASCADE,
  day_of_week integer NOT NULL CHECK (day_of_week BETWEEN 0 AND 6),
  meal_type text NOT NULL CHECK (meal_type IN ('breakfast', 'lunch', 'dinner', 'snack')),
  slot_order integer NOT NULL DEFAULT 0,
  recipe_id uuid NOT NULL REFERENCES recipes(id),
  servings_multiplier numeric NOT NULL DEFAULT 1
);

CREATE INDEX idx_plan_slots_weekly_plan_id ON plan_slots(weekly_plan_id);
