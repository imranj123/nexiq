# P15 — Subscriptions through payments.lk, from the web consoles and the mobile app

## Context

P9 built billing on Stripe (ADR 0014). How it works today:

- **Plans are data.** The `plans` table holds them, and each organization row copies its plan's
  limits and features. Pricing is per screen: the subscription's quantity is the number of claimed
  screens.
- **The provider.** `cloud/internal/billing.Provider` hides it. There are 7 methods; `stripe.go`
  implements them with our own REST client, and `billingtest.Fake` with an in-memory one.
- **Webhooks.** They are stored once (`stripe_events`) and queue a job. The job re-fetches the
  subscription, so processing doesn't depend on order. A reconcile job runs every 15 minutes.
- **Dunning.** `past_due_since` drives the Overdue, Locked (14 days) and Frozen (30 days) stages,
  and `authz.Rule.UnpaidFrom` turns them into 402s.
- **Org console** (`apps/admin`, `features/org/billing.tsx`). Owners redirect to a hosted checkout
  or portal with `location.assign(url)`. The strict CSP allows that, because it's a GET redirect,
  not a frame or a form post.
- **Mobile.** It has no billing screens. `src/lib/billing.ts` only shows a banner that says
  "Subscribe in Billing on the web", with no link.
- **Production.** Stripe is commented out in `deploy/environments/production.yaml`, so no
  organization is billed yet. There's nothing to migrate.

**Goal:** organizations pay a recurring subscription in LKR through **payments.lk**. They can
subscribe, change plan, update the card or cancel from:

- the org console (`<slug>.nexiqcloud.com/billing`);
- the platform console, where staff look after billing, prices and manual plans;
- the mobile app, a new Billing screen.

**Decisions made with you (2026-10-05):**

- **Stripe stays.** It's off unless configured, and can be enabled per installation.
- **Prices are per plan.** Platform admins create them in the platform console, and organization
  admins only choose a plan.
- **Paying in the app** follows the recommendation: purchasing is on a per-platform switch, on for
  Android and off for iOS at launch.
- **The merchant account is approved,** including the Advanced plan for saved cards.
- **Trials are configurable.** The default is 1 screen, and **a card is required to start one**,
  because we provide the devices.

## What payments.lk gives us (researched 2026-10-05)

Sources: <https://payments.lk/developers/guide>, `/developers/api`, `/developers/sdks`, and the
source of `@payments-lk/node` 0.4.1.

