CREATE TABLE units (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name text NOT NULL,
  abbreviation text,
  unit_type text NOT NULL CHECK (unit_type IN ('volume', 'weight', 'count')),
  conversion_to_base numeric NOT NULL
);
