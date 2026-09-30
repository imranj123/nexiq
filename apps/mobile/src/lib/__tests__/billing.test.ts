import { describe, expect, it } from "@jest/globals";
import { billingNotice } from "../billing";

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
      "The trial ends in 2 days. Subscribe in Billing on the web.",
    );
    expect(billingNotice({ dunning: "good", status: "trialing", trial_ends_at: "2026-09-27T00:00:00Z" }, now)).toMatch(
      /trial has ended/,
    );
  });
});
