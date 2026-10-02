ALTER TABLE recipe_ingredients ADD COLUMN raw_text text;

UPDATE recipe_ingredients ri
SET raw_text = i.name
FROM ingredients i
WHERE i.id = ri.ingredient_id;

ALTER TABLE recipe_ingredients ALTER COLUMN raw_text SET NOT NULL;
