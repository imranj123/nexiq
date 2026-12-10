-- name: ListProducts :many
SELECT * FROM products
WHERE org_id = @org_id
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (updated_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::text))
ORDER BY updated_at DESC, id DESC
LIMIT @lim;

-- name: GetProduct :one
SELECT * FROM products WHERE org_id = @org_id AND id = @id;

-- name: LockProduct :one
SELECT * FROM products WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: ProductByExternal :one
SELECT * FROM products
WHERE org_id = @org_id AND external_source = @external_source AND external_id = @external_id;

-- name: ProductsByIDs :many
SELECT * FROM products WHERE org_id = @org_id AND id = ANY(@ids::text[]);

-- name: InsertProduct :one
INSERT INTO products (
    org_id, id, name, description, price_cents, currency, compare_at_cents,
    media_id, motion_id, sold_out, calories, allergens, external_source, external_id, category
) VALUES (
    @org_id, @id, @name, @description, @price_cents, @currency, @compare_at_cents,
    @media_id, @motion_id, @sold_out, @calories, @allergens, @external_source, @external_id, @category
) RETURNING *;

-- name: UpdateProduct :one
UPDATE products SET
    name = @name, description = @description, price_cents = @price_cents, currency = @currency,
    compare_at_cents = @compare_at_cents, media_id = @media_id, motion_id = @motion_id,
    sold_out = @sold_out, calories = @calories, allergens = @allergens, category = @category,
    version = version + 1, updated_at = now()
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- name: DeleteProduct :execrows
DELETE FROM products WHERE org_id = @org_id AND id = @id;

-- name: ListOffers :many
SELECT * FROM offers WHERE org_id = @org_id AND product_id = ANY(@product_ids::text[]);

-- name: UpsertOffer :one
INSERT INTO offers (org_id, id, product_id, label, kind, amount)
VALUES (@org_id, @id, @product_id, @label, @kind, @amount)
ON CONFLICT (org_id, product_id) DO UPDATE
SET label = EXCLUDED.label, kind = EXCLUDED.kind, amount = EXCLUDED.amount
RETURNING *;

-- name: DeleteOffer :exec
DELETE FROM offers WHERE org_id = @org_id AND product_id = @product_id;

-- name: GetUpsellGroup :one
SELECT * FROM upsell_groups WHERE org_id = @org_id AND product_id = @product_id;

-- name: ListUpsellGroups :many
SELECT * FROM upsell_groups WHERE org_id = @org_id AND product_id = ANY(@product_ids::text[]);

-- name: InsertUpsellGroup :one
INSERT INTO upsell_groups (org_id, id, product_id, name)
VALUES (@org_id, @id, @product_id, @name)
ON CONFLICT (org_id, product_id) DO UPDATE SET name = EXCLUDED.name
RETURNING *;

-- name: DeleteUpsellItems :exec
DELETE FROM upsell_items WHERE org_id = @org_id AND group_id = @group_id;

-- name: InsertUpsellItems :exec
INSERT INTO upsell_items (org_id, group_id, product_id, position)
SELECT @org_id, @group_id, p.id, p.position
FROM (SELECT unnest(@product_ids::text[]) AS id, unnest(@positions::int[]) AS position) AS p;

-- name: ListUpsellItems :many
SELECT * FROM upsell_items WHERE org_id = @org_id AND group_id = ANY(@group_ids::text[])
ORDER BY group_id, position;

-- name: ListMenus :many
SELECT * FROM menus
WHERE org_id = @org_id
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (updated_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::text))
ORDER BY updated_at DESC, id DESC
LIMIT @lim;

-- name: GetMenu :one
SELECT * FROM menus WHERE org_id = @org_id AND id = @id;

-- name: LockMenu :one
SELECT * FROM menus WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: MenusByIDs :many
SELECT * FROM menus WHERE org_id = @org_id AND id = ANY(@ids::text[]);

-- name: InsertMenu :one
INSERT INTO menus (org_id, id, name) VALUES (@org_id, @id, @name) RETURNING *;

-- name: UpdateMenuName :one
UPDATE menus SET name = @name, version = version + 1, updated_at = now()
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- name: UpdateMenuStyle :one
UPDATE menus SET style = @style, version = version + 1, updated_at = now()
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- name: PublishMenu :one
UPDATE menus SET status = 'published', published = @published, published_version = version,
    published_at = now(), updated_at = now()
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- name: TouchMenu :exec
UPDATE menus SET version = version + 1, updated_at = now() WHERE org_id = @org_id AND id = @id;

-- name: DeleteMenu :execrows
DELETE FROM menus WHERE org_id = @org_id AND id = @id;

-- name: ListMenuSections :many
SELECT * FROM menu_sections WHERE org_id = @org_id AND menu_id = ANY(@menu_ids::text[])
ORDER BY menu_id, position;

-- name: ListMenuItems :many
SELECT * FROM menu_items WHERE org_id = @org_id AND menu_id = ANY(@menu_ids::text[])
ORDER BY menu_id, section_id, position;

-- name: DeleteMenuSections :exec
DELETE FROM menu_sections WHERE org_id = @org_id AND menu_id = @menu_id;

-- name: InsertMenuSection :exec
INSERT INTO menu_sections (org_id, menu_id, id, name, position)
VALUES (@org_id, @menu_id, @id, @name, @position);

-- name: InsertMenuItem :exec
INSERT INTO menu_items (org_id, menu_id, section_id, id, product_id, position)
VALUES (@org_id, @menu_id, @section_id, @id, @product_id, @position);

-- name: PublishedMenusUsingProduct :many
SELECT DISTINCT m.* FROM menus m
JOIN menu_items i ON i.org_id = m.org_id AND i.menu_id = m.id
WHERE m.org_id = @org_id AND i.product_id = @product_id AND m.status = 'published';

-- name: GetCatalogSource :one
SELECT * FROM catalog_sources WHERE org_id = @org_id AND kind = @kind;

-- name: UpsertCatalogSource :one
INSERT INTO catalog_sources (org_id, id, kind, domain, token)
VALUES (@org_id, @id, @kind, @domain, @token)
ON CONFLICT (org_id, kind) DO UPDATE SET domain = EXCLUDED.domain, token = EXCLUDED.token
RETURNING *;

-- name: TouchCatalogSource :exec
UPDATE catalog_sources SET last_sync_at = now() WHERE org_id = @org_id AND kind = @kind;
