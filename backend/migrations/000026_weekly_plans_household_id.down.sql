ALTER TABLE weekly_plans DROP CONSTRAINT weekly_plans_household_id_week_start_date_key;
ALTER TABLE weekly_plans ADD CONSTRAINT weekly_plans_user_id_week_start_date_key UNIQUE (user_id, week_start_date);
ALTER TABLE weekly_plans DROP COLUMN household_id;
