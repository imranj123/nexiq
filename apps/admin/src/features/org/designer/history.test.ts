import { act, renderHook } from "@testing-library/react";
import { useState } from "react";
import { describe, expect, it } from "vitest";
import { emptyHistory, HISTORY_LIMIT, record, redo, seal, undo } from "./history";
import { useHistory } from "./use-history";

describe("history", () => {
  it("undoes and redoes whole values", () => {
    let h = record(emptyHistory<number>(), 1);
    h = record(h, 2);
    const back = undo(h, 3);
    expect(back?.value).toBe(2);
    const again = redo(back!.history, 2);
    expect(again?.value).toBe(3);
    expect(undo(emptyHistory<number>(), 1)).toBeNull();
    expect(redo(emptyHistory<number>(), 1)).toBeNull();
  });

  it("makes one step of changes that share a key, until sealed", () => {
    let h = record(emptyHistory<number>(), 1, "drag");
    h = record(h, 2, "drag");
    h = record(h, 3, "drag");
    expect(h.past).toEqual([1]);
    h = record(seal(h), 4, "drag");
    expect(h.past).toEqual([1, 4]);
  });

  it("drops redo when something new happens", () => {
    let h = record(record(emptyHistory<number>(), 1), 2);
    h = undo(h, 3)!.history;
    expect(h.future).toEqual([3]);
    expect(record(h, 2).future).toEqual([]);
  });

  it("keeps the last hundred steps", () => {
    let h = emptyHistory<number>();
    for (let i = 0; i < HISTORY_LIMIT + 20; i++) h = record(h, i);
    expect(h.past).toHaveLength(HISTORY_LIMIT);
    expect(h.past[0]).toBe(20);
  });
});

describe("useHistory", () => {
  function setup() {
    return renderHook(() => {
      const [value, setValue] = useState("a");
      return { value, ...useHistory(value, setValue) };
    });
  }

  it("commits, undoes and redoes through the parent's value", () => {
    const { result } = setup();
    act(() => result.current.commit("b"));
    act(() => result.current.commit("c"));
    expect(result.current.value).toBe("c");
    act(() => result.current.undo());
    expect(result.current.value).toBe("b");
    act(() => result.current.undo());
    expect(result.current.value).toBe("a");
    expect(result.current.canUndo).toBe(false);
    act(() => result.current.redo());
    expect(result.current.value).toBe("b");
    expect(result.current.canRedo).toBe(true);
  });

  it("makes a drag one step", () => {
    const { result } = setup();
    act(() => {
      result.current.commit("b", "move");
      result.current.commit("c", "move");
      result.current.commit("d", "move");
    });
    act(() => result.current.seal());
    act(() => result.current.undo());
    expect(result.current.value).toBe("a");
  });
});
