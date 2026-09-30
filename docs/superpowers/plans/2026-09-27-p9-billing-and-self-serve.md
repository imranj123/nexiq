# P9 — Billing & self-serve

Master plan: phase P9. Goal: in Stripe test mode, signup → checkout → claim 3 screens → quantity 3, with
webhooks proven against duplicate and out-of-order deliveries.

## Context (what exists after P8)

- **Plans.** `organizations.plan` is free text (`standard`, `pro`, `enterprise`). `internal/features`
  maps plans to features (none yet) and to a storage allowance; `organizations.storage_quota_bytes` is
  the platform's override. Nothing limits screens or seats.
- **Organizations** are created only by platform staff (`create-platform-org`), who invite the owner.
  `app.` serves sign-in, find-your-workspace and the legal pages; there is no signup.
- **Claims.** Every claim (code, QR link, phone claim intent redeemed by the screen) goes through
  `store.claim` in one transaction. Releases go through `UnassignDevice` and the platform's unassign.
- **Jobs.** River with a `default`, `mail` and `media` queue; `maintenance` runs every 15 minutes.
- **Compose** already runs `stripe-mock`. No Stripe code exists.

## Decisions

| Topic | Decision |
|---|---|
| Plans are data | A `plans` table (platform-owned, no RLS): name, billing (`stripe` or `manual`), `self_serve`, Stripe price id and its display amount, screen, seat and storage limits, features, trial days, archived. Migration seeds `standard`, `pro`, `enterprise` from today's code constants; `organizations.plan` becomes a foreign key. Enterprise deals are extra `manual` plans made in the platform console |
| "Locked per row" | An organization's entitlements are **copied onto its row** when a plan is assigned (`device_limit`, `seat_limit`, `storage_quota_bytes`, `plan_features`). Editing a plan never silently changes what existing customers bought; the console re-applies a plan on purpose. Platform admins may override any limit per organization. Limit checks lock the organization row (`FOR UPDATE`) in the transaction that adds the screen or seat, so two concurrent claims cannot both take the last slot |
| Limits | Screens: claimed devices (`402 plan_limit` on claim, on minting a claim intent, and a new `plan_limit` claim-rejected reason when a screen redeems one). Seats: memberships plus open invitations. Storage: unchanged, now from the row. `NULL` means unlimited |
| Pricing | Per screen per month: the Stripe subscription has one item whose **quantity is the number of claimed screens** (at least 1). Quantity syncs on claim and release through a coalescing River job, plus an hourly reconcile for anything missed |
| Trials | Self-serve organizations start `trialing` for the plan's trial days (14) **without a card**, capped at 3 screens until they subscribe. Checkout carries the remaining trial into Stripe (`trial_end`), so nobody trials twice. A trial that ends without a subscription starts the dunning clock |
| Stripe client | A small REST client of our own (`internal/billing`), form-encoded, pinned `Stripe-Version`, idempotency keys: customers, Checkout Sessions (subscription mode, automatic tax and tax-id collection when `NEXIQ_STRIPE_TAX`), Customer Portal sessions, subscriptions, subscription items. It sits behind a `Provider` interface: Go tests use an in-memory fake, and a contract test runs the real client against `stripe-mock` when `NEXIQ_TEST_STRIPE_URL` is set (CI) |
| Webhooks | `POST /v1/billing/stripe/webhook` (public, raw body, `Stripe-Signature` v1 HMAC checked by hand with a 5-minute tolerance). The event is stored in `stripe_events` (primary key = Stripe's id, so a duplicate is a no-op) and a `stripe_event` River job is enqueued in the same transaction. The job never trusts the payload's object: it **re-fetches the subscription from Stripe** and applies what it finds, so order does not matter. The subscription must belong to the organization's customer |
| Dunning | Never blanks screens. The clock is `organizations.past_due_since` (Stripe `past_due`/`unpaid`/`canceled`, or an expired trial). Day 0: a banner. Day 14: **editing locked** (content, publishing, claiming screens: `402 payment_required`). Day 30: **content frozen** (also screen settings, commands other than reboot/identify, and team changes). Reads, billing, account, releasing screens and everything devices call keep working at every stage, and a test proves the manifest and assets are still served |
| Enterprise | `manual` plans and a per-organization Billing tab in the platform console: plan, limit overrides, contracted monthly amount (counts toward MRR), and a manual past-due date |
| Signup | On `app.`: name, email, password, organization name, slug (live availability), plan, terms acceptance, Cloudflare Turnstile. It stores a **pending signup** (the slug is reserved for 24 h) and mails a verification link; an address that already has an account gets a "you already have an account" email and the same response, so nothing is enumerable. Verifying creates the account, the organization (trialing), the owner membership and the terms acceptance record, then hands off to `<slug>.` with a one-time code. Turnstile is off when no secret is configured (development), required in staging and production |
| MRR | `organizations.mrr_cents` is kept by the sync (quantity × unit amount, normalised to a month) or set by staff for manual plans. The platform dashboard shows MRR, ARR, paying, trialing and past-due counts. One billing currency (`NEXIQ_BILLING_CURRENCY`, default `usd`) |

## Tasks (one commit each; CI green throughout)

- [x] **0. Task plan.** This file.
- [x] **1. Plans and entitlements.**
  - Status:
    - Seeded prices are placeholders ($20 and $35 per screen per month) and no plan has a Stripe
      price yet: staff set both in the console before selling (docs/runbooks/billing.md).
    - A session now loads its organization with `OrgByID` rather than a nullable copy of each column
      in the session join, so billing state reaches every request.
    - Storage allowances: `NULL` is now unlimited (the enterprise plan's 2 TiB is explicit).
    - Commands refused when frozen are checked by name in the handler: `reboot` and `identify` stay
      allowed. The policy golden shows each operation's `unpaid:` stage.
    - Platform unassign and retire leave quantity to the hourly reconcile.
  - Migration `00019_billing.sql`: `plans` (seeded); organizations gain `device_limit`, `seat_limit`,
    `plan_features`, billing columns (`billing_status`, `stripe_customer_id`, `stripe_subscription_id`,
    `stripe_item_id`, `trial_ends_at`, `current_period_end`, `cancel_at_period_end`, `past_due_since`,
    `billed_quantity`, `mrr_cents`, `billing_note`); `stripe_events`; `signups`; `terms_acceptances`.
    Backfill every organization from its plan; `plan` becomes a foreign key.
  - `internal/billing`: plan and entitlement types, dunning stages, the trial cap.
  - `internal/features` reads the row's `plan_features`.
  - Limits enforced in `store.claim`, `CreateClaimIntent`, invites; `plan_limit` claim rejection in
    the device protocol (schema, `devicewire`, daemon vendor copy, player and mobile messages).
  - Platform APIs: `list-plans`, `create-plan`, `update-plan`; `get-platform-org-billing`,
    `update-platform-org-billing`; changing an organization's plan re-applies its entitlements.
  - Dunning enforcement in the authorization layer (`Rule.Paid`), `payment_required` problems.
- [x] **2. Stripe.**
  - Status:
    - The client pins `Stripe-Version: 2025-03-31.basil` and reads the billing period from the
      subscription item (where that version keeps it) or the subscription (older payloads). Invoice
      events name their subscription under `parent.subscription_details` since that version; both
      shapes are read.
    - The webhook stores the raw payload and queues `stripe_event` in the same transaction; a
      duplicate answers `{"received":true,"duplicate":true}` and queues nothing.
    - A subscription is applied only to the organization that is its Stripe customer; metadata naming
      another organization is recorded on the event as the reason it was not applied.
    - A price that belongs to another plan (changed in the Customer Portal) moves the organization to
      that plan with its entitlements. MRR is 0 while trialing or canceled.
    - River requires `running` among a unique job's states, so a claim during a running sync can be
      coalesced away: the sync re-counts after each change (up to three passes) and the reconcile runs
      every 15 minutes. A screen that claims itself with a phone's intent schedules a sync from the
      gateway.
    - CI runs the real client against `stripe-mock` (`NEXIQ_TEST_STRIPE_URL`).
    - Fixed two timing flakes CI hit: the fleet snapshot test at an hour boundary, and the hijacked
      request metric read before the server goroutine recorded it.
  - `billing.Provider`, the REST client, the fake, signature verification.
  - Config `NEXIQ_STRIPE_{SECRET_KEY,WEBHOOK_SECRET}(_FILE)`, `NEXIQ_STRIPE_API_BASE`, `NEXIQ_STRIPE_TAX`,
    `NEXIQ_BILLING_CURRENCY`.
  - Org APIs: `get-billing`, `create-checkout-session`, `create-portal-session`.
  - Webhook route, `stripe_event` and `billing_sync` jobs, hourly `billing_reconcile` (quantities,
    expired trials).
  - Tests: duplicate and out-of-order fixtures, dunning stages, quantity sync.
- [x] **3. Signup.**
  - Status:
    - Owners always need a second factor, so verifying a signup hands off to the new host with a
      one-time code whose redemption asks the owner to set up an authenticator (the same challenge a
      password sign-in gives) before any session exists. Every handoff that proved no second factor
      now goes through that step; the admin's handoff page continues on the sign-in page's MFA step.
    - Slug availability for a signup is decided when the pending signup is stored, where the same
      address's earlier signup no longer holds it; `SlugAvailable` counts open signups everywhere
      else (the platform's create-org and slug checks included).
    - Config: `NEXIQ_SIGNUP_ENABLED` (default on); Turnstile's site key and secret must be set
      together, and are required outside development while signup is on.
    - Limits: 10 signups an hour per address, 3 per email, 60 slug checks a minute per address.
  - Config `NEXIQ_TURNSTILE_{SITE_KEY,SECRET(_FILE)}`, `NEXIQ_TERMS_VERSION`; `/config.js` carries the
    site key; the `app.` CSP admits Turnstile.
  - APIs: `check-signup-slug`, `signup`, `verify-signup`; mails `signup_verify` and `signup_exists`.
  - Tests: enumeration-safe responses, slug reservation, rate limits, verify → handoff → session.
- [x] **4. Admin and mobile.**
  - Status:
    - Org console: `/billing` (admins; owners subscribe and open the portal), a banner for every
      member while payment is late or a trial ends within three days, and `plan_limit` /
      `payment_required` shown as the server's message.
    - Public: `/signup` (live address check, plan choice, terms, Turnstile) and `/signup/verify`.
      The plans come from a new public `GET /v1/signup/plans` (self-serve plans, no Stripe ids).
    - Platform: `/plans` (create, edit, archive), the organization's Billing tab (plan, limit
      overrides, manual status and amount, ending dunning, note), MRR / ARR and paying / trialing /
      past-due counts on the overview. The plan pickers read the plans from the API.
    - Mobile: the fleet shows the billing notice as a banner on Android, iOS and web; the phone's
      claim flow explains `plan_limit`. Native rendering needs a device check (Compose and SwiftUI
      pass the typecheck either way).
  - Public: signup, check-your-email and verify pages.
  - Org console: Billing page (plan, usage against limits, trial, subscription, checkout and portal),
    the dunning banner, `payment_required` and `plan_limit` messages.
  - Platform: Plans page, the organization's Billing tab, MRR/ARR on the dashboard.
  - Mobile: regenerated types, the banner, and the new errors in claim flows.
- [x] **5. Packaging, docs, end to end.**
  - Status:
    - The done-when is `TestSignupCheckoutClaimThreeScreensBillsThree`: signup → verify → MFA → checkout
      (trial carried) → signed webhook → three claims → Stripe quantity 3, then a fourth past the
      trial cap → 4. Stripe is the in-memory fake; the real client's requests are checked against
      stripe-mock in CI. A run against a real Stripe test account needs its keys (below).
    - The chart's signup stays off until an environment has a Turnstile widget; the environments carry
      the Stripe and Turnstile secret mappings commented out until the keys exist.
    - Compose leaves Stripe off (stripe-mock cannot complete a checkout); `.env.example` shows test-mode
      keys with `stripe listen`.
    - Not done here, and needing accounts: a Stripe test account's products, prices, portal and
      webhook; a Turnstile widget; a Playwright signup flow against Mailpit (the Go flow covers the
      API end to end).
  - Chart values and ExternalSecret keys, compose env for stripe-mock, CI `stripe-mock` service for the
    contract test.
  - ADR 0014 (billing model), `docs/runbooks/billing.md` (Stripe setup, webhook events, dunning,
    manual plans), README.
  - The done-when test: signup → verify → checkout → webhook → claim 3 screens → quantity 3.
