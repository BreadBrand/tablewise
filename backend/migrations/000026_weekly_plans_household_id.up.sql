ALTER TABLE weekly_plans ADD COLUMN household_id uuid REFERENCES households(id);

UPDATE weekly_plans wp
SET household_id = hm.household_id
FROM household_members hm
WHERE hm.user_id = wp.user_id;

ALTER TABLE weekly_plans ALTER COLUMN household_id SET NOT NULL;
ALTER TABLE weekly_plans DROP CONSTRAINT weekly_plans_user_id_week_start_date_key;
ALTER TABLE weekly_plans ADD CONSTRAINT weekly_plans_household_id_week_start_date_key UNIQUE (household_id, week_start_date);
