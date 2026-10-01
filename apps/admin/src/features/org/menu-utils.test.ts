import { describe, expect, it } from "vitest";
import { fromCents, money, toCents } from "./menu-utils";

describe("menu-utils", () => {
  it("formats product currency without hardcoded GBP demo values", () => {
    const lkr = money(185_000, "LKR");
    expect(lkr).toMatch(/1[,.]?850/);
    expect(lkr).not.toContain("£12");
  });

  it("converts decimal prices to cents", () => {
    expect(toCents("18.50")).toBe(1850);
    expect(fromCents(1850)).toBe("18.50");
  });
});
