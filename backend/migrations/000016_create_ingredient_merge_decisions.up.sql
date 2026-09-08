-- Powers FR20a-FR20d's ambiguity detection: a name-similarity scan over a
-- grocery list's distinct ingredients (see docs/api-contract.md's
-- "Ambiguity detection" section).
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE ingredient_merge_decisions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  ingredient_a_id uuid NOT NULL REFERENCES ingredients(id) ON DELETE CASCADE,
  ingredient_b_id uuid NOT NULL REFERENCES ingredients(id) ON DELETE CASCADE,
  decision text NOT NULL CHECK (decision IN ('merge', 'separate')),
  created_at timestamptz NOT NULL DEFAULT now(),
  CHECK (ingredient_a_id < ingredient_b_id),
  UNIQUE (user_id, ingredient_a_id, ingredient_b_id)
);

CREATE INDEX idx_ingredient_merge_decisions_user_id ON ingredient_merge_decisions(user_id);
