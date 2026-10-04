import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, renderHook } from "@testing-library/react-native";

import { useCountTo } from "../count-to";

// The fleet's headline climbs to its count and its ticks light one by one,
// rather than appearing settled: one step per interval, either way.

beforeEach(() => {
  jest.useFakeTimers();
});
afterEach(() => {
  jest.useRealTimers();
});

/** Lets `steps` intervals pass, each step rendering before the next is due. */
async function pass(steps: number, ms = 50) {
  for (let i = 0; i < steps; i++) await act(async () => jest.advanceTimersByTime(ms));
}

describe("useCountTo", () => {
  it("climbs to the target a step at a time, then holds", async () => {
    const { result } = await renderHook(() => useCountTo(3, 50));
    expect(result.current).toBe(0);
    await pass(1);
    expect(result.current).toBe(1);
    await pass(2);
    expect(result.current).toBe(3);
    await pass(5);
    expect(result.current).toBe(3);
  });

  it("walks back down when the target drops", async () => {
    const { result, rerender } = await renderHook(({ target }: { target: number }) => useCountTo(target, 50), {
      initialProps: { target: 2 },
    });
    await pass(2);
    expect(result.current).toBe(2);
    await act(async () => rerender({ target: 0 }));
    await pass(1);
    expect(result.current).toBe(1);
    await pass(1);
    expect(result.current).toBe(0);
  });
});
