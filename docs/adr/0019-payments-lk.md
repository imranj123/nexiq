# 0019 — payments.lk as the billing provider, one provider per installation

Status: Accepted · Date: 2026-10-05

## Context

ADR 0014 bills self-serve organizations through Stripe, behind our own `billing.Provider` interface.
NEXIQ sells in Sri Lanka and supplies the screens itself:

- customers pay in rupees, through a local acquirer;
- organizations subscribe from the org console and from the mobile app;
- a trial must not lend screens without a card on file.

payments.lk (Payable) offers customers, prices, subscriptions with a hosted checkout, a billing portal,
invoices, an event log and signed webhooks, in LKR only. It has no Go SDK.

## Decision

**One provider per installation.** `NEXIQ_BILLING_PROVIDER` picks `paymentslk` or `stripe`. There is
one currency per installation (ADR 0014), and payments.lk is LKR only. Production uses payments.lk,
and Stripe stays behind the same interface for installations that want it.

**Our own client.** `cloud/internal/billing/paymentslk` is small and pinned to what the cloud uses.
Every write carries an idempotency key, and it retries only what payments.lk says may be retried. Its
webhooks are signed exactly like Stripe's (`t=…,v1=…`, HMAC-SHA256), so one verifier serves both. It
is checked against a vector made with payments.lk's own Node library.

**Provider-neutral data, expand-only.** Migration 00030 adds `billing_provider`,
`billing_customer_id`, `billing_subscription_id`, `billing_item_id`, `plans.provider_price_id`,
`plans.pricing`, `billing_events` and `platform_settings` beside the Stripe columns, copying their
values. A later release drops the Stripe-named ones.

**Plans are priced in the platform console.**
- payments.lk plans are flat: one price for the plan, with its screen limit.
- Saving one makes its price on payments.lk.
- A new amount is a new price, and staff move subscribers to it explicitly.

**The card comes first.**
- A new self-serve organization is `pending` and claims nothing (402 `card_required`).
- Checkout starts the subscription with the plan's trial, and the organization is `trialing` only
  once the subscription has a card (`cardId`).
- Trials lend at most `trial_screens` (a platform setting, default 1).

**Webhooks as hints, with a catch-up.** Events are stored once per provider, and a job re-fetches the
subscription, as before. The reconcile also reads payments.lk's event log, so a lost webhook is still
applied.

**The app pays through the system browser.**
- Checkout and the portal open in an authentication session (`expo-web-browser`), which returns to
  `<scheme>://billing/return`.
- Return URLs come only from a fixed list.
- Where the app may sell is a platform setting per platform. It starts on for Android and off for
  iOS, because App Store guideline 3.1.1 may require in-app purchase for digital subscriptions.

## Consequences

- payments.lk (and Payable) join the subprocessors, and its keys join the secrets to rotate.
- Per-screen billing remains for Stripe installations only.
- A store policy change needs no release: the platform setting turns app purchasing off.
- P15's migration (00030) needs P14's (00029) applied first: goose refuses gaps.
