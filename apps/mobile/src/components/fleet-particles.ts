/** A fixed star field: mounts in place, never streams from a corner. */
function scatter(index: number, base: number): number {
  let value = 0,
    fraction = 1;
  while (index > 0) {
    fraction /= base;
    value += fraction * (index % base);
    index = Math.floor(index / base);
  }
  return value;
}
export const PARTICLES = Array.from(
  { length: 64 },
  (_, index) =>
    [
      0.02 + scatter(index + 7, 2) * 0.96,
      0.02 + scatter(index + 7, 3) * 0.96,
    ] as const,
);
// Only the nearest constellation pairs connect; the fine threads stay quieter than stars.
export const LINKS: [number, number][] = [];
for (let from = 0; from < PARTICLES.length; from += 5) {
  let nearest = -1,
    distance = Infinity;
  for (let to = from + 1; to < PARTICLES.length; to++) {
    const next = Math.hypot(
      PARTICLES[to][0] - PARTICLES[from][0],
      PARTICLES[to][1] - PARTICLES[from][1],
    );
    if (next < distance) {
      distance = next;
      nearest = to;
    }
  }
  if (nearest >= 0 && distance < 0.18) LINKS.push([from, nearest]);
}
export function starSize(index: number): number {
  return index % 13 === 0 ? 3 : index % 3 === 0 ? 2 : 1;
}
export function starAlpha(
  index: number,
  phase: boolean,
  connected: boolean,
): number {
  if (connected) return index % 4 === 0 ? 0.65 : 0.32;
  return (index % 3 === 0) === phase ? 0.32 : 0.12;
}
/** Every point drifts by only a couple of dp; native animation interpolates the targets. */
export function particleTargets(
  width: number,
  height: number,
  phase: boolean,
  reduced: boolean,
) {
  const direction = reduced ? 0 : phase ? 1 : -1;
  return PARTICLES.map(([x, y], index) => ({
    x: x * width + direction * Math.sin(index * 1.7) * 1.5,
    y: y * height + direction * Math.cos(index * 1.3),
  }));
}
