import { describe, expect, it } from "@jest/globals";
import type { Billing } from "@/lib/api";
import {
  billingCaption,
  billingNotice,
  billingStanding,
  addCardLabel,
  consoleBillingURL,
  canPayHere,
  invoiceLines,
  invoiceStatus,
  owesNow,
  billingNoticeTitle,
  checkoutDone,
  claimRefusal,
  isSubscribed,
  planPrice,
  returnScheme,
  waitForBilling,
} from "../billing";

describe("billingNotice", () => {
  const now = Date.parse("2026-09-27T12:00:00Z");

  it("says nothing for an organization in good standing", () => {
    expect(billingNotice(undefined)).toBeUndefined();
    expect(billingNotice({ dunning: "good", status: "active" }, now)).toBeUndefined();
    expect(
      billingNotice({ dunning: "good", status: "trialing", trial_ends_at: "2026-10-10T00:00:00Z" }, now),
    ).toBeUndefined();
  });

  it("explains each dunning stage, and that screens keep playing", () => {
    expect(billingNotice({ dunning: "overdue", status: "past_due", locks_at: "2026-10-05T00:00:00Z" }, now)).toMatch(
      /overdue.*screens keep playing/,
    );
    expect(billingNotice({ dunning: "locked", status: "past_due" }, now)).toMatch(/editing is paused/);
    expect(billingNotice({ dunning: "frozen", status: "canceled" }, now)).toMatch(/changes are paused/);
  });

  it("counts down the last days of a trial", () => {
    expect(billingNotice({ dunning: "good", status: "trialing", trial_ends_at: "2026-09-29T00:00:00Z" }, now)).toBe(
      "The trial ends in 2 days; your card is charged then.",
    );
    expect(billingNotice({ dunning: "good", status: "trialing", trial_ends_at: "2026-09-27T00:00:00Z" }, now)).toMatch(
      /trial has ended/,
    );
  });
});

const plan = {
  id: "lk-standard",
  name: "Standard",
  description: "",
  billing: "paymentslk" as const,
  self_serve: true,
  pricing: "flat" as const,
  unit_amount_cents: 450000,
  currency: "lkr",
  interval: "month" as const,
  device_limit: 10,
  seat_limit: 5,
  storage_bytes: null,
  features: [],
  trial_days: 14,
  sort: 0,
  archived: false,
};

function billing(over: Partial<Billing> = {}): Billing {
  return {
    plan: "lk-standard",
    status: "pending",
    dunning: "good",
    plan_detail: plan,
    entitlements: { device_limit: 0, plan_device_limit: 10, seat_limit: 5, storage_bytes: null, features: [] },
    usage: { devices: 0, seats: 1, storage_bytes: 0 },
    subscription: { cancel_at_period_end: false },
    mrr_cents: 0,
    plans: [plan],
    can_manage: false,
    available: true,
    provider: "paymentslk",
    mobile_checkout: { android: true, ios: false },
    ...over,
  } as Billing;
}

describe("the card-first trial", () => {
  it("asks for a card before anything, and says when the card is charged", () => {
    const b = billing();
    expect(billingNotice(b)).toMatch(/Add a card in Billing/);
    expect(billingStanding(b)?.title).toBe("Add a card to start your 14-day free trial");
    expect(addCardLabel(b)).toBe("Add card and start trial");
    expect(addCardLabel(billing({ plan_detail: { ...plan, trial_days: 0 } }))).toBe("Add card and subscribe");
    expect(isSubscribed(b)).toBe(false);
    expect(billingCaption(b)).toBe("Add a card to start your trial");
    // A checkout started but not paid is still not a subscription.
    expect(isSubscribed(billing({ subscription: { id: "sub_1", cancel_at_period_end: false } }))).toBe(false);
    expect(isSubscribed(billing({ status: "trialing", subscription: { id: "sub_1", cancel_at_period_end: false } }))).toBe(true);
  });

  it("prices flat plans in rupees, and per-screen ones per screen", () => {
    expect(planPrice(plan)).toMatch(/4,500.* a month$/);
    expect(planPrice(plan)).not.toMatch(/per screen/);
    expect(planPrice({ ...plan, pricing: "per_screen", currency: "usd", unit_amount_cents: 2000 })).toMatch(/20 per screen a month$/);
  });

  it("takes payments only where the platform allows the app to", () => {
    expect(canPayHere(billing(), "android")).toBe(true);
    expect(canPayHere(billing(), "ios")).toBe(false);
    expect(canPayHere(billing({ mobile_checkout: { android: true, ios: true } }), "ios")).toBe(true);
    expect(canPayHere(billing({ available: false }), "android")).toBe(false);
    expect(canPayHere(billing(), "web")).toBe(false);
  });

  it("knows when a bill is due, and how to show one", () => {
    const paid = { id: "in_1", number: "NX-0001", status: "paid", total_cents: 450000, currency: "lkr", created_at: "2026-10-01T00:00:00Z" };
    expect(owesNow(billing({ status: "active" }), [paid])).toBe(false);
    expect(owesNow(billing({ status: "active" }), [{ ...paid, status: "open" }])).toBe(true);
    expect(owesNow(billing({ status: "past_due", dunning: "overdue" }), [])).toBe(true);
    expect(invoiceStatus("open")).toBe("Due");
    expect(invoiceStatus("uncollectible")).toBe("Unpaid");
    const line = invoiceLines(paid as never);
    expect(line.title).toMatch(/4,500.*· NX-0001$/);
    expect(line.caption).toMatch(/· Paid$/);
  });

  it("explains a claim refused for billing", () => {
    expect(claimRefusal("card_required")).toMatch(/Add a card/);
    expect(claimRefusal("plan_limit")).toMatch(/Billing/);
    expect(claimRefusal("wrong_org")).toBeUndefined();
  });

  it("returns to the app's own scheme", () => {
    expect(returnScheme("nexiq")).toBe("nexiq");
    expect(returnScheme(["nexiq-dev", "nexiq"])).toBe("nexiq");
    expect(returnScheme(["other"])).toBe("other");
    expect(returnScheme(undefined)).toBe("nexiq");
  });
});

