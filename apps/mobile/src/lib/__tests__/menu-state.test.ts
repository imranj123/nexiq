import { describe, expect, it } from "@jest/globals";
import { menuPublishable, menuReadyForScreens, menuStateLabel } from "@/lib/menu-state";

describe("menuStateLabel", () => {
  it("shows draft", () => {
    expect(menuStateLabel({ status: "draft", has_unpublished_changes: false })).toBe("Draft");
  });

  it("shows unpublished changes", () => {
    expect(menuStateLabel({ status: "published", has_unpublished_changes: true })).toBe(
      "Unpublished changes",
    );
  });
});

describe("menuPublishable", () => {
  it("allows publish when draft or dirty", () => {
    expect(menuPublishable({ status: "draft", has_unpublished_changes: false }, false)).toBe(true);
    expect(menuPublishable({ status: "published", has_unpublished_changes: true }, false)).toBe(true);
    expect(menuPublishable({ status: "published", has_unpublished_changes: false }, true)).toBe(true);
  });
});

describe("menuReadyForScreens", () => {
  it("blocks draft menus", () => {
    expect(menuReadyForScreens({ status: "draft", has_unpublished_changes: false } as never).ok).toBe(
      false,
    );
  });

  it("blocks unpublished edits", () => {
    const r = menuReadyForScreens({ status: "published", has_unpublished_changes: true } as never);
    expect(r.ok).toBe(false);
  });

  it("allows published clean menu", () => {
    expect(menuReadyForScreens({ status: "published", has_unpublished_changes: false } as never)).toEqual({
      ok: true,
    });
  });
});
