ALTER TABLE ingredient_densities
  ADD COLUMN preferred_unit_id uuid REFERENCES units(id);
