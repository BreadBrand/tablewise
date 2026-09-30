-- ReapplyVerdictsForIngredients finds every list containing an ingredient with
-- WHERE ingredient_id = ANY(...); without this it reads every row of every
-- list, and lists are never pruned.
CREATE INDEX idx_grocery_list_items_ingredient_id ON grocery_list_items(ingredient_id) WHERE is_manual = false;
