-- +goose Up
-- A digital menu: products the organization sells, menus that arrange them,
-- and the offer or sold-out state a screen shows once the menu is published.
-- A menu is versioned like a playlist: the working copy is the child rows,
-- and screens keep `published` until the next publish.
SELECT set_config('app.scope', 'platform', true);

ALTER TABLE widgets DROP CONSTRAINT widgets_type_check;
ALTER TABLE widgets ADD CONSTRAINT widgets_type_check
    CHECK (type IN ('clock', 'weather', 'rss', 'text', 'webpage', 'menu'));

CREATE TABLE products (
    org_id            TEXT NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    id                TEXT NOT NULL,
    name              TEXT NOT NULL,
    description       TEXT NOT NULL DEFAULT '',
    price_cents       BIGINT NOT NULL DEFAULT 0 CHECK (price_cents >= 0),
    currency          TEXT NOT NULL DEFAULT 'GBP',
    compare_at_cents  BIGINT CHECK (compare_at_cents IS NULL OR compare_at_cents >= 0),
    media_id          TEXT,
    motion_id         TEXT,
    sold_out          BOOLEAN NOT NULL DEFAULT false,
    calories          INT CHECK (calories IS NULL OR calories >= 0),
    allergens         TEXT[] NOT NULL DEFAULT '{}',
    external_source   TEXT NOT NULL DEFAULT '',
    external_id       TEXT NOT NULL DEFAULT '',
    version           BIGINT NOT NULL DEFAULT 1,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, id),
    FOREIGN KEY (org_id, media_id) REFERENCES media_assets (org_id, id) ON DELETE SET NULL (media_id),
    FOREIGN KEY (org_id, motion_id) REFERENCES media_assets (org_id, id) ON DELETE SET NULL (motion_id)
);
CREATE UNIQUE INDEX products_external ON products (org_id, external_source, external_id)
    WHERE external_id <> '';
CREATE INDEX products_page ON products (org_id, updated_at DESC, id DESC);

CREATE TABLE menus (
    org_id            TEXT NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    id                TEXT NOT NULL,
    name              TEXT NOT NULL,
    status            TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published')),
    published         JSONB,
    published_version BIGINT,
    published_at      TIMESTAMPTZ,
    version           BIGINT NOT NULL DEFAULT 1,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, id),
    CHECK ((status = 'published') = (published IS NOT NULL AND published_version IS NOT NULL))
);
CREATE INDEX menus_page ON menus (org_id, updated_at DESC, id DESC);

CREATE TABLE menu_sections (
    org_id   TEXT NOT NULL,
    menu_id  TEXT NOT NULL,
    id       TEXT NOT NULL,
    name     TEXT NOT NULL,
    position INT NOT NULL CHECK (position >= 0),
    PRIMARY KEY (org_id, menu_id, id),
    FOREIGN KEY (org_id, menu_id) REFERENCES menus (org_id, id) ON DELETE CASCADE
);

CREATE TABLE menu_items (
    org_id     TEXT NOT NULL,
    menu_id    TEXT NOT NULL,
    section_id TEXT NOT NULL,
    id         TEXT NOT NULL,
    product_id TEXT NOT NULL,
    position   INT NOT NULL CHECK (position >= 0),
    PRIMARY KEY (org_id, menu_id, id),
    FOREIGN KEY (org_id, menu_id, section_id) REFERENCES menu_sections (org_id, menu_id, id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, product_id) REFERENCES products (org_id, id)
);
CREATE INDEX menu_items_product ON menu_items (org_id, product_id);

-- One current offer per product. amount is a percent (1-100) or minor units.
CREATE TABLE offers (
    org_id     TEXT NOT NULL,
    id         TEXT NOT NULL,
    product_id TEXT NOT NULL,
    label      TEXT NOT NULL DEFAULT '',
    kind       TEXT NOT NULL CHECK (kind IN ('percent', 'amount')),
    amount     INT NOT NULL CHECK (
        (kind = 'percent' AND amount BETWEEN 1 AND 100) OR (kind = 'amount' AND amount > 0)
    ),
    PRIMARY KEY (org_id, id),
    UNIQUE (org_id, product_id),
    FOREIGN KEY (org_id, product_id) REFERENCES products (org_id, id) ON DELETE CASCADE
);

-- Products suggested beside one product.
CREATE TABLE upsell_groups (
    org_id     TEXT NOT NULL,
    id         TEXT NOT NULL,
    product_id TEXT NOT NULL,
    name       TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (org_id, id),
    UNIQUE (org_id, product_id),
    FOREIGN KEY (org_id, product_id) REFERENCES products (org_id, id) ON DELETE CASCADE
);

CREATE TABLE upsell_items (
    org_id     TEXT NOT NULL,
    group_id   TEXT NOT NULL,
    product_id TEXT NOT NULL,
    position   INT NOT NULL CHECK (position >= 0),
    PRIMARY KEY (org_id, group_id, position),
    FOREIGN KEY (org_id, group_id) REFERENCES upsell_groups (org_id, id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, product_id) REFERENCES products (org_id, id)
);

-- A store the catalog is filled from. token is the source's secret.
CREATE TABLE catalog_sources (
    org_id       TEXT NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    id           TEXT NOT NULL,
    kind         TEXT NOT NULL CHECK (kind IN ('shopify')),
    domain       TEXT NOT NULL,
    token        TEXT NOT NULL,
    last_sync_at TIMESTAMPTZ,
    PRIMARY KEY (org_id, id),
    UNIQUE (org_id, kind)
);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['products', 'menus', 'menu_sections', 'menu_items', 'offers',
                             'upsell_groups', 'upsell_items', 'catalog_sources'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %I USING (tenant_visible(org_id)) WITH CHECK (tenant_visible(org_id))', t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE upsell_items, upsell_groups, offers, menu_items, menu_sections, menus, catalog_sources, products;
ALTER TABLE widgets DROP CONSTRAINT widgets_type_check;
ALTER TABLE widgets ADD CONSTRAINT widgets_type_check
    CHECK (type IN ('clock', 'weather', 'rss', 'text', 'webpage'));