| Need | payments.lk |
|---|---|
| API | REST at `https://api.payments.lk/v1`. `Authorization: Bearer sk_test_…`/`sk_live_…`. An `Idempotency-Key` on every write, replayed for 24 h (`Idempotent-Replayed: true`). Errors: `{code, reason, message, docUrl, traceId}`. Retry only 429, 500, 503 and `idempotency_key_in_progress`, with the same key. Limit: 120 requests a minute per address |
| Go SDK | **None** (Node, PHP, React Native, iOS, Android, Flutter only). We write our own client, as we did for Stripe |
| Customers | `POST /v1/customers` `{email, name, phone, locale: en/si/ta}` returns `cus_…`. `GET /v1/customers?email=` |
| Prices | `POST /v1/prices` `{product:{name}, unitAmountCents, interval: day/week/month/year}`. **LKR only**: there is no currency field. Amounts in cents (Rs 1,450.00 = 145000) |
| Subscriptions | `POST /v1/subscriptions` `{customerId, priceId, quantity, reference, successUrl, cancelUrl, billingCycleAnchor?}` returns `{id, checkoutUrl, status}`. Also `GET`, update (`POST /v1/subscriptions/{id}` `{priceId, quantity, prorationBehavior}`), `/cancel` `{atPeriodEnd}` and `/resume`. Statuses: incomplete, incomplete_expired, trialing, active, past_due, unpaid, paused, canceled. Fields: `currentPeriodEnd`, `cancelAtPeriodEnd`, `trialEnd`, `items[].price.id`, `quantity`. There's **no metadata**, so we use `reference` = org id plus the customer id |
| Renewals | Automatic, with retries on days 1, 3, 7 and 14 |
| Card on file | Hosted checkout, so card data never touches us. **Saving cards (needed for recurring charges) needs Payable's Advanced plan for live** |
| Portal | `POST /v1/billingPortal/sessions` `{customerId, returnUrl}` returns a `url` valid for 1 h: change plan, card, pause, cancel |
| Invoices | `GET /v1/invoices?customerId=` with `number`, `status`, `totalCents` and `hostedInvoiceUrl` |
| Webhooks | Header `payments-signature: t=<unix>,v1=<hex HMAC-SHA256(secret, "t.rawBody")>`, tolerance 300 s, secret `whsec_…`. Body `{id, object:"event", type, mode, created, data}`. Events: `customer.subscription.created/updated/deleted`, `invoice.paid`, `invoice.payment_failed`, `payment.succeeded/failed`, `card.saved`, `card.expiring` |
| Catching up | `GET /v1/events?since=…&type=…` returns the same shape a webhook delivers |
| Sandbox | `sk_test_` keys. Test cards: expiry 01/39 approves, 05/39 declines. `POST /v1/testClocks/advance` `{subscriptionId, seconds}` simulates renewals |
| Mobile | Hosted pages in the system browser sheet: `ASWebAuthenticationSession` on iOS, Custom Tabs on Android, `expo-web-browser` in React Native. The outcome returns through an app URL scheme (`myapp://payments-lk/return`) |

The model matches Stripe's closely: customer, price, subscription with quantity, hosted checkout,
portal and signed webhooks. So `billing.Provider` fits, once its Stripe-specific names are made
neutral.

## Design

### 1. One provider per installation; Stripe stays

There is one currency per installation (ADR 0014), and payments.lk is LKR only. So an installation
bills through **either** Stripe **or** payments.lk, chosen by `NEXIQ_BILLING_PROVIDER`
(`stripe` | `paymentslk`). Production uses `paymentslk` with `NEXIQ_BILLING_CURRENCY=lkr`. The
Stripe code stays, behind the same interface, and is enabled by configuration alone. Its tests keep
running.

### 2. Neutral names (migration 00030)

| Today | After |
|---|---|
| `organizations.stripe_customer_id` / `_subscription_id` / `_item_id` | `billing_customer_id` / `billing_subscription_id` / `billing_item_id`, plus `billing_provider` |
| `plans.stripe_price_id`, `CHECK billing IN ('stripe','manual')` | `provider_price_id` (unique per provider), `CHECK billing IN ('stripe','paymentslk','manual')` |
| `stripe_events` | `billing_events (provider, event_id)`, primary key on both |
| `StatusFromStripe`, `PlanByStripePrice`, `RecordStripeEvent`, the `stripe_event` job | `StatusFrom(provider, …)`, `PlanByProviderPrice`, `RecordBillingEvent`, a `billing_event` job |

- The migration renames in place. It's a zero-row change in production; dev and staging data
  carries over.
- The `self_serve` CHECK becomes "self-serve plans have a provider price".

### 2a. Prices per plan, created in the platform console

Plans are flat-priced. A plan has a monthly or yearly price in LKR, and its limits, `device_limit`
among them, cap what an organization may claim. The subscription's quantity is always 1. The
per-screen quantity sync (`SyncQuantity`, quantity drift in reconcile) is skipped for flat plans.
A `plans.pricing` column holds `flat` or `per_screen`, and Stripe plans keep `per_screen`.

- **Creating a plan.** A platform admin creates a self-serve plan with its name, LKR amount,
  interval, limits, features and trial settings. The cloud creates the payments.lk product and
  price (`POST /v1/prices` `{product:{name}, unitAmountCents, interval}`) and stores its id as
  `provider_price_id`. Nobody pastes provider ids by hand.
