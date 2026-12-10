import { describe, expect, it } from "@jest/globals";
import { opaqueHex } from "../in-app-browser";

describe("opaqueHex", () => {
  it("drops the alpha the palette carries, which Android would read as #aarrggbb", () => {
    expect(opaqueHex("#0a0a0aff")).toBe("#0a0a0a");
    expect(opaqueHex("#1C1B1F")).toBe("#1C1B1F");
  });
  it("gives nothing for colours it can't hand to the browser", () => {
    expect(opaqueHex("rgb(1,2,3)")).toBeUndefined();
    expect(opaqueHex(undefined)).toBeUndefined();
  });
});
