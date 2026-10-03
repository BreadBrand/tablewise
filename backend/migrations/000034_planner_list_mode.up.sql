ALTER TABLE weekly_plans
  ADD COLUMN mode text NOT NULL DEFAULT 'grid' CHECK (mode IN ('grid', 'list'));

ALTER TABLE plan_slots
  ALTER COLUMN day_of_week DROP NOT NULL,
  ALTER COLUMN meal_type DROP NOT NULL,
  ADD CONSTRAINT plan_slots_day_and_meal_together CHECK ((day_of_week IS NULL) = (meal_type IS NULL));