describe("waitForBilling", () => {
  const noWait = { interval: 10, timeout: 50, sleep: () => Promise.resolve() };

  it("re-reads until the webhook has landed", async () => {
    const before = billing();
    const reads = [before, before, billing({ status: "trialing", subscription: { id: "sub_1", cancel_at_period_end: false } })];
    let n = 0;
    const { billing: after, changed } = await waitForBilling(before, async () => reads[Math.min(n++, reads.length - 1)], noWait);
    expect(changed).toBe(true);
    expect(after.status).toBe("trialing");
    expect(n).toBe(3);
    expect(checkoutDone(after)).toBe("Your trial has started.");
    expect(checkoutDone(billing({ status: "active" }))).toBe("You're subscribed.");
    // Back without a card: it says so, never a vague "Billing updated."
    expect(checkoutDone(billing({ status: "pending" }))).toBe(
      "No card was added yet. Your trial starts once you add one.",
    );
    expect(checkoutDone(billing({ status: "past_due" }))).toBeUndefined();
  });

  it("gives up quietly when nothing changed (the sheet was dismissed)", async () => {
    const before = billing();
    let n = 0;
    const res = await waitForBilling(
      before,
      async () => {
        n++;
        if (n === 2) throw new Error("offline");
        return before;
      },
      noWait,
    );
    expect(res.changed).toBe(false);
    expect(n).toBe(5);
  });
});

describe("consoleBillingURL", () => {
  it("uses the cloud's own link, or the organization's host beside the API's", () => {
    expect(consoleBillingURL("https://acme.nexiqcloud.com/billing", "https://api.nexiqcloud.com", "acme")).toBe(
      "https://acme.nexiqcloud.com/billing",
    );
    expect(consoleBillingURL(undefined, "https://api.nexiqcloud.com", "acme")).toBe("https://acme.nexiqcloud.com/billing");
    expect(consoleBillingURL(undefined, "https://api.staging.nexiq.app", "acme")).toBe("https://acme.staging.nexiq.app/billing");
  });

  it("is unknown for a local cloud by address, or without an organization", () => {
    expect(consoleBillingURL(undefined, "http://127.0.0.1:8787", "acme")).toBeUndefined();
    expect(consoleBillingURL(undefined, "https://api.nexiqcloud.com", undefined)).toBeUndefined();
  });

  it("takes no payments in the app from a cloud that predates it", () => {
    expect(canPayHere({ ...billing(), mobile_checkout: undefined } as unknown as Billing, "android")).toBe(false);
  });
});

describe("billingNoticeTitle", () => {
  const now = Date.parse("2026-10-06T12:00:00Z");
  it("names the situation the notice explains", () => {
    expect(billingNoticeTitle({ status: "pending", dunning: "good" } as never, now)).toBe("Start your free trial");
    expect(billingNoticeTitle({ status: "active", dunning: "overdue" } as never, now)).toBe("Payment is overdue");
    expect(billingNoticeTitle({ status: "active", dunning: "locked" } as never, now)).toBe("Payment is late");
    expect(
      billingNoticeTitle({ status: "trialing", dunning: "good", trial_ends_at: "2026-10-08T12:00:00Z" } as never, now),
    ).toBe("Your trial ends soon");
  });
  it("has no title when there is no notice", () => {
    expect(billingNoticeTitle({ status: "active", dunning: "good" } as never, now)).toBeUndefined();
    expect(billingNoticeTitle(undefined, now)).toBeUndefined();
  });
});
