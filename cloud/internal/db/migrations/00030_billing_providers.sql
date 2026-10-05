-- +goose Up
-- Billing through payments.lk as well as Stripe (P15, ADR 0019).
--
-- Expand only: the previous release keeps reading and writing the stripe_*
-- columns and stripe_events, and ignores everything added here. This
-- release reads and writes the provider-neutral columns below, which start
-- as copies of the Stripe ones. A later release drops the Stripe-named
-- columns (contract).
SELECT set_config('app.scope', 'platform', true);

-- ── Plans ───────────────────────────────────────────────────────────────────
-- provider_price_id is the price the plan is sold with at its provider
-- (billing names the provider). pricing: per_screen bills one unit per
-- claimed screen (Stripe plans from P9); flat bills the plan's price, and
-- its device_limit caps the screens.
ALTER TABLE plans
    ADD COLUMN provider_price_id TEXT,
    ADD COLUMN pricing TEXT NOT NULL DEFAULT 'per_screen' CHECK (pricing IN ('per_screen', 'flat'));

UPDATE plans SET provider_price_id = stripe_price_id WHERE stripe_price_id IS NOT NULL;

CREATE UNIQUE INDEX plans_provider_price ON plans (billing, provider_price_id) WHERE provider_price_id IS NOT NULL;

ALTER TABLE plans DROP CONSTRAINT plans_billing_check,
    ADD CONSTRAINT plans_billing_check CHECK (billing IN ('stripe', 'paymentslk', 'manual'));
ALTER TABLE plans DROP CONSTRAINT plans_check,
    ADD CONSTRAINT plans_check CHECK (billing <> 'manual' OR NOT self_serve);

-- ── Organizations ───────────────────────────────────────────────────────────
-- pending: chose a self-serve plan and has not added a card yet. Its trial
-- starts when the provider has a card (a trialing subscription).
ALTER TABLE organizations DROP CONSTRAINT organizations_billing_status_check,
    ADD CONSTRAINT organizations_billing_status_check
        CHECK (billing_status IN ('none', 'pending', 'trialing', 'active', 'past_due', 'canceled'));

ALTER TABLE organizations
    ADD COLUMN billing_provider        TEXT CHECK (billing_provider IN ('stripe', 'paymentslk')),
    ADD COLUMN billing_customer_id     TEXT,
    ADD COLUMN billing_subscription_id TEXT,
    ADD COLUMN billing_item_id         TEXT;

UPDATE organizations
   SET billing_provider = 'stripe', billing_customer_id = stripe_customer_id,
       billing_subscription_id = stripe_subscription_id, billing_item_id = stripe_item_id
 WHERE stripe_customer_id IS NOT NULL OR stripe_subscription_id IS NOT NULL;

CREATE UNIQUE INDEX organizations_billing_customer
    ON organizations (billing_provider, billing_customer_id) WHERE billing_customer_id IS NOT NULL;
CREATE UNIQUE INDEX organizations_billing_subscription
    ON organizations (billing_provider, billing_subscription_id) WHERE billing_subscription_id IS NOT NULL;

-- ── Webhook events, from any provider ──────────────────────────────────────
-- Each event once per provider, however often it is delivered. Not tenant
-- data: an event is resolved to an organization when processed.
CREATE TABLE billing_events (
    provider     TEXT NOT NULL CHECK (provider IN ('stripe', 'paymentslk')),
    id           TEXT NOT NULL,
    type         TEXT NOT NULL,
    created      TIMESTAMPTZ NOT NULL,
    livemode     BOOLEAN NOT NULL,
    payload      JSONB NOT NULL,
    received_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    processed_at TIMESTAMPTZ,
    error        TEXT,
    PRIMARY KEY (provider, id)
);
CREATE INDEX billing_events_received ON billing_events (received_at);

INSERT INTO billing_events (provider, id, type, created, livemode, payload, received_at, processed_at, error)
SELECT 'stripe', id, type, created, livemode, payload, received_at, processed_at, error FROM stripe_events;

-- How far reconcile has read a provider's event log, so a webhook that never
-- arrived is still applied.
CREATE TABLE billing_event_cursors (
    provider   TEXT PRIMARY KEY CHECK (provider IN ('stripe', 'paymentslk')),
    seen_until TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ── Platform settings ───────────────────────────────────────────────────────
-- Values staff change in the platform console (trial_screens,
-- mobile_checkout). A missing key takes the default in code.
CREATE TABLE platform_settings (
    key        TEXT PRIMARY KEY CHECK (key ~ '^[a-z][a-z0-9_]{1,62}$'),
    value      JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by TEXT
);

-- +goose Down
DROP TABLE platform_settings;
DROP TABLE billing_event_cursors;
DROP TABLE billing_events;
DROP INDEX organizations_billing_subscription;
DROP INDEX organizations_billing_customer;
ALTER TABLE organizations
    DROP COLUMN billing_item_id,
    DROP COLUMN billing_subscription_id,
    DROP COLUMN billing_customer_id,
    DROP COLUMN billing_provider;
UPDATE organizations SET billing_status = 'none' WHERE billing_status = 'pending';
ALTER TABLE organizations DROP CONSTRAINT organizations_billing_status_check,
    ADD CONSTRAINT organizations_billing_status_check
        CHECK (billing_status IN ('none', 'trialing', 'active', 'past_due', 'canceled'));
DELETE FROM plans WHERE billing = 'paymentslk';
ALTER TABLE plans DROP CONSTRAINT plans_check,
    ADD CONSTRAINT plans_check CHECK (billing = 'stripe' OR NOT self_serve);
ALTER TABLE plans DROP CONSTRAINT plans_billing_check,
    ADD CONSTRAINT plans_billing_check CHECK (billing IN ('stripe', 'manual'));
DROP INDEX plans_provider_price;
ALTER TABLE plans DROP COLUMN pricing, DROP COLUMN provider_price_id;
