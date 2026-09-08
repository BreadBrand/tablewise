ALTER TABLE ingredient_merge_decisions
  DROP CONSTRAINT keep_ingredient_is_a_or_b,
  DROP COLUMN keep_ingredient_id;
