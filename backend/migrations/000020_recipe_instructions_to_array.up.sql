ALTER TABLE recipes
  ALTER COLUMN instructions TYPE text[]
  USING string_to_array(instructions, E'\n');
