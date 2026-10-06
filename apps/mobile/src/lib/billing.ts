import type { Billing, BillingPlan, Invoice } from "@/lib/api";

/** What an organization's billing state looks like to the app. */
export interface BillingState {
  dunning: string;
  status: string;
  trial_ends_at?: string;
  locks_at?: string;
}

const DAY = 24 * 60 * 60 * 1000;

/**
 * The line the fleet shows when a card is needed, payment is late or the
 * trial is ending, or undefined. Screens keep playing in every case; the
 * app says so. The banner opens Billing.
 */
export function billingNotice(billing: BillingState | undefined, now = Date.now()): string | undefined {
  if (!billing) return undefined;
  switch (billing.dunning) {
    case "overdue": {
      const day = billing.locks_at ? new Date(billing.locks_at).toLocaleDateString() : "soon";
      return `Payment is overdue. Editing pauses on ${day}; screens keep playing.`;
    }
    case "locked":
      return "Payment is late, so editing is paused. Screens keep playing. An owner can settle it in Billing.";
    case "frozen":
      return "Payment is late, so changes are paused. Screens keep playing. An owner can settle it in Billing.";
  }
  if (billing.status === "pending") return "Add a card in Billing to start your free trial and add screens.";
  if (billing.status === "trialing" && billing.trial_ends_at) {
    const left = Math.ceil((new Date(billing.trial_ends_at).getTime() - now) / DAY);
    if (left <= 0) return "The trial has ended. Check your plan in Billing.";
    if (left <= 3) return `The trial ends in ${left} day${left === 1 ? "" : "s"}; your card is charged then.`;
  }
  return undefined;
}

/** A short title for the billing notice, naming the situation the notice explains. */
export function billingNoticeTitle(billing: BillingState | undefined, now = Date.now()): string | undefined {
  if (!billingNotice(billing, now) || !billing) return undefined;
  switch (billing.dunning) {
    case "overdue":
      return "Payment is overdue";
    case "locked":
    case "frozen":
      return "Payment is late";
  }
  if (billing.status === "pending") return "Start your free trial";
  if (billing.trial_ends_at && new Date(billing.trial_ends_at).getTime() <= now) return "Your trial has ended";
  return "Your trial ends soon";
}

/** An amount in a currency's minor unit, as people read it: LKR 4,500, $20. */
export function formatMoney(cents: number, currency: string): string {
  const whole = cents % 100 === 0;
  try {
    return new Intl.NumberFormat(undefined, {
      style: "currency",
      currency: currency.toUpperCase(),
      minimumFractionDigits: whole ? 0 : 2,
      maximumFractionDigits: 2,
    }).format(cents / 100);
  } catch {
    return `${currency.toUpperCase()} ${(cents / 100).toFixed(whole ? 0 : 2)}`;
  }
}

/** What a plan costs, in a line: "LKR 4,500 a month", or per screen. */
export function planPrice(p: BillingPlan): string {
  if (p.billing === "manual") return "Contracted";
  const amount = formatMoney(p.unit_amount_cents, p.currency);
  return p.pricing === "flat" ? `${amount} a ${p.interval}` : `${amount} per screen a ${p.interval}`;
}

/** The add-card button: the card-first trial, or a plain subscription. */
export function addCardLabel(b: Billing): string {
  return b.plan_detail.trial_days > 0 ? "Add card and start trial" : "Add card and subscribe";
}

/** Whether there is a bill to pay now: dunning, or an open invoice. */
export function owesNow(b: Billing, invoices: { status: string }[]): boolean {
  return b.dunning !== "good" || invoices.some((i) => i.status === "open");
}

/** Whether it is subscribed (a card is behind it), not merely started. */
export function isSubscribed(b: Billing): boolean {
  return !!b.subscription.id && b.status !== "canceled" && b.status !== "pending";
}

/**
 * Whether this phone may take a payment: online payment is set up, and the
 * platform allows the app to (App Store and Play rules differ; staff switch
 * it in the platform console). Elsewhere payments are on the web.
 */
export function canPayHere(b: Billing, platform: string): boolean {
  // A cloud from before P15 says nothing about the app: no payments here.
  if (!b.available || !b.mobile_checkout) return false;
  if (platform === "ios") return b.mobile_checkout.ios;
  if (platform === "android") return b.mobile_checkout.android;
  return false;
}

