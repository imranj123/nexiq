import { describe, expect, it } from "vitest";
import { angleDeg, applyRotation, shortestDelta, wrap180 } from "./use-board-editor";

describe("rotation", () => {
  it("measures the angle of a point from a centre", () => {
    expect(angleDeg(0, 0, 1, 0)).toBeCloseTo(0);
    expect(angleDeg(0, 0, 0, 1)).toBeCloseTo(90);
    expect(angleDeg(0, 0, 0, -1)).toBeCloseTo(-90);
  });

  it("wraps to −180…180 and takes the short way around", () => {
    expect(wrap180(190)).toBe(-170);
    expect(wrap180(-190)).toBe(170);
    expect(shortestDelta(-90, 0)).toBeCloseTo(90);
    expect(shortestDelta(170, -170)).toBeCloseTo(20);
  });

  it("adds a drag delta, snaps to 15° with Shift, and stays in range", () => {
    expect(applyRotation(0, 90, false)).toBe(90);
    expect(applyRotation(10, 8, true)).toBe(15);
    expect(applyRotation(170, 20, false)).toBe(-170);
  });
});
