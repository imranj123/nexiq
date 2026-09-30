import { describe, expect, it } from "@jest/globals";
import {
  atLeast,
  formatLoop,
  itemFromMedia,
  loopSeconds,
  moveItem,
  publishable,
  stateLabel,
  textSlide,
} from "../playlist";

describe("playlist helpers", () => {
  it("moves an item one place, and not past either end", () => {
    const items = [{ id: "a" }, { id: "b" }, { id: "c" }];
    expect(moveItem(items, 1, -1).map((i) => i.id)).toEqual(["b", "a", "c"]);
    expect(moveItem(items, 1, 1).map((i) => i.id)).toEqual(["a", "c", "b"]);
    expect(moveItem(items, 0, -1)).toBe(items);
    expect(moveItem(items, 2, 1)).toBe(items);
    expect(items.map((i) => i.id)).toEqual(["a", "b", "c"]);
  });

  it("adds up a loop, with 10 s for an item that doesn't say", () => {
    expect(loopSeconds([{ duration_sec: 30 }, {}, { duration_sec: 5 }])).toBe(
      45,
    );
    expect(formatLoop(45)).toBe("45 s");
    expect(formatLoop(90)).toBe("1 min 30 s");
    expect(formatLoop(120)).toBe("2 min");
    expect(formatLoop(3725)).toBe("1 h 2 min");
  });

  it("names the state, and when there is something to publish", () => {
    const draft = { status: "draft" as const, has_unpublished_changes: false };
    const live = {
      status: "published" as const,
      has_unpublished_changes: false,
    };
    const edited = {
      status: "published" as const,
      has_unpublished_changes: true,
    };
    expect([draft, live, edited].map((p) => stateLabel(p))).toEqual([
      "Draft",
      "Published",
      "Unpublished changes",
    ]);
    expect(stateLabel(live, true)).toBe("Unpublished changes");
    expect(publishable(draft, false)).toBe(true);
    expect(publishable(live, false)).toBe(false);
    expect(publishable(live, true)).toBe(true);
    expect(publishable(edited, false)).toBe(true);
  });

  it("orders roles as the cloud does", () => {
    expect(atLeast("publisher", "editor")).toBe(true);
    expect(atLeast("editor", "publisher")).toBe(false);
    expect(atLeast("owner", "publisher")).toBe(true);
    expect(atLeast("viewer", "editor")).toBe(false);
    expect(atLeast(undefined, "viewer")).toBe(false);
  });

  it("makes new items as the web editor does", () => {
    expect(itemFromMedia({ id: "m1", kind: "video" })).toMatchObject({
      kind: "video",
      asset_id: "m1",
      duration_sec: 30,
    });
    expect(itemFromMedia({ id: "m2", kind: "image" })).toMatchObject({
      kind: "image",
      asset_id: "m2",
      duration_sec: 10,
    });
    const slide = textSlide("Welcome");
    expect(slide).toMatchObject({
      kind: "layout",
      duration_sec: 10,
      layout: { title: "Welcome", subtitle: "" },
    });
    expect(slide.id).not.toBe(textSlide("Welcome").id);
  });
});