/** The headline of where it stands, for the Billing screen. */
export function billingStanding(b: Billing, now = Date.now()): { title: string; body: string } | undefined {
  switch (b.dunning) {
    case "overdue":
      return { title: "Payment is overdue", body: "Everything works for now. Settle the bill to keep editing." };
    case "locked":
      return { title: "Editing is paused", body: "Payment is more than 14 days late. Screens keep playing." };
    case "frozen":
      return { title: "Changes are paused", body: "Payment is more than 30 days late. Screens keep playing." };
  }
  if (b.status === "pending") {
    const days = b.plan_detail.trial_days;
    return {
      title: days > 0 ? `Add a card to start your ${days}-day free trial` : "Add a card to subscribe",
      body: `Screens can be added once a card is on file. You won't be charged ${
        days > 0 ? "until the trial ends" : "until you subscribe"
      }.`,
    };
  }
  if (b.status === "trialing" && b.trial_ends_at) {
    const day = new Date(b.trial_ends_at).toLocaleDateString(undefined, { dateStyle: "medium" });
    const left = Math.ceil((new Date(b.trial_ends_at).getTime() - now) / DAY);
    return {
      title: left > 0 ? `Trial until ${day}` : "The trial has ended",
      body: `The trial lends up to ${b.entitlements.device_limit ?? "the plan's"} screens. Your card is charged when it ends.`,
    };
  }
  return undefined;
}

/** What a claim refused for billing says, and whether Billing helps. */
export function claimRefusal(code: string | undefined): string | undefined {
  if (code === "card_required") return "Add a card in Billing to start your free trial, then add the screen.";
  if (code === "plan_limit") return "Your plan's screens are all in use. Check your plan in Billing.";
  return undefined;
}

/**
 * Waits for a checkout or portal visit to show: the provider tells the
 * cloud by webhook, a moment after the browser closes. It re-reads billing
 * every interval until something changed, or the time is up, and returns
 * the latest.
 */
export async function waitForBilling(
  before: Billing,
  read: () => Promise<Billing>,
  { interval = 2000, timeout = 60_000, sleep = (ms: number) => new Promise((r) => setTimeout(r, ms)) } = {},
): Promise<{ billing: Billing; changed: boolean }> {
  const key = (b: Billing) =>
    [b.status, b.plan, b.subscription.id ?? "", b.subscription.cancel_at_period_end, b.dunning].join("|");
  const was = key(before);
  let latest = before;
  for (let waited = 0; waited < timeout; waited += interval) {
    await sleep(interval);
    try {
      latest = await read();
    } catch {
      continue;
    }
    if (key(latest) !== was) return { billing: latest, changed: true };
  }
  return { billing: latest, changed: false };
}

/** What to say once a checkout showed. */
export function checkoutDone(after: Billing): string | undefined {
  if (after.status === "trialing") return "Your trial has started.";
  if (after.status === "active") return "You're subscribed.";
  // Back from the payment page without a card: say so, not "updated".
  if (after.status === "pending") return "No card was added yet. Your trial starts once you add one.";
  return undefined;
}

/** The app's URL scheme the provider sends the browser back to. */
export function returnScheme(schemes: string | string[] | undefined): string {
  const list = Array.isArray(schemes) ? schemes : schemes ? [schemes] : [];
  return list.includes("nexiq") ? "nexiq" : (list[0] ?? "nexiq");
}

/** Billing's state in a line, for its row on More. */
export function billingCaption(billing: BillingState | undefined): string {
  if (!billing) return "Plan, payment and invoices";
  if (billing.dunning === "locked" || billing.dunning === "frozen") return "Payment is late";
  if (billing.dunning === "overdue") return "Payment is overdue";
  switch (billing.status) {
    case "pending":
      return "Add a card to start your trial";
    case "trialing":
      return billing.trial_ends_at
        ? `Trial until ${new Date(billing.trial_ends_at).toLocaleDateString(undefined, { dateStyle: "medium" })}`
        : "Trial";
    case "active":
      return "Paid up";
    case "canceled":
      return "Canceled";
  }
  return "Plan, payment and invoices";
}

/** An invoice's status, as people read it. */
export function invoiceStatus(status: string): string {
  switch (status) {
    case "paid":
      return "Paid";
    case "open":
      return "Due";
    case "void":
      return "Void";
    case "uncollectible":
      return "Unpaid";
  }
  return "Draft";
}

/** A date, as the billing screens show it: "5 Oct 2026". */
export function billingDay(iso?: string): string {
  return iso ? new Date(iso).toLocaleDateString(undefined, { dateStyle: "medium" }) : "—";
}

/** An invoice's line: "LKR 4,500 · NX-0001", then "5 Oct 2026 · Paid". */
export function invoiceLines(inv: Invoice): { title: string; caption: string } {
  return {
    title: `${formatMoney(inv.total_cents, inv.currency)} · ${inv.number || "Invoice"}`,
    caption: `${billingDay(inv.created_at)} · ${invoiceStatus(inv.status)}`,
  };
}

/**
 * The org console's billing page: what the cloud says (console_url), or, from
 * a cloud that predates it, the organization's host beside the API's
 * (api.nexiqcloud.com → acme.nexiqcloud.com). Undefined when neither is known
 * (a local cloud by address).
 */
export function consoleBillingURL(consoleURL: string | undefined, apiURL: string, slug: string | undefined): string | undefined {
  if (consoleURL) return consoleURL;
  if (!slug) return undefined;
  try {
    const u = new URL(apiURL);
    if (!u.hostname.startsWith("api.")) return undefined;
    return `${u.protocol}//${slug}.${u.hostname.slice(4)}/billing`;
  } catch {
    return undefined;
  }
}
