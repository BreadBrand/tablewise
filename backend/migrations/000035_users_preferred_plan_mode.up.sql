ALTER TABLE users
  ADD COLUMN preferred_plan_mode text NOT NULL DEFAULT 'grid' CHECK (preferred_plan_mode IN ('grid', 'list'));
