# Billing

How NEXIQ bills (ADR 0014, ADR 0019):
- plans in the platform console, with their limits copied onto each organization;
- self-serve plans through the installation's provider: **payments.lk** in rupees (production), or
  Stripe;
- manual plans invoiced by sales;
- dunning that pauses changes but never blanks screens.

**A card comes first.** A new self-serve organization is `pending`: it claims no screen until checkout
has saved a card. Its trial (the plan's `trial_days`) starts then, with at most the platform's
**trial screens** (Plans → Trials and the mobile app; default 1), because the screens are ours. The
card is charged when the trial ends.

## Setting up payments.lk

Do this once per environment: staging with a sandbox key (`sk_test_…`), production with the live
one. Card saving needs Payable's **Advanced plan** on the live account.

1. **Keys.** In the payments.lk dashboard, **Developers**: copy the secret key.
2. **Webhook.** Add the endpoint `https://api.<domain>/v1/billing/paymentslk/webhook`
   (`https://api.nexiqcloud.com/…` in production) with these events:
   - `customer.subscription.created`, `customer.subscription.updated`, `customer.subscription.deleted`;
   - `customer.subscription.paused`, `customer.subscription.resumed`;
   - `invoice.paid`, `invoice.payment_failed`;
   - `card.saved`.

   Copy its signing secret (`whsec_…`).
3. **Billing portal.** Allow updating the card, cancelling, and switching between the plans' prices.
4. **Secrets and settings.** Set these:
   - `NEXIQ_BILLING_PROVIDER=paymentslk` and `NEXIQ_BILLING_CURRENCY=lkr`;
   - `NEXIQ_PAYMENTSLK_SECRET_KEY` and `NEXIQ_PAYMENTSLK_WEBHOOK_SECRET`, through the secret manager
     (Helm: `billing.provider: paymentslk`, `billing.currency: lkr`), or the compose `.env`.

   Production refuses a test key, and staging a live one.
5. **Plans.** In the platform console, **Plans → New plan**:
   - billing **payments.lk**, an amount in rupees, monthly or yearly, the screen limit, and trial days;
   - turn **self-serve** on.

   Saving it makes the price on payments.lk. Nobody copies a price id by hand.
6. **The app.** Under **Trials and the mobile app**, choose where the app may sell plans. It starts as
   Android on, iOS off. With a platform off, its app shows the plan and points to the web.

**Changing a price.** payments.lk prices can't be edited: a new amount or interval on a plan makes a
new price, and new subscribers get it. Existing ones keep theirs until you open the plan and press
**Move subscribers to the current price**. They pay it from their next period, with nothing
prorated, and the move is audited.

### The sandbox drill

Run it on staging before go-live, and after any change to billing. It is the part of the contract
test (`cloud/internal/billing/paymentslk/contract_test.go`, run in CI when the secret
`PAYMENTSLK_TEST_KEY` is set) that needs a person.

1. Sign up a new organization. Claiming a screen should answer "Add a card to start your free trial".
2. **Start free trial**, and pay with a test card that approves (expiry **01/39**). Back on Billing,
   the trial shows with its end date, and one screen can be claimed but not a second.
3. In the payments.lk sandbox, advance the subscription's test clock past the trial
   (`POST /v1/testClocks/advance`, `seconds: 15*86400`). The card is charged, the organization is
   active, and the plan's screen limit applies. The invoice is under **Invoices**.
4. Change the card to one that declines (expiry **05/39**) in **Manage payment**, and advance a month.
   The organization is **overdue**.
5. Pay from the portal with the approving card. It is active again.
6. Repeat 2 from the Android app. The browser sheet returns to the app, and Billing shows the trial
   without a refresh.
7. Cancel in the portal. It ends with the period.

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
SELECT slug, plan, billing_status, past_due_since, trial_ends_at, billing_provider,
       billing_customer_id, billing_subscription_id, billed_quantity, mrr_cents, billing_synced_at
FROM organizations WHERE slug = 'acme';
```

**Webhooks that were not applied** keep the reason:

```sql
SELECT provider, id, type, received_at, processed_at, error FROM billing_events
WHERE error IS NOT NULL OR processed_at IS NULL ORDER BY received_at DESC LIMIT 20;
```

- `processed_at` null for minutes: the `billing_event` job is retrying (the provider unreachable,
  the key wrong). The worker logs `fetch subscription`.
- A webhook that never arrived is picked up from the provider's event log by the 15-minute reconcile
  (payments.lk). Its cursor is in `billing_event_cursors`.
- `pending` with a subscription: payments.lk has the subscription but no card yet (the customer left
  checkout). Nothing is lent until the card is saved.
- `no organization is <provider> customer …`: a subscription made outside NEXIQ, or for a customer
  from another environment.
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
