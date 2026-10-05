import { describe, expect, it } from "@jest/globals";
import { act, renderHook } from "@testing-library/react-native";

import { useArrivals } from "../arrivals";

// Only what joins a list after it first showed animates in: a screen just
// linked, an upload. The first load, or the cached list, isn't news.

describe("useArrivals", () => {
  it("names nothing on the first showing, then only ids that joined", async () => {
    const { result, rerender } = await renderHook(
      ({ ids, ready }: { ids: string[]; ready: boolean }) => useArrivals(ids, ready),
      { initialProps: { ids: [] as string[], ready: false } },
    );
    expect(result.current).toEqual([]);
    await act(async () => rerender({ ids: ["a", "b"], ready: true }));
    expect(result.current).toEqual([]);
    await act(async () => rerender({ ids: ["c", "a", "b"], ready: true }));
    expect(result.current).toEqual(["c"]);
    await act(async () => rerender({ ids: ["c", "a", "b"], ready: true }));
    expect(result.current).toEqual(["c"]);
  });

  it("starts from a cached list without calling it new", async () => {
    const { result } = await renderHook(() => useArrivals(["a", "b"], true));
    expect(result.current).toEqual([]);
  });
});
