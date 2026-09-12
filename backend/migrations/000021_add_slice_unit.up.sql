-- "piece" reads awkwardly for things naturally counted as slices (bread,
-- cheese, deli meat) -- formatIngredientLine pluralizes any non-"piece"
-- unit normally, so "2 slices bread" reads correctly where "2 piece bread"
-- wouldn't.
INSERT INTO units (name, abbreviation, unit_type, conversion_to_base) VALUES
  ('slice', 'slice', 'count', 1);
