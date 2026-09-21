-- Each recipe line keeps the text the recipe actually says, independent of
-- ingredients.name (which grocery matching uses and which may later be cleaned
-- up). The backfill is a best-effort approximation: the as-typed text of
-- existing lines was never stored, so the current ingredient name is the only
-- thing to seed it with. Lines written from now on get the real text.
ALTER TABLE recipe_ingredients ADD COLUMN raw_text text;

UPDATE recipe_ingredients ri
SET raw_text = i.name
FROM ingredients i
WHERE i.id = ri.ingredient_id;

ALTER TABLE recipe_ingredients ALTER COLUMN raw_text SET NOT NULL;
