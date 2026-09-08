-- Prior rows here were ad-hoc test inserts (duplicated, incomplete), not
-- real seed data -- replace with a canonical, deduplicated set.
DELETE FROM units;

ALTER TABLE units ADD CONSTRAINT units_name_key UNIQUE (name);

INSERT INTO units (name, abbreviation, unit_type, conversion_to_base) VALUES
  ('teaspoon', 'tsp', 'volume', 4.92892),
  ('tablespoon', 'tbsp', 'volume', 14.7868),
  ('fluid ounce', 'fl oz', 'volume', 29.5735),
  ('cup', 'c', 'volume', 236.588),
  ('milliliter', 'ml', 'volume', 1),
  ('liter', 'l', 'volume', 1000),
  ('gram', 'g', 'weight', 1),
  ('kilogram', 'kg', 'weight', 1000),
  ('ounce', 'oz', 'weight', 28.3495),
  ('pound', 'lb', 'weight', 453.592),
  ('piece', 'piece', 'count', 1);
