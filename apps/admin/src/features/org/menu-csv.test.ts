import { describe, expect, it } from "vitest";
import { MENU_CSV_TEMPLATE } from "./menu-csv-import";

describe("menu CSV template", () => {
  it("includes required column headers", () => {
    expect(MENU_CSV_TEMPLATE).toContain("Category");
    expect(MENU_CSV_TEMPLATE).toContain("Item Name");
    expect(MENU_CSV_TEMPLATE).toContain("Price");
  });
});
