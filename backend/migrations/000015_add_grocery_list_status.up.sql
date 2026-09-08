ALTER TABLE grocery_lists
  ADD COLUMN status text NOT NULL DEFAULT 'unresolved' CHECK (status IN ('unresolved', 'approved')),
  ADD COLUMN approved_at timestamptz;