- **Changing the amount.** Prices can't be edited on payments.lk, so a change makes a new price,
  and the old one is deactivated for new subscriptions. Existing subscribers keep the old price
  until staff run **Move subscribers to the new price** (`POST /v1/subscriptions/{id}`
  `{priceId, prorationBehavior: none}`, so it applies from the next period). That is an explicit
  action, audited.
- **Retiring a plan** archives the price and the plan. Subscribers keep it until they change plan.
- **Org admins and owners** only choose among self-serve plans. The org console never creates or
  prices plans; that stays platform-admin only in authz.

### 2b. Trials: configurable, card required

- **Settings.** The platform setting `trial_screens` defaults to **1**. It replaces the
  `TrialScreens = 3` constant and is editable in the platform console. Each plan also has
  `trial_days`, which 0 turns off.
- **The card comes first.** An organization without a subscription can't claim a screen. Its
  first claim sends the owner to checkout: a subscription with `trialDays` and
  `trialEndBehavior: "cancel"`. The org is `trialing` only once payments.lk reports the
  subscription trialing with a card saved (`card.saved` or `defaultCardId`). During the trial, the
  org may claim up to `trial_screens` screens. At the trial's end, payments.lk charges the saved
  card and the plan's own limits apply.
- **To check in the sandbox (task 5):** that the hosted checkout collects a card for a trialing
  subscription. If it doesn't, fall back to:
  1. a card-saving checkout (`POST /v1/checkouts` `{saveCard: true}`, as their docs describe for
     tokenization), then
  2. `POST /v1/subscriptions` `{cardId, trialDays}`.

  The org console and the app don't change either way.
- **Signup** (`features/public/signup.tsx`) and the mobile claim flow explain it: "Add a card to
  start your free trial; you won't be charged until <date>". A `plan_limit` or `card_required`
  answer to a claim leads to checkout instead of a dead end.

### 3. `cloud/internal/billing/paymentslk`

- **Client.** Bearer auth and `Idempotency-Key` on writes. Keys are stable per intent, e.g.
  `customer-<org>`, `subscription-<org>-<plan>-<attempt>` and `quantity-<sub>-<n>-<period>`.
- **Retries.** Retry 429, 500, 503 and `idempotency_key_in_progress` with backoff, honouring
  `Retry-After`. Parse errors into `{code, reason, message, traceId}`.
- **Provider methods:**

  | Method | Calls |
  |---|---|
  | `CreateCustomer` | `POST /v1/customers` (email, name, locale) |
  | `CreateCheckout` | `POST /v1/subscriptions` (customerId, priceId, quantity 1, `trialDays` from the plan, `trialEndBehavior: "cancel"`, `reference` = org id, successUrl, cancelUrl), and returns `checkoutUrl` |
  | `CreatePortal` | `POST /v1/billingPortal/sessions` |
  | `Subscription` | `GET /v1/subscriptions/{id}` |
  | `CheckoutSubscription` | the subscription created at checkout, read from the org row (we know its id at creation) |
  | `SetQuantity` | only for `per_screen` plans (not used with flat payments.lk plans) |
| `ChangePlan` (new) | `POST /v1/subscriptions/{id}` `{priceId, prorationBehavior}`, used by staff moving subscribers; customers change plan in the portal |
| `CreatePrice` (new) | `POST /v1/prices`, for platform-console plans |
  | `CancelSubscription` | `/cancel` `{atPeriodEnd}` |

- **Status mapping:**

  | payments.lk status | Org status |
  |---|---|
  | `trialing` | trialing |
  | `active` | active |
  | `past_due`, `unpaid` | past_due (the dunning clock runs) |
  | `paused` | past_due |
  | `canceled`, `incomplete_expired` | canceled |
  | `incomplete` | not applied (as with Stripe) |

