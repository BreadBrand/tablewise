CREATE TABLE ingredient_pair_verdicts (
  ingredient_a_id uuid NOT NULL REFERENCES ingredients(id) ON DELETE CASCADE,
  ingredient_b_id uuid NOT NULL REFERENCES ingredients(id) ON DELETE CASCADE,
  verdict         text NOT NULL CHECK (verdict IN ('same', 'different', 'unsure')),
  source          text NOT NULL CHECK (source IN ('rules', 'llm')),
  reason          text NOT NULL DEFAULT '',
  model           text NOT NULL DEFAULT '',
  prompt_version  integer NOT NULL DEFAULT 0,
  created_at      timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (ingredient_a_id, ingredient_b_id),
  CHECK (ingredient_a_id < ingredient_b_id)
);

CREATE TABLE grocery_list_auto_merges (
  grocery_list_id      uuid NOT NULL REFERENCES grocery_lists(id) ON DELETE CASCADE,
  folded_ingredient_id uuid NOT NULL REFERENCES ingredients(id) ON DELETE CASCADE,
  kept_ingredient_id   uuid NOT NULL REFERENCES ingredients(id) ON DELETE CASCADE,
  source               text NOT NULL CHECK (source IN ('rules', 'llm')),
  PRIMARY KEY (grocery_list_id, folded_ingredient_id)
);
