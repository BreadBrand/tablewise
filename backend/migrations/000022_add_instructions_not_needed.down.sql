UPDATE recipes SET instructions = '{}' WHERE instructions IS NULL;

ALTER TABLE recipes
  ALTER COLUMN instructions SET NOT NULL;

ALTER TABLE recipes
  DROP COLUMN instructions_not_needed;
