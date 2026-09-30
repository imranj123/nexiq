# Billing

How NEXIQ bills (ADR 0014): plans in the platform console, limits copied onto each organization,
Stripe subscriptions for self-serve plans billed per claimed screen, manual plans invoiced by sales,
and dunning that pauses changes but never blanks screens.

## Setting up Stripe

Do this once per environment (staging uses a test-mode account, production the live one).

1. **Products and prices.** In Stripe, create one product per self-serve plan (Standard, Pro) with a
   recurring price **per unit** (the unit is a screen), monthly or yearly, in the installation's
   currency (`billing.currency`, default `usd`).
2. **Plans.** In the platform console, **Plans**: set each self-serve plan's Stripe price
   (`price_…`), its display amount (the price's unit amount, used for display and MRR; Stripe's price
   is what is charged), limits and trial days.
3. **Customer Portal.** In Stripe, **Settings → Billing → Customer portal**: allow updating payment
   methods, viewing invoices, cancelling, and **switching plans** between the products above
   (quantity changes off: NEXIQ sets the quantity).
4. **Tax** (optional). Turn on Stripe Tax, register where you collect, then set `billing.stripeTax:
   true` in the environment's values. Checkout then collects addresses and tax ids.
5. **Webhook.** Add an endpoint `https://api.<domain>/v1/billing/stripe/webhook` with these events:
   `checkout.session.completed`, `customer.subscription.created`, `customer.subscription.updated`,
   `customer.subscription.deleted`, `invoice.paid`, `invoice.payment_failed`. Copy its signing secret.
6. **Secrets.** Put the secret key (a restricted key with write access to Customers, Checkout
   Sessions, Customer Portal, Subscriptions) and the signing secret in the cloud's secret manager, and
   map them in the environment's ExternalSecret as `NEXIQ_STRIPE_SECRET_KEY` and
   `NEXIQ_STRIPE_WEBHOOK_SECRET`. Production refuses a test key, and staging a live one.

## Turning signup on

1. Create a Cloudflare Turnstile widget for `app.<domain>`.
2. Put its secret in the secret manager as `NEXIQ_TURNSTILE_SECRET`, and set
   `billing.signup.turnstileSiteKey` and `billing.signup.enabled: true` in the environment's values.
3. When the terms change, publish them at `/terms` and bump `billing.signup.termsVersion`: every
   signup records the version it accepted (`terms_acceptances`).

Without a Turnstile secret the cloud refuses to start with signup on, outside development.

## Checking on an organization

The platform console's organization **Billing** tab shows its plan, limits and usage, the
subscription as last synced, MRR and dunning. In SQL:

```sql
SET app.scope = 'platform';
SELECT slug, plan, billing_status, past_due_since, trial_ends_at, stripe_customer_id,
       stripe_subscription_id, billed_quantity, mrr_cents, billing_synced_at
FROM organizations WHERE slug = 'acme';
```

**Webhooks that were not applied** keep the reason:

```sql
SELECT id, type, received_at, processed_at, error FROM stripe_events
WHERE error IS NOT NULL OR processed_at IS NULL ORDER BY received_at DESC LIMIT 20;
```

- `processed_at` null for minutes: the `stripe_event` job is retrying (Stripe unreachable, key
  wrong). The worker logs `fetch subscription`.
- `no organization is Stripe customer …`: a subscription made outside NEXIQ, or for a customer from
  another environment.
- `… names organization X but belongs to Y`: the subscription's metadata disagrees with its customer.
  It was not applied; investigate before correcting either in Stripe.

To **re-sync** an organization, change anything on its subscription in Stripe (or resend the latest
event from the Stripe dashboard): the job re-reads the subscription. A quantity that drifted is fixed
by the 15-minute reconcile on its own.

## Dunning

| Day | Stage | Members see | Refused |
|---|---|---|---|
| 0 | overdue | a banner | nothing |
| 14 | locked | "editing is paused" | content, publishing, uploads, claiming screens |
| 30 | frozen | "changes are paused" | also screen settings, most commands, team and workspace changes |

Screens keep playing throughout, and releasing screens, removing members and paying always work.

- **Stripe plans** leave dunning as soon as Stripe reports the subscription `active` again (the
  customer pays in the portal).
- **A trial that ended** without a subscription is overdue from the day it ended; subscribing ends it.
- **Ending dunning by hand** (a disputed invoice, a goodwill extension): the organization's Billing
  tab, **End dunning**, or set `past_due_since` to a later date to extend it. Both are audited.

## Manual (sales-led) plans

1. **Plans → New plan**, billing **Manual**, with the contract's limits.
2. On the organization's Billing tab, choose that plan, set **Status** (paid up, past due, canceled)
   and **Monthly amount** (counted in MRR), and note the contract or PO.
3. Marking it **past due** starts dunning at once, or at the date set in `past_due_since`.

## Changing prices

Editing a plan never changes existing customers:

- **The display amount or limits** of a plan apply to organizations that join it from now on. To move
  an existing customer, re-apply the plan on its Billing tab (this replaces its overrides).
- **A new Stripe price**: create it in Stripe and set it on the plan. Existing subscriptions keep their
  old price until migrated in Stripe; each subscription's price decides which plan it maps to, so
  keep the old price on an archived plan until none is left.
