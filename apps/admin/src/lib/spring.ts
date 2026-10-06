// Springs for motion a gesture drives (dragging a sheet, dropping a card).
// CSS covers the rest (globals.css). In Apple's terms: a damping ratio
// (1 = no overshoot, under 1 bounces) and a response (seconds to get there,
// not a duration). A spring starts from where the value is now and carries
// the velocity it is given, so a moving element can be grabbed and thrown
// again without a jump.

export interface SpringOptions {
  /** 1 settles without overshoot; 0.8 bounces a little (use after a flick). */
  damping?: number;
  /** Seconds; lower is snappier. */
  response?: number;
  /** Starting velocity, in units per second (px/s for a drag). */
  velocity?: number;
}

export const springs = {
  default: { damping: 1, response: 0.35 },
  snappy: { damping: 1, response: 0.2 },
  bouncy: { damping: 0.8, response: 0.3 },
} as const satisfies Record<string, SpringOptions>;

/**
 * Advances a damped spring towards target by dt seconds, exactly (the
 * closed-form solution), so the motion is the same at any frame rate.
 */
export function step(
  x: number,
  v: number,
  target: number,
  dt: number,
  { damping = 1, response = 0.35 }: SpringOptions = {},
): [x: number, v: number] {
  const w = (2 * Math.PI) / response;
  const z = damping;
  const x0 = x - target;
  if (z < 1) {
    const wd = w * Math.sqrt(1 - z * z);
    const e = Math.exp(-z * w * dt);
    const c = Math.cos(wd * dt);
    const s = Math.sin(wd * dt);
    const b = (v + z * w * x0) / wd;
    const nx = e * (x0 * c + b * s);
    const nv = e * ((b * wd - z * w * x0) * c - (x0 * wd + z * w * b) * s);
    return [target + nx, nv];
  }
  if (z === 1) {
    const e = Math.exp(-w * dt);
    const b = v + w * x0;
    return [target + e * (x0 + b * dt), e * (b - w * (x0 + b * dt))];
  }
  // Overdamped: two decaying exponentials.
  const r = w * Math.sqrt(z * z - 1);
  const r1 = -z * w + r;
  const r2 = -z * w - r;
  const c2 = (v - r1 * x0) / (r2 - r1);
  const c1 = x0 - c2;
  const e1 = Math.exp(r1 * dt);
  const e2 = Math.exp(r2 * dt);
  return [target + c1 * e1 + c2 * e2, c1 * r1 * e1 + c2 * r2 * e2];
}

export interface Animation {
  /** Stops where it is; returns the current value and velocity. */
  stop(): { value: number; velocity: number };
  /** Resolves when the spring settles (or is stopped). */
  finished: Promise<void>;
}

/**
 * Animates a value from `from` to `to`, calling `onUpdate` every frame. Pass
 * the value and velocity from a stopped animation (or a gesture) to keep the
 * motion continuous.
 */
export function animateSpring(
  from: number,
  to: number,
  onUpdate: (value: number) => void,
  options: SpringOptions = {},
): Animation {
  let x = from;
  let v = options.velocity ?? 0;
  let frame = 0;
  let last = 0;
  let done!: () => void;
  const finished = new Promise<void>((resolve) => (done = resolve));
  const reduced =
    typeof window !== "undefined" &&
    window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;

  const settle = () => {
    x = to;
    v = 0;
    onUpdate(to);
    done();
  };
  if (reduced) {
    settle();
    return { stop: () => ({ value: x, velocity: 0 }), finished };
  }

  const tick = (now: number) => {
    // A long frame (a hidden tab) doesn't teleport: at most 1/20s a step.
    const dt = last ? Math.min((now - last) / 1000, 1 / 20) : 1 / 60;
    last = now;
    [x, v] = step(x, v, to, dt, options);
    if (Math.abs(x - to) < 0.05 && Math.abs(v) < 0.5) return settle();
    onUpdate(x);
    frame = requestAnimationFrame(tick);
  };
  frame = requestAnimationFrame(tick);

  return {
    stop() {
      cancelAnimationFrame(frame);
      done();
      return { value: x, velocity: v };
    },
    finished,
  };
}

/**
 * Where momentum carries a release: Apple's projection (the same decay as
 * scrolling). Pick the snap point nearest current + project(velocity).
 * 0.998 feels like a scroll; 0.99 stops sooner.
 */
export function project(velocity: number, decelerationRate = 0.998): number {
  return ((velocity / 1000) * decelerationRate) / (1 - decelerationRate);
}

/** Resistance past a boundary: the further over, the less it follows. */
export function rubberband(overshoot: number, dimension: number, constant = 0.55): number {
  if (dimension <= 0) return 0;
  return (overshoot * dimension * constant) / (dimension + constant * Math.abs(overshoot));
}

/** Velocity from the last few pointer samples (px/s), ignoring stale ones. */
export class VelocityTracker {
  private samples: { t: number; x: number }[] = [];

  add(x: number, t = performance.now()) {
    this.samples.push({ t, x });
    while (this.samples.length > 1 && t - this.samples[0].t > 100) this.samples.shift();
  }

  velocity(now = performance.now()): number {
    const s = this.samples;
    if (s.length < 2 || now - s[s.length - 1].t > 80) return 0;
    const first = s[0];
    const lastSample = s[s.length - 1];
    const dt = (lastSample.t - first.t) / 1000;
    return dt > 0 ? (lastSample.x - first.x) / dt : 0;
  }

  reset() {
    this.samples = [];
  }
}
