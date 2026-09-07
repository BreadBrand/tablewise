CREATE TABLE grocery_lists (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  weekly_plan_id uuid NOT NULL UNIQUE REFERENCES weekly_plans(id) ON DELETE CASCADE,
  generated_at timestamptz NOT NULL DEFAULT now()
);
