import { describe, expect, it } from "vitest";
import {
  alignIds,
  arrange,
  contain,
  distributeIds,
  duplicateIds,
  moveIndex,
  nextPoints,
  nudgeIds,
  pasteItems,
  removeIds,
  type Box,
} from "./ops";

const box = (id: string, x = 0, y = 0, w = 10, h = 10): Box => ({ id, x, y, w, h });
const ids = (items: Box[]) => items.map((item) => item.id);
let n = 0;
const clone = (item: Box) => ({ ...item, id: `copy${++n}` });

describe("ops", () => {
  it("keeps a box on the board and at least the cloud's smallest size", () => {
    expect(contain(box("a", 95, -5, 10, 2))).toEqual({ id: "a", x: 90, y: 0, w: 10, h: 4 });
  });

  it("removes, duplicates in place and pastes on top", () => {
    const items = [box("a"), box("b"), box("c")];
    expect(ids(removeIds(items, ["b"]))).toEqual(["a", "c"]);
    n = 0;
    const dup = duplicateIds(items, ["a"], clone, { x: 1, y: 1 }, 24);
    expect(ids(dup.items)).toEqual(["a", "copy1", "b", "c"]);
    expect(dup.items[1]).toMatchObject({ x: 1, y: 1 });
    const pasted = pasteItems(items, [box("a")], clone, { x: 1, y: 1 }, 24);
    expect(ids(pasted.items)).toEqual(["a", "b", "c", "copy2"]);
    expect(pasteItems(items, [box("a")], clone, { x: 1, y: 1 }, 3).ids).toEqual([]);
  });

  it("arranges the stack: the last is in front", () => {
    const items = [box("a"), box("b"), box("c"), box("d")];
    expect(ids(arrange(items, ["b"], "forward"))).toEqual(["a", "c", "b", "d"]);
    expect(ids(arrange(items, ["c"], "backward"))).toEqual(["a", "c", "b", "d"]);
    expect(ids(arrange(items, ["a", "c"], "front"))).toEqual(["b", "d", "a", "c"]);
    expect(ids(arrange(items, ["d"], "back"))).toEqual(["d", "a", "b", "c"]);
    expect(ids(arrange(items, ["d"], "forward"))).toEqual(["a", "b", "c", "d"]);
    expect(ids(moveIndex(items, 0, 2))).toEqual(["b", "c", "a", "d"]);
  });

  it("aligns one box to the board and several to their bounds", () => {
    expect(alignIds([box("a", 30, 30)], ["a"], "right")[0]).toMatchObject({ x: 90 });
    expect(alignIds([box("a", 30, 30)], ["a"], "middle")[0]).toMatchObject({ y: 45 });
    const two = alignIds([box("a", 10, 0), box("b", 50, 20, 20)], ["a", "b"], "left");
    expect(two.map((item) => item.x)).toEqual([10, 10]);
  });

  it("spaces three or more boxes evenly", () => {
    const items = [box("a", 0), box("b", 15), box("c", 60)];
    expect(distributeIds(items, ["a", "b", "c"], "x").map((item) => item.x)).toEqual([0, 30, 60]);
    expect(distributeIds(items, ["a", "b"], "x")).toBe(items);
  });

  it("nudges without leaving the board", () => {
    expect(nudgeIds([box("a", 89)], ["a"], 5, -1)[0]).toMatchObject({ x: 90, y: 0 });
  });

  it("starts a shape's outline as a square and adds points up to eight", () => {
    const square = nextPoints([]);
    expect(square).toHaveLength(4);
    expect(nextPoints(square)[1]).toEqual({ x: 50, y: 0 });
    const eight = Array.from({ length: 8 }, (_, i) => ({ x: i, y: i }));
    expect(nextPoints(eight)).toBe(eight);
  });
});
