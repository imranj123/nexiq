import { describe, expect, it } from "vitest";
import { bounds, intersects, snapMove, snapResize } from "./snap";
import { resizeRect } from "./use-board-editor";

const stage = { w: 1920, h: 1080 };

describe("snapMove", () => {
  it("snaps an edge to the board and shows the guide", () => {
    const out = snapMove({ x: 4, y: 300, w: 200, h: 100 }, [], stage, 6);
    expect(out.rect.x).toBe(0);
    expect(out.guides).toContainEqual(expect.objectContaining({ axis: "x", at: 0 }));
  });

  it("snaps centres to the board's centre", () => {
    const out = snapMove({ x: 857, y: 487, w: 200, h: 100 }, [], stage, 6);
    expect(out.rect.x + out.rect.w / 2).toBe(960);
    expect(out.rect.y + out.rect.h / 2).toBe(540);
  });

  it("snaps to another box and measures the gap to it", () => {
    const other = { x: 100, y: 100, w: 200, h: 200 };
    const out = snapMove({ x: 403, y: 102, w: 100, h: 100 }, [other], stage, 6);
    expect(out.rect.y).toBe(100);
    expect(out.gaps).toContainEqual(expect.objectContaining({ axis: "x", from: 300, to: 403 }));
  });

  it("leaves a box alone beyond the threshold", () => {
    const rect = { x: 50, y: 50, w: 100, h: 100 };
    expect(snapMove(rect, [], stage, 6)).toEqual({ rect, guides: [], gaps: [] });
  });
});

describe("snapResize", () => {
  it("moves only the edge being dragged", () => {
    const out = snapResize({ x: 100, y: 100, w: 1816, h: 100 }, { right: true }, [], stage, 6);
    expect(out.rect).toEqual({ x: 100, y: 100, w: 1820, h: 100 });
    const left = snapResize({ x: 3, y: 100, w: 200, h: 100 }, { left: true }, [], stage, 6);
    expect(left.rect).toEqual({ x: 0, y: 100, w: 203, h: 100 });
  });
});

describe("resizeRect", () => {
  const rect = { x: 100, y: 100, w: 200, h: 100 };
  const min = { w: 10, h: 10 };

  it("drags one corner", () => {
    expect(resizeRect(rect, "se", 50, 20, { keepRatio: false, fromCentre: false, min })).toEqual({
      x: 100,
      y: 100,
      w: 250,
      h: 120,
    });
    expect(resizeRect(rect, "nw", 50, 20, { keepRatio: false, fromCentre: false, min })).toEqual({
      x: 150,
      y: 120,
      w: 150,
      h: 80,
    });
  });

  it("keeps the ratio with Shift and grows from the centre with Alt", () => {
    const kept = resizeRect(rect, "se", 100, 0, { keepRatio: true, fromCentre: false, min });
    expect(kept.w / kept.h).toBeCloseTo(2);
    const centred = resizeRect(rect, "e", 50, 0, { keepRatio: false, fromCentre: true, min });
    expect(centred).toEqual({ x: 50, y: 100, w: 300, h: 100 });
  });

  it("never goes below the smallest size", () => {
    const out = resizeRect(rect, "e", -500, 0, { keepRatio: false, fromCentre: false, min });
    expect(out.w).toBe(10);
  });
});

describe("bounds and intersects", () => {
  it("measures the box around boxes", () => {
    expect(
      bounds([
        { x: 0, y: 0, w: 10, h: 10 },
        { x: 20, y: 5, w: 10, h: 20 },
      ]),
    ).toEqual({ x: 0, y: 0, w: 30, h: 25 });
    expect(bounds([])).toBeNull();
    expect(intersects({ x: 0, y: 0, w: 10, h: 10 }, { x: 9, y: 9, w: 5, h: 5 })).toBe(true);
    expect(intersects({ x: 0, y: 0, w: 10, h: 10 }, { x: 10, y: 0, w: 5, h: 5 })).toBe(false);
  });
});