- **Webhook.** `POST /v1/billing/paymentslk/webhook`. It verifies `payments-signature` over the
  raw body (300 s), stores the event once in `billing_events`, and queues a job that re-fetches
  the subscription (by `data.id`, `data.subscriptionId`, or the org's own). The same order-free
  design as Stripe.
- **Reconcile** also reads `GET /v1/events?since=<last seen>`, which catches webhooks that never
  arrived. It keeps a cursor per provider.
- **Fake.** `billingtest.Fake` learns to produce payments.lk events and signatures. A contract
  test against the sandbox runs when `NEXIQ_TEST_PAYMENTSLK_KEY` is set. It uses test clocks to
  advance a renewal and a failed renewal (card expiry 05/39).
- **Config:**
  - `NEXIQ_BILLING_PROVIDER`.
  - `NEXIQ_PAYMENTSLK_SECRET_KEY` (`sk_live_` required in production, refused elsewhere).
  - `NEXIQ_PAYMENTSLK_WEBHOOK_SECRET` (`whsec_`, required with the key).
  - `NEXIQ_PAYMENTSLK_API_BASE` (https outside dev).
  - With `paymentslk`, the currency must be `lkr`.
  - These go into the Helm chart, its schema, the compose file and the env examples.

### 4. API changes (cloud)

- **`POST /v1/billing/checkout`** and **`/portal`** gain `return: "web" | "app"`. The cloud picks
  the return URL from an allowlist:
  - `web`: `https://<slug>.nexiqcloud.com/billing?checkout=done`;
  - `app`: `nexiq://billing/return`.

  Callers never send a URL, so this isn't an open redirect.
- **New `GET /v1/billing/invoices`** (org admins). It lists the provider's invoices: number,
  period, total, status and `hostedInvoiceUrl`. The web and the app show them without a portal
  visit.
- **`GET /v1/billing`** says which provider is used and whether self-serve checkout is available,
  so clients can hide what they can't do.
- **Authz unchanged:** checkout and portal are owner-only, billing is readable by admins, and the
  webhook is public but signed. The webhook route is added to the policy golden.
- Regenerate the OpenAPI spec and both clients.

### 5. Org console and platform console (`apps/admin`)

- **Org console, `features/org/billing.tsx`:**
  - Show prices in LKR (`formatMoney` already uses `Intl` with 2 decimals).
  - Add an **Invoices** card from the new endpoint.
  - Keep the `location.assign` redirect, which needs no CSP change.
  - Copy that says "Stripe" becomes neutral.
- **Platform console:**
  - `plans.tsx` becomes the place prices are made. Creating a plan takes the name, LKR amount,
    interval, limits, features and trial days. Saving it creates the payments.lk price; there is
    no provider-id field to fill.
  - Changing the amount explains that it makes a new price, and offers **Move subscribers**.
  - A platform setting for `trial_screens` (default 1).
  - `features/platform/billing.tsx`: shows the provider and its ids, with links to the payments.lk
    dashboard.
- **Tests:** vitest for both pages, and the CSP tests stay untouched.

### 6. Mobile: a Billing screen

- **Where.** A **Billing** row on More, visible to admins and owners. The fleet banner from
  `billingNotice` now opens it instead of pointing at the web.
- **What it shows** (Android Compose and iOS SwiftUI kit, AGENTS.md rules):
  - the plan, status, renewal date, screens billed and amount (LKR);
  - a trial or dunning banner (an `M3Banner` for Locked or Frozen);
  - the plan list with **Subscribe**, **Manage subscription** (the portal) and **Invoices**.
- **Payment.**
  - `WebBrowser.openAuthSessionAsync(url, "nexiq://billing/return")`. It is `expo-web-browser`,
    already installed, and it's what `@payments-lk/react-native` wraps, so there's no new native
    dependency.
  - On return the app polls `GET /v1/billing` (`useLiveRefresh`, every 2 s for up to 60 s) until
    the webhook has landed. Then it shows "You're subscribed".
  - Cancel and dismiss come back to the plan list.
- **Scheme.** `nexiq://billing/return` is added to the existing `nexiq` scheme. Dev builds already
  answer `nexiq-dev://`, so the cloud's allowlist takes the scheme per app environment.
- **Store policy (decided: on for Android, off for iOS at launch).** Selling a digital subscription in an app through an outside
  payment is restricted:
  - Apple: guideline 3.1.1.
  - Google Play: Payments policy.

  The screen is built so that purchasing can be switched off per platform without a release. The
  remote switch is `mobile_checkout: {android, ios}` in `GET /v1/billing`, a platform setting that
  starts as `{android: true, ios: false}`. When it's off, the
  screen shows the plan and status and says "Subscribe or change your plan on the web".

### 7. Docs and operations

- **ADR 0035:** payments.lk as a billing provider, one provider per installation. It amends
  ADR 0014.
- **Threat model:**
  - forged payments.lk webhooks (HMAC, store once, re-fetch);
  - return URLs from an allowlist only;
  - the app scheme can be claimed by another app, which is harmless: the app only re-reads
    `/v1/billing`, and nothing arrives in the return URL.
- **Subprocessors:** add payments.lk (and Payable).
- **Runbook `billing.md`:**
  - the payments.lk setup: products, LKR prices per plan, the webhook endpoint and its events, keys;
  - the sandbox test-clock drill;
  - checking an org.
- **Go/no-go:** payments.lk live mode, with the Advanced plan approved for card saving.

## Tasks (one commit each; CI green throughout)

- [x] 0. Plan, ADR 0035, threat model, subprocessors.
  - Status: done, with task 8.
- [x] 1. Cloud: neutral names, plus `plans.pricing`, the `trial_screens` platform setting
  (default 1), and claims refused with `card_required` until a subscription with a card exists.
  - Status: done.
    - Migration 00030 and its migration test.
    - `billing_events` and `platform_settings`.
    - Provider-neutral store, jobs and API.
    - Signup starts `pending`, and a claim answers `card_required` (402).
    - Every trial is capped at `trial_screens`.
    - Cloud tests pass against a local Postgres 16; the end-to-end billing test is rewritten for the card-first trial.
  - **Deviation:** migrations here are expand/contract with an N-1 gate, so 00030 *adds* the
    neutral columns (`billing_provider`, `billing_customer_id`, …, `plans.provider_price_id`) and
    copies the Stripe values, instead of renaming. The `stripe_*` columns and `stripe_events` stay
    for the previous release; a later contract migration drops them.
  - **Deviation:** a new billing status, `pending` (chose a plan, no card yet), carries the
    card-first rule. It never starts dunning.
  - **Merge order:** P14 uses migration 00029, so this needs P14 merged first (goose refuses gaps). Migration 00030 (renames, `billing_events`, CHECKs) with its
  migration test. Store and job renames, and `StatusFrom(provider)`. Stripe tests still green.
- [x] 2. Cloud: the `paymentslk` client and `Provider` (with `CreatePrice` and `ChangePlan`), the webhook verifier with tests from a
  fixed vector (cross-checked with the Node SDK's `verifyWebhookSignature`), and the fake's
  payments.lk events.
  - Status: done.
    - `billing/paymentslk`: Bearer auth and an idempotency key on every write.
    - Retries of 429, 500, 503 and `idempotency_key_in_progress` with the same key, honouring `Retry-After`.
    - Errors are kept as payments.lk sends them, `traceId` included.
    - Optional provider parts: `PriceMaker`, `PlanChanger`, `InvoiceLister`, `EventLister`.
    - The webhook verifier is checked against a vector made by `@payments-lk/node` 0.4.1.
    - The fake plays payments.lk.
  - **Finding:** payments.lk signs webhooks exactly as Stripe does (`t=…,v1=…`, HMAC-SHA256 of
    `"t.body"`, 300 s), so `billing.VerifySignature` serves both.
  - **Deviation:** `ChangePlan` is named `ChangePrice`.
  - **Deviation:** payments.lk plans must be flat. `SetQuantity` answers `ErrPerScreen`, since its
    API updates quantities per subscription, not per item.
  - **Added:** a subscription reports `HasCard` (payments.lk's `cardId`). A trial reported before
    its card is saved keeps the org `pending`, so nothing is lent without a card, whichever checkout
    path task 5 confirms.
- [x] 3. Cloud: config, wiring in `assemble.go`, the webhook route and job, the `/v1/events`
  catch-up in reconcile, and `return: web|app` with the allowlist.
  - Status: done.
    - Config: `NEXIQ_BILLING_PROVIDER`, `NEXIQ_PAYMENTSLK_SECRET_KEY` / `_WEBHOOK_SECRET` / `_API_BASE`
      and `NEXIQ_MOBILE_APP_SCHEME`. A live key is required in production, and LKR with payments.lk.
    - `POST /v1/billing/paymentslk/webhook` uses `Payments-Signature`. Only the installation's own
      provider's route is open; the other answers 503.
    - Checkout and portal take `return: web|app`. App returns go to
      `<scheme>://billing/return?checkout=done|canceled`.
    - Reconcile reads `GET /v1/events` from a per-provider cursor, with a 10-minute overlap.
    - API tests cover checkout from the app through the card to the trial, payment, the portal,
      signatures and duplicates, and a renewal failure found only in the event log.
- [x] 4. Cloud: platform plan create and update make payments.lk prices, and "move subscribers" is
  audited. `GET /v1/billing/invoices`, provider info and the `mobile_checkout` switch in
  `GET /v1/billing`. OpenAPI and clients regenerated.
  - Status: done.
    - Saving a payments.lk plan makes its price; a new amount makes a new one.
    - `POST /v1/platform/plans/{id}/move-subscribers` is platform-admin only and audited.
    - `GET /v1/billing/invoices` is for org admins.
    - `GET`/`PATCH /v1/platform/billing-settings` hold `trial_screens` and `mobile_checkout`, also
      reported in `GET /v1/billing`.
    - API tests cover each of these.
- [~] 5. Cloud: the sandbox contract test (`NEXIQ_TEST_PAYMENTSLK_KEY`):
  - a trial checkout that saves a card (choose the direct path or the fallback from §2b here);
  - the trial ending into a charge;
  - a test-clock renewal;
  - a failed renewal leading to Overdue;
  - a plan change;
  - cancel at period end.
  - Status: the automated part is written (`paymentslk/contract_test.go`): customer, price, trial
    checkout, read-back, portal, invoices, events, cancel.
    - CI runs it when the repository secret `PAYMENTSLK_TEST_KEY` is set; it skips without one.
    - **Not run yet:** no sandbox key.
  - **Manual:** the card steps (saving the card, the trial ending into a charge, a declined renewal,
    a plan change in the portal) need a person at the hosted checkout. They are the drill in
    `docs/runbooks/billing.md`.
  - **Still open:** whether checkout collects a card for a trialing subscription. The contract test
    logs it; `HasCard` keeps the org pending either way.
- [x] 6. Admin: the org billing page (LKR, invoices, neutral copy, card-first trial). The platform
  pages: plans with prices, move subscribers, the trial-screens setting, and billing.
  - Status: done.
    - Org console:
      - "Add a card to start your N-day free trial" for `pending`, with **Start free trial**;
      - flat prices in LKR;
      - an Invoices card linking to payments.lk;
      - a banner across the console for `pending`.
    - Signup copy now says the card comes with the first screen.
    - Platform console:
      - payments.lk as a billing kind, its price shown read-only and made on save;
      - **Move subscribers to the current price**;
      - a card for trial screens and where the app may buy.
    - Vitest: 183 pass. tsc, eslint and prettier are clean. Vitest, tsc, eslint, prettier.
- [x] 7. Mobile: `src/lib/billing` API and hooks, the Billing screen (Android, iOS, web fallback),
  the More row, the banner link, the auth session and polling. Jest, tsc, palette, and a device
  run with a sandbox key.
  - Status: written and checked; **not run on a device.**
    - The `billing` route, with Android (connected Material 3 cards), iOS (SwiftUI cards, with
      a `parity.ts` entry) and web views.
    - Billing shows:
      - the plan and where it stands ("Add a card to start your 14-day free trial", the trial,
        dunning);
      - usage, plans with **Start free trial** / **Subscribe** (owners, where `mobile_checkout`
        allows), **Manage subscription**, and invoices.
    - Paying opens `WebBrowser.openAuthSessionAsync` to `<scheme>://billing/return`, then re-reads
      billing every 2 s for up to 60 s until the webhook shows, and says "Your trial has started" or
      "You're subscribed".
    - `+native-intent` sends `billing/return` to Billing.
    - Billing is a row on More (admins and owners), and the fleet's billing banner opens it (`M3Banner`
      gained `actionLabel`).
    - Four new icons, each mapped to an SF Symbol.
    - tsc 0, jest 122 pass, the palette check and eslint are clean.
  - **Open:** the device run with a sandbox key (the drill's step 6).
  - **Changed with you (2026-10-06):** the app shows **only the current plan**. Plans are changed in
    the org console on the web: `GET /v1/billing` gives `console_url`, and the plan card opens it.
    - Paying stays in the app for owners, where `mobile_checkout` allows:
      - **Add card and start trial** (checkout of the current plan);
      - **Pay** for each open invoice;
      - **Manage payment** (the portal).
    - Elsewhere these open the web billing page.
    - **Bill history** is its own page (`billing-history`), with every invoice to read, and Pay
      on the ones due.
- [x] 8. Deploy and docs: Helm values and schema, compose, `.env.production.example`, runbook,
  go/no-go.
  - Status: done.
    - Helm: `billing.provider`, `billing.appScheme` and their schema; `helm lint` passes, and an
      unknown provider is refused.
    - Compose and the env example; ExternalSecret entries for staging and production.
    - The runbook: setting up payments.lk, changing prices, the sandbox drill, the new SQL.
    - ADR 0035, the threat model (forged webhooks, return URLs, screens lent without a card, lost
      webhooks), subprocessors and go/no-go.

## Verification

- **Sandbox, end to end from the org console:**
  1. The first claim asks for a card. Start the trial with test card 01/39; the org is trialing,
     and can claim 1 screen but not a 2nd.
  2. Advance the clock past the trial; the card is charged, the org becomes active, and the plan's
     device limit applies.
  3. Advance the test clock a month; there's a renewal invoice in Invoices.
  4. Switch to card 05/39 and advance again; the org becomes Overdue, and Locked after 14 days
     (with a clock override).
  5. Pay from the portal; the org is active again.
- **The same from the app** on Android and iOS. Returning from the browser sheet shows the new
  status without a manual refresh, and dismissing the sheet changes nothing.
- **Webhooks:**
  - a replayed webhook is reported `duplicate`;
  - a bad signature gets 400;
  - one older than 5 minutes is refused;
  - deleting a delivered webhook from the database and running reconcile restores the state from
    `/v1/events`.
- **Return URLs:** `return=app` never produces anything but `nexiq://billing/return`, and no
  client-supplied URL is accepted.

## Decisions (confirmed 2026-10-05)

1. Stripe is kept, disabled unless configured.
2. Prices are flat per plan, created by platform admins in the platform console.
3. Paying in the app: built on both platforms behind a per-platform switch, on for Android and off
   for iOS at launch.
4. The merchant account is approved, including card saving.
5. Trials: `trial_screens` is configurable (default 1), `trial_days` is set per plan, and a card is
   required to start one.
