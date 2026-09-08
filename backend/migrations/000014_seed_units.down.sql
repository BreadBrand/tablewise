DELETE FROM units WHERE name IN (
  'teaspoon', 'tablespoon', 'fluid ounce', 'cup', 'milliliter', 'liter',
  'gram', 'kilogram', 'ounce', 'pound', 'piece'
);

ALTER TABLE units DROP CONSTRAINT units_name_key;
