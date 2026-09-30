# 0014 — Billing: plans as data, entitlements per organization, Stripe as the source of truth, signage-aware dunning

Status: Accepted · Date: 2026-09-27

## Context

Before P9 an organization's plan was a label. Nothing limited screens or seats, nothing charged, and
only platform staff could create an organization. The product is sold two ways:

- **Self-serve.** Anyone signs up on `app.`, trials, and pays by card per screen.
- **Sales-led.** Staff create enterprise organizations on contracts invoiced outside the product.

Signage also has a constraint most SaaS billing does not: a screen in a restaurant or a shop must
never go blank because an invoice failed. The venue's customers see the screen, not the person who
forgot to update a card.

## Decision

**Plans are data.** A `plans` table (no tenant data, no RLS) holds each plan's billing kind
(`stripe` or `manual`), whether it is offered at signup, its Stripe price and display amount, its
limits (screens, seats, storage; `NULL` is unlimited), its features and trial length. Staff edit it
in the platform console. Enterprise deals are extra `manual` plans.

**Entitlements are copied onto the organization** when a plan is assigned (`device_limit`,
`seat_limit`, `storage_quota_bytes`, `plan_features`). Editing a plan never changes what existing
customers bought; staff re-apply a plan to an organization on purpose, and may override any limit
for one organization.

**Limits are checked with the organization row locked** (`SELECT … FOR NO KEY UPDATE`) in the
transaction that adds the screen or seat, so two concurrent claims cannot both take the last slot.
`NO KEY UPDATE` leaves foreign-key checks from other tables unblocked. A refusal is `402 plan_limit`;
a screen presenting a phone's claim intent past the limit gets the claim-rejected reason
`plan_limit`, which the TV and the phone explain.

**Pricing is per screen.** A Stripe subscription has one item whose quantity is the number of claimed
screens (at least one). Claims and releases schedule a coalescing River job that sets the quantity
with prorations; a 15-minute reconcile catches anything missed (a claim on another replica, a sync
coalesced while one was running).

**Stripe is the source of truth for subscriptions.** Webhooks are verified by hand (`Stripe-Signature`
v1, five-minute tolerance), stored once in `stripe_events` (Stripe's id is the key) and queued in the
same transaction. The job never trusts the payload's object: it re-fetches the subscription and
applies what Stripe says now. Duplicates and out-of-order deliveries therefore change nothing. A
subscription is applied only to the organization that is its Stripe customer. A subscription paying
another plan's price (a change in the Customer Portal) moves the organization to that plan.

**The client is ours**, not stripe-go: six calls, form-encoded, a pinned `Stripe-Version`, behind a
`Provider` interface. Tests use an in-memory fake that can also produce signed webhooks; CI runs the
real client against `stripe-mock`, which checks each request against Stripe's API description.

**Trials need no card.** A self-serve organization starts `trialing` for its plan's trial days,
capped at three screens until it subscribes. Checkout carries the remaining trial into Stripe
(`trial_end`), so nobody trials twice. A trial that ends without a subscription starts dunning.

**Dunning never blanks screens.** The clock is `past_due_since` (Stripe `past_due`, `unpaid`,
`canceled`, or an ended trial; for manual plans, staff):

| Day | Stage | Effect |
|---|---|---|
| 0 | overdue | a banner for every member |
| 14 | locked | editing refused: content, publishing, uploads, claiming screens (`402 payment_required`) |
| 30 | frozen | also screen settings, commands other than reboot and identify, team and workspace changes |

Reading, billing, the account, removing members and releasing screens are allowed at every stage,
and everything devices call keeps working. Each operation declares the stage it stops at in the
authorization policy (`Rule.UnpaidFrom`), so the golden policy file shows it.

**Signup** stores a pending signup that reserves its slug for 24 hours and mails a link; an address
that already has an account is emailed instead, with the same response, so signup reveals nothing.
Following the link creates the account, the organization, the owner membership and a
`terms_acceptances` record, then hands off to the new host, where the owner sets up the second
factor every owner needs before any session exists. Cloudflare Turnstile is verified server-side;
the public host's CSP admits it and no other host's does.

## Consequences

- Staff must put a Stripe price on each self-serve plan before checkout works
  (`docs/runbooks/billing.md`). Seeded prices are placeholders.
- A plan change for one customer is explicit: the console re-applies the plan. Bulk re-pricing is a
  script, not a side effect.
- One billing currency per installation (`NEXIQ_BILLING_CURRENCY`); MRR sums it without conversion.
- An organization that stops paying keeps playing its last content indefinitely. That is the product
  decision; the lever is its account being deleted by staff, which returns its screens to inventory.
- Stripe outages delay subscription changes (the jobs retry) but never block the product: limits and
  dunning read the organization row.
