ALTER TABLE plan_slots DROP CONSTRAINT plan_slots_day_and_meal_together;
DELETE FROM plan_slots WHERE day_of_week IS NULL;
ALTER TABLE plan_slots
  ALTER COLUMN day_of_week SET NOT NULL,
  ALTER COLUMN meal_type SET NOT NULL;
ALTER TABLE weekly_plans DROP COLUMN mode;
