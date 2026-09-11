ALTER TABLE recipes
  ALTER COLUMN instructions TYPE text
  USING array_to_string(instructions, E'\n');
