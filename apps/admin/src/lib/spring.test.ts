import { describe, expect, it } from "vitest";
import { project, rubberband, step, VelocityTracker } from "./spring";

function run(damping: number, response: number, seconds: number, velocity = 0) {
  let x = 0;
  let v = velocity;
  let peak = 0;
  const h = 1 / 240;
  for (let t = 0; t < seconds; t += h) {
    [x, v] = step(x, v, 1, h, { damping, response });
    peak = Math.max(peak, x);
  }
  return { x, peak };
}

describe("spring", () => {
  it("settles on the target without overshoot when critically damped", () => {
    const { x, peak } = run(1, 0.35, 1);
    expect(x).toBeCloseTo(1, 3);
    expect(peak).toBeLessThanOrEqual(1.0005);
  });

  it("overshoots a little when damping is under 1", () => {
    const { x, peak } = run(0.8, 0.3, 1.5);
    expect(x).toBeCloseTo(1, 3);
    expect(peak).toBeGreaterThan(1.01);
    expect(peak).toBeLessThan(1.03);
  });

  it("a lower response gets there sooner", () => {
    expect(run(1, 0.2, 0.15).x).toBeGreaterThan(run(1, 0.35, 0.15).x);
  });

  it("carries the velocity it starts with", () => {
    expect(run(1, 0.35, 0.05, 20).x).toBeGreaterThan(run(1, 0.35, 0.05).x);
  });
});

describe("project", () => {
  it("throws further the faster the release, in its direction", () => {
    expect(project(1000)).toBeCloseTo(499, 0);
    expect(project(-1000)).toBeCloseTo(-499, 0);
    expect(project(0)).toBe(0);
    expect(project(1000, 0.99)).toBeLessThan(project(1000));
  });
});

describe("rubberband", () => {
  it("follows less the further past the edge", () => {
    const near = rubberband(10, 400);
    const far = rubberband(200, 400);
    expect(near).toBeLessThan(10);
    expect(far / 200).toBeLessThan(near / 10);
    expect(rubberband(-50, 400)).toBeCloseTo(-rubberband(50, 400));
  });
});

describe("VelocityTracker", () => {
  it("measures recent motion and forgets a pause", () => {
    const v = new VelocityTracker();
    v.add(0, 0);
    v.add(10, 16);
    v.add(20, 32);
    expect(v.velocity(32)).toBeCloseTo(625, 0);
    expect(v.velocity(200)).toBe(0);
  });
});

describe("step", () => {
  it("is the same in one step as in many (exact, any frame rate)", () => {
    for (const damping of [0.6, 1, 1.4]) {
      const [one] = step(0, 3, 1, 0.12, { damping, response: 0.3 });
      let x = 0;
      let v = 3;
      for (let i = 0; i < 12; i++) [x, v] = step(x, v, 1, 0.01, { damping, response: 0.3 });
      expect(x).toBeCloseTo(one, 9);
    }
  });
});
