-- Lets a merged volume+weight grocery-list line target a specific unit
-- (e.g. "keep it in cups") instead of always collapsing to grams.
ALTER TABLE ingredient_densities
  ADD COLUMN preferred_unit_id uuid REFERENCES units(id);
