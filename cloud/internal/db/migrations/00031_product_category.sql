-- +goose Up
-- A product can belong to a category, such as Burgers or Drinks.
-- Empty means it has none. A products layer can show one category.
SELECT set_config('app.scope', 'platform', true);

ALTER TABLE products ADD COLUMN category TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE products DROP COLUMN category;
