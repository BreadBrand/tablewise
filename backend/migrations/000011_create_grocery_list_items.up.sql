CREATE TABLE grocery_list_items (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  grocery_list_id uuid NOT NULL REFERENCES grocery_lists(id) ON DELETE CASCADE,
  ingredient_id uuid REFERENCES ingredients(id) ON DELETE SET NULL,
  custom_name text,
  quantity numeric NOT NULL,
  unit_id uuid REFERENCES units(id) ON DELETE SET NULL,
  is_checked boolean NOT NULL DEFAULT false,
  is_manual boolean NOT NULL DEFAULT false
);

CREATE INDEX idx_grocery_list_items_grocery_list_id ON grocery_list_items(grocery_list_id);
