CREATE TABLE recipes (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  title text NOT NULL,
  instructions text NOT NULL,
  servings integer NOT NULL,
  source_type text NOT NULL CHECK (source_type IN ('starter', 'manual', 'imported')),
  source_url text,
  created_at timestamptz NOT NULL DEFAULT now()
);
