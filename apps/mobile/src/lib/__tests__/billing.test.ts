import { describe, expect, it } from "@jest/globals";
import type { Billing } from "@/lib/api";
import {
  billingCaption,
  billingNotice,
  billingStanding,
  canBuyHere,
  checkoutDone,
  claimRefusal,
  isSubscribed,
  planPrice,
  returnScheme,
  subscribeLabel,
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
    expect(subscribeLabel(b, plan)).toBe("Start free trial");
    expect(isSubscribed(b)).toBe(false);
    expect(billingCaption(b)).toBe("Add a card to start your trial");
    // A checkout started but not paid is still not a subscription.
    expect(isSubscribed(billing({ subscription: { id: "sub_1", cancel_at_period_end: false } }))).toBe(false);
    expect(isSubscribed(billing({ status: "trialing", subscription: { id: "sub_1", cancel_at_period_end: false } }))).toBe(true);
    expect(subscribeLabel(billing({ status: "canceled" }), plan)).toBe("Subscribe");
  });

  it("prices flat plans in rupees, and per-screen ones per screen", () => {
    expect(planPrice(plan)).toMatch(/4,500.* a month$/);
    expect(planPrice(plan)).not.toMatch(/per screen/);
    expect(planPrice({ ...plan, pricing: "per_screen", currency: "usd", unit_amount_cents: 2000 })).toMatch(/20 per screen a month$/);
  });

  it("sells only where the platform allows the app to", () => {
    expect(canBuyHere(billing(), "android")).toBe(true);
    expect(canBuyHere(billing(), "ios")).toBe(false);
    expect(canBuyHere(billing({ mobile_checkout: { android: true, ios: true } }), "ios")).toBe(true);
    expect(canBuyHere(billing({ available: false }), "android")).toBe(false);
    expect(canBuyHere(billing(), "web")).toBe(false);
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
