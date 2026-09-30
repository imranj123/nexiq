-- +goose Up
-- Billing and self-serve (P9, ADR 0014).
--
-- Plans become data the platform console edits. What an organization bought
-- is copied onto its row when a plan is assigned (its entitlements), so
-- editing a plan never silently changes existing customers. Stripe is the
-- source of truth for subscriptions: webhooks are stored once each and a job
-- re-reads the subscription, so the columns below are a cache of it.
--
-- Expand only: the previous release ignores the new columns and tables.

-- ── Plans ───────────────────────────────────────────────────────────────────
CREATE TABLE plans (
    id                TEXT PRIMARY KEY CHECK (id ~ '^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$'),
    name              TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    description       TEXT NOT NULL DEFAULT '',
    -- stripe: self-serve, per-screen subscription; manual: invoiced by sales.
    billing           TEXT NOT NULL CHECK (billing IN ('stripe', 'manual')),
    -- Offered at signup and on the org console's billing page.
    self_serve        BOOLEAN NOT NULL DEFAULT false,
    stripe_price_id   TEXT UNIQUE,
    -- Per screen per interval (stripe plans), for display and MRR; Stripe's
    -- price is what is charged.
    unit_amount_cents BIGINT NOT NULL DEFAULT 0 CHECK (unit_amount_cents >= 0),
    currency          TEXT NOT NULL DEFAULT 'usd' CHECK (currency ~ '^[a-z]{3}$'),
    billing_interval  TEXT NOT NULL DEFAULT 'month' CHECK (billing_interval IN ('month', 'year')),
    -- Limits; NULL is unlimited.
    device_limit      INT CHECK (device_limit >= 0),
    seat_limit        INT CHECK (seat_limit >= 1),
    storage_bytes     BIGINT CHECK (storage_bytes >= 0),
    features          TEXT[] NOT NULL DEFAULT '{}',
    trial_days        INT NOT NULL DEFAULT 0 CHECK (trial_days BETWEEN 0 AND 90),
    sort              INT NOT NULL DEFAULT 0,
    archived_at       TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (billing = 'stripe' OR NOT self_serve)
);

-- Today's plans, with the storage allowances P8 had in code. Prices and
-- Stripe price ids are set in the platform console (docs/runbooks/billing.md).
INSERT INTO plans (id, name, description, billing, self_serve, unit_amount_cents, device_limit, seat_limit,
                   storage_bytes, trial_days, sort) VALUES
    ('standard', 'Standard', 'For a shop or a small chain.', 'stripe', true, 2000, 50, 10, 20 * 1024^3, 14, 10),
    ('pro', 'Pro', 'For networks of screens and larger teams.', 'stripe', true, 3500, 500, 50, 200 * 1024^3, 14, 20),
    ('enterprise', 'Enterprise', 'Contracted and invoiced; limits set per customer.', 'manual', false, 0, NULL, NULL,
     2 * 1024^4, 0, 30);

-- ── Organizations: entitlements and billing state ───────────────────────────
UPDATE organizations SET plan = 'standard' WHERE plan NOT IN (SELECT id FROM plans);

ALTER TABLE organizations
    ADD CONSTRAINT organizations_plan_fkey FOREIGN KEY (plan) REFERENCES plans (id),
    -- Entitlements, copied from the plan (platform admins may override).
    -- NULL is unlimited; storage_quota_bytes (P8) joins them.
    ADD COLUMN device_limit           INT CHECK (device_limit >= 0),
    ADD COLUMN seat_limit             INT CHECK (seat_limit >= 1),
    ADD COLUMN plan_features          TEXT[] NOT NULL DEFAULT '{}',
    -- none: not billed by the system (created by staff before billing, or
    -- sales-led); trialing, active, past_due, canceled: the subscription's
    -- state, or for manual plans the one staff set.
    ADD COLUMN billing_status         TEXT NOT NULL DEFAULT 'none'
        CHECK (billing_status IN ('none', 'trialing', 'active', 'past_due', 'canceled')),
    ADD COLUMN stripe_customer_id     TEXT UNIQUE,
    ADD COLUMN stripe_subscription_id TEXT UNIQUE,
    ADD COLUMN stripe_item_id         TEXT,
    ADD COLUMN trial_ends_at          TIMESTAMPTZ,
    ADD COLUMN current_period_end     TIMESTAMPTZ,
    ADD COLUMN cancel_at_period_end   BOOLEAN NOT NULL DEFAULT false,
    -- The dunning clock: day 0 a banner, day 14 editing locked, day 30
    -- content frozen. Screens keep playing throughout.
    ADD COLUMN past_due_since         TIMESTAMPTZ,
    -- The subscription's quantity as last synced: claimed screens.
    ADD COLUMN billed_quantity        INT,
    ADD COLUMN mrr_cents              BIGINT NOT NULL DEFAULT 0 CHECK (mrr_cents >= 0),
    ADD COLUMN billing_note           TEXT NOT NULL DEFAULT '',
    ADD COLUMN billing_synced_at      TIMESTAMPTZ;

