import { describe, expect, it } from "vitest";
import { keepDesignerStyle } from "./menu-style-keep";

// The card editor and the designer save the same menu style. The card editor
// knows only some of it, so saving there must not drop what the designer set.
describe("keepDesignerStyle", () => {
  it("keeps style keys the card editor does not know", () => {
    const saved = keepDesignerStyle(
      { preset: "list", fill_to: "#000000", shadow: { blur: 4 } },
      { preset: "cards", accent: "#ff6600" },
    );
    expect(saved).toEqual({
      preset: "cards",
      accent: "#ff6600",
      fill_to: "#000000",
      shadow: { blur: 4 },
    });
  });

  it("keeps a layer's designer fields when the card editor moves it", () => {
    const saved = keepDesignerStyle(
      { elements: [{ id: "a", kind: "text", x: 0, y: 0, rotate: 12, locked: true }] },
      { elements: [{ id: "a", kind: "text", x: 40, y: 10 }] },
    );
    expect(saved.elements).toEqual([
      { id: "a", kind: "text", x: 40, y: 10, rotate: 12, locked: true },
    ]);
  });

  it("keeps layers the card editor cannot show, in their place", () => {
    const saved = keepDesignerStyle(
      {
        elements: [
          { id: "pic", kind: "image", media_id: "med_1" },
          { id: "a", kind: "text" },
          { id: "card", kind: "product", product_id: "prd_1" },
        ],
      },
      { elements: [{ id: "a", kind: "text", text: "Hello" }] },
    );
    expect(saved.elements).toEqual([
      { id: "pic", kind: "image", media_id: "med_1" },
      { id: "a", kind: "text", text: "Hello" },
      { id: "card", kind: "product", product_id: "prd_1" },
    ]);
  });

  it("drops a layer the card editor deleted, and adds the ones it made", () => {
    const saved = keepDesignerStyle(
      {
        elements: [
          { id: "a", kind: "text" },
          { id: "b", kind: "bar" },
        ],
      },
      {
        elements: [
          { id: "b", kind: "bar" },
          { id: "c", kind: "badge" },
        ],
      },
    );
    expect(saved.elements).toEqual([
      { id: "b", kind: "bar" },
      { id: "c", kind: "badge" },
    ]);
  });

  it("clears a field the card editor cleared", () => {
    const saved = keepDesignerStyle({ accent: "#ff6600" }, { accent: undefined });
    expect(saved).not.toHaveProperty("accent");
  });

  it("leaves no elements key when there are no layers", () => {
    expect(keepDesignerStyle({ elements: [{ id: "a", kind: "text" }] }, {})).not.toHaveProperty(
      "elements",
    );
    expect(keepDesignerStyle(undefined, { preset: "list" })).toEqual({ preset: "list" });
  });
});
