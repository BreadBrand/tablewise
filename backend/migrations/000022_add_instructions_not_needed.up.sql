ALTER TABLE recipes
  ADD COLUMN instructions_not_needed boolean NOT NULL DEFAULT false;

ALTER TABLE recipes
  ALTER COLUMN instructions DROP NOT NULL;
