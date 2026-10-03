import { describe, expect, it, beforeEach } from "vitest";
import {
  MENU_CARD_MIN_DEFAULT,
  MENU_CARD_MIN_SMALL,
  menuCardGridStyle,
  readMenuCardMinPx,
} from "./menu-card-density";

describe("menu-card-density", () => {
  beforeEach(() => {
    try {
      localStorage.removeItem("nexiq.menu.editor.cardMinPx");
    } catch {
      // ignore
    }
  });

  it("defaults to a smaller min width suitable for 4–5 cards on desktop", () => {
    expect(readMenuCardMinPx()).toBe(MENU_CARD_MIN_DEFAULT);
    expect(MENU_CARD_MIN_DEFAULT).toBeLessThanOrEqual(220);
    expect(MENU_CARD_MIN_DEFAULT).toBeGreaterThanOrEqual(MENU_CARD_MIN_SMALL);
  });

  it("builds auto-fill grid columns from min width only", () => {
    expect(menuCardGridStyle(200).gridTemplateColumns).toBe(
      "repeat(auto-fill, minmax(200px, 1fr))",
    );
  });
});