-- Every organization gets its plan's entitlements. Storage allowances the
-- platform had already overridden are kept.
UPDATE organizations o SET
    device_limit = p.device_limit,
    seat_limit = p.seat_limit,
    plan_features = p.features,
    storage_quota_bytes = COALESCE(o.storage_quota_bytes, p.storage_bytes)
  FROM plans p WHERE p.id = o.plan;

CREATE INDEX organizations_trial_end ON organizations (trial_ends_at) WHERE billing_status = 'trialing';

-- A screen presenting a phone's claim intent can be refused for the plan.
ALTER TABLE claim_intents DROP CONSTRAINT claim_intents_rejected_reason_check,
    ADD CONSTRAINT claim_intents_rejected_reason_check
        CHECK (rejected_reason IN ('used', 'wrong_org', 'invalid', 'plan_limit'));

-- ── Stripe webhooks ─────────────────────────────────────────────────────────
-- Each event once (Stripe's id is the key), however often it is delivered.
-- Not tenant data: an event is resolved to an organization when processed.
CREATE TABLE stripe_events (
    id           TEXT PRIMARY KEY,
    type         TEXT NOT NULL,
    created      TIMESTAMPTZ NOT NULL,
    livemode     BOOLEAN NOT NULL,
    payload      JSONB NOT NULL,
    received_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    processed_at TIMESTAMPTZ,
    error        TEXT
);
CREATE INDEX stripe_events_received ON stripe_events (received_at);

-- ── Self-serve signup ───────────────────────────────────────────────────────
-- A signup waiting for its email to be verified. It reserves its slug until
-- it expires; nothing else exists until the link is followed.
CREATE TABLE signups (
    id              TEXT PRIMARY KEY,
    token_hash      TEXT NOT NULL UNIQUE,
    email           TEXT NOT NULL,
    name            TEXT NOT NULL,
    password_hash   TEXT NOT NULL,
    org_name        TEXT NOT NULL,
    slug            TEXT NOT NULL UNIQUE,
    plan            TEXT NOT NULL REFERENCES plans (id),
    terms_version   TEXT NOT NULL,
    ip              TEXT NOT NULL DEFAULT '',
    user_agent      TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at      TIMESTAMPTZ NOT NULL
);
CREATE INDEX signups_email ON signups (lower(email));
CREATE INDEX signups_expiry ON signups (expires_at);

-- Who accepted which terms, when and from where: kept as evidence.
CREATE TABLE terms_acceptances (
    id          TEXT PRIMARY KEY,
    org_id      TEXT NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    user_id     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    version     TEXT NOT NULL,
    accepted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ip          TEXT NOT NULL DEFAULT '',
    user_agent  TEXT NOT NULL DEFAULT ''
);
CREATE INDEX terms_acceptances_org ON terms_acceptances (org_id);
ALTER TABLE terms_acceptances ENABLE ROW LEVEL SECURITY;
ALTER TABLE terms_acceptances FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON terms_acceptances USING (tenant_visible(org_id)) WITH CHECK (tenant_visible(org_id));

-- +goose Down
UPDATE claim_intents SET rejected_reason = 'invalid' WHERE rejected_reason = 'plan_limit';
ALTER TABLE claim_intents DROP CONSTRAINT claim_intents_rejected_reason_check,
    ADD CONSTRAINT claim_intents_rejected_reason_check CHECK (rejected_reason IN ('used', 'wrong_org', 'invalid'));
DROP TABLE terms_acceptances;
DROP TABLE signups;
DROP TABLE stripe_events;
DROP INDEX organizations_trial_end;
ALTER TABLE organizations
    DROP CONSTRAINT organizations_plan_fkey,
    DROP COLUMN device_limit,
    DROP COLUMN seat_limit,
    DROP COLUMN plan_features,
    DROP COLUMN billing_status,
    DROP COLUMN stripe_customer_id,
    DROP COLUMN stripe_subscription_id,
    DROP COLUMN stripe_item_id,
    DROP COLUMN trial_ends_at,
    DROP COLUMN current_period_end,
    DROP COLUMN cancel_at_period_end,
    DROP COLUMN past_due_since,
    DROP COLUMN billed_quantity,
    DROP COLUMN mrr_cents,
    DROP COLUMN billing_note,
    DROP COLUMN billing_synced_at;
DROP TABLE plans;
