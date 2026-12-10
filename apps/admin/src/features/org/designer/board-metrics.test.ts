import { describe, expect, it } from "vitest";
import {
  badgeMetrics,
  barMetrics,
  cardRow,
  hexColor,
  lookRadius,
  lookWeight,
  onAccent,
  partRadius,
  partText,
  rowMetrics,
  stageScale,
  titleFont,
  toPct,
  toPx,
} from "./board-metrics";

// The numbers are player/lib/widgets/menu_board.dart's. A failure here means
// the designer no longer draws what the TV draws.
describe("board metrics", () => {
  it("scales with the board's height, as _DesignBoard does", () => {
    expect(stageScale(1080)).toBeCloseTo(1.2);
    expect(stageScale(720)).toBeCloseTo(0.8);
    expect(stageScale(200)).toBe(0.55);
    expect(stageScale(4000)).toBe(1.6);
  });

  it("sizes titles, badges and bars as _Piece does", () => {
    expect(titleFont(48, 1.2)).toBeCloseTo(57.6);
    expect(titleFont(0, 1)).toBe(28);
    expect(badgeMetrics(28, 1.2)).toEqual({ font: 28 * 1.2 * 0.7, padX: 18 * 1.2, padY: 8 * 1.2 });
    expect(barMetrics(36, 1.2).font).toBeCloseTo(36 * 1.2 * 0.55);
    expect(barMetrics(36, 1.2).padX).toBeCloseTo(19.2);
  });

  it("sizes product rows as _ProductBlock does", () => {
    const m = rowMetrics(32, 1.2, false);
    expect(m.text).toBeCloseTo(32 * 1.2 * 0.42);
    expect(m.heading).toBeCloseTo(32 * 1.2 * 0.45);
    expect(m.photo).toBeCloseTo(32 * 1.2 * 0.7);
    expect(rowMetrics(32, 1.2, true).photo).toBeCloseTo(32 * 1.2 * 0.9);
  });

  it("lays template cards out 3:4, as tall as fits", () => {
    const tall = cardRow(1000, 400, 2, 28, 1, false);
    expect(tall.cardH).toBe(400);
    expect(tall.cardW).toBe(300);
    const narrow = cardRow(600, 400, 4, 28, 1, false);
    expect(narrow.cardW).toBeCloseTo((600 - 12 * 3) / 4);
    expect(narrow.cardH).toBeCloseTo(narrow.cardW / 0.75);
    expect(cardRow(1000, 400, 1, 20, 1, true).head).toBeCloseTo(14);
  });

  it("fits a card's words as _CardLayer does", () => {
    const m = partText("Cheese Burger", 28, 300, 60, 1.2);
    expect(m.padX).toBeCloseTo(30);
    expect(m.padY).toBeCloseTo(9.6);
    // min(33.6, 240 / 13 * 1.5, 40.8 * 0.7) = 27.69…, inside 8–32.
    expect(m.font).toBeCloseTo(Math.min(33.6, (240 / 13) * 1.5, 40.8 * 0.7));
    expect(partText("x", 200, 600, 600, 1.2).font).toBe(32);
    expect(partText("a long line of words", 28, 20, 10, 1).font).toBe(8);
  });

  it("rounds, weighs and colours as the player does", () => {
    expect(partRadius("round", 1.2)).toBe(`${18 * 1.2}px`);
    expect(partRadius("circle", 1)).toBe("50%");
    expect(partRadius("rect", 1)).toBe("0");
    expect([lookRadius("sharp"), lookRadius("soft"), lookRadius("round")]).toEqual([0, 12, 28]);
    expect([lookWeight(""), lookWeight("regular"), lookWeight("bold")]).toEqual([600, 400, 700]);
    expect(onAccent("#ffb020")).toBe("#1a1a1a");
    expect(onAccent("#1b8f3a")).toBe("#ffffff");
    expect(hexColor("#11223380", "#fff")).toBe("#11223380");
    expect(hexColor("red", "#fff")).toBe("#fff");
  });

  it("converts percent and pixels", () => {
    expect(toPx(50, 1920)).toBe(960);
    expect(toPct(192, 1920)).toBe(10);
    expect(toPct(1, 0)).toBe(0);
  });
});
