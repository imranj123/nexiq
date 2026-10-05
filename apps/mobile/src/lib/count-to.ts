import { useEffect, useState } from "react";

/**
 * A whole number that walks to `target` one step at a time, `stepMs` apart,
 * starting from `from`: a headline count that climbs to its value, and ticks
 * that light one by one, instead of appearing settled.
 *
 * Driven from JS rather than an animated modifier, because Compose here only
 * applies a modifier set when a view mounts (AGENTS.md): each step is a new
 * value that the view draws, or remounts, with.
 */
export function useCountTo(target: number, stepMs = 60, from = 0): number {
  const [value, setValue] = useState(from);
  useEffect(() => {
    if (value === target) return;
    const timer = setTimeout(() => setValue((v) => (v < target ? v + 1 : v - 1)), stepMs);
    return () => clearTimeout(timer);
  }, [value, target, stepMs]);
  return value;
}
