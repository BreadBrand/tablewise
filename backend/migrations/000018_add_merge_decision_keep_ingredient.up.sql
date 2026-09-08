-- Lets a user choose which of the two ambiguous ingredients' names survives
-- a merge, instead of an arbitrary pick. Only meaningful when decision =
-- 'merge'; NULL for 'separate' decisions.
ALTER TABLE ingredient_merge_decisions
  ADD COLUMN keep_ingredient_id uuid REFERENCES ingredients(id),
  ADD CONSTRAINT keep_ingredient_is_a_or_b
    CHECK (keep_ingredient_id IS NULL OR keep_ingredient_id IN (ingredient_a_id, ingredient_b_id));
