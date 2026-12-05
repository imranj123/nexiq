import { describe, expect, it } from "vitest";
import {
  chromeBoxStyle,
  fillStyle,
  paintedOpacity,
  parseChrome,
  radiusPx,
  shadowStyle,
} from "./chrome";

describe("layer chrome", () => {
  it("reads the cloud's fields and ignores junk", () => {
    expect(
      parseChrome({
        name: "Hero",
        hidden: true,
        locked: true,
        rotation: 15,
        opacity: 80,
        radius: 12,
        stroke: "#445566",
        stroke_width: 3,
        weight: "bold",
      }),
    ).toEqual({
      name: "Hero",
      hidden: true,
      locked: true,
      rotation: 15,
      opacity: 80,
      radius: 12,
      stroke: "#445566",
      stroke_width: 3,
      weight: "bold",
      fill_to: "",
      fill_angle: 0,
      shadow: { x: 0, y: 0, blur: 0, color: "" },
    });
    expect(parseChrome({ rotation: 200, opacity: -1, weight: "heavy" })).toMatchObject({
      rotation: 180,
      opacity: 0,
      weight: "",
    });
  });

  it("reads a gradient and a shadow, and drops a zero shadow", () => {
    expect(
      parseChrome({
        fill_to: "#334455",
        fill_angle: 90,
        shadow: { x: 4, y: 8, blur: 12, color: "#00000080" },
      }),
    ).toMatchObject({
      fill_to: "#334455",
      fill_angle: 90,
      shadow: { x: 4, y: 8, blur: 12, color: "#00000080" },
    });
    expect(parseChrome({ shadow: { x: 0, y: 0, blur: 0, color: "#000000" } }).shadow).toEqual({
      x: 0,
      y: 0,
      blur: 0,
      color: "",
    });
    expect(
      parseChrome({ fill_angle: 400, shadow: { blur: 99, x: 0, y: 0, color: "#fff" } }),
    ).toMatchObject({
      fill_angle: 360,
      shadow: { blur: 0, x: 0, y: 0, color: "" },
    });
  });

  it("maps fill_angle 0 to CSS 90deg (left to right)", () => {
    const chrome = parseChrome({ fill_to: "#000000", fill_angle: 0 });
    expect(fillStyle("#ffffff", chrome, 1).background).toBe(
      "linear-gradient(90deg, #ffffff, #000000)",
    );
  });

  it("scales shadow into box-shadow", () => {
    const chrome = parseChrome({ shadow: { x: 4, y: 8, blur: 12, color: "#00000080" } });
    expect(shadowStyle(chrome, 1.2).boxShadow).toBe("4.8px 9.6px 14.4px #00000080");
  });

  it("treats opacity 0 as fully opaque, like the player", () => {
    expect(paintedOpacity(0)).toBe(1);
    expect(paintedOpacity(80)).toBe(0.8);
  });

  it("hides a layer from the board but keeps its box in the tree", () => {
    const style = chromeBoxStyle({
      ...parseChrome({ hidden: true, rotation: 10, opacity: 50 }),
    });
    expect(style.visibility).toBe("hidden");
    expect(style.pointerEvents).toBe("none");
    expect(style.transform).toBe("rotate(10deg)");
    expect(style.opacity).toBe(0.5);
  });

  it("rounds a circle all the way, else uses radius at scale 1", () => {
    expect(radiusPx(parseChrome({ radius: 12 }), 1.2, "circle")).toBe(999);
    expect(radiusPx(parseChrome({ radius: 12 }), 1.2, "rect")).toBeCloseTo(14.4);
    expect(radiusPx(parseChrome({}), 1.2, "round")).toBeCloseTo(21.6);
  });
});
