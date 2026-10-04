import { describe, expect, it } from "@jest/globals";
import type { ReactElement, ReactNode } from "react";

import { staggered } from "@/components/m3/stagger";

// A screen's parts rise in one after another. Fragments open, so a group
// drawn conditionally still enters part by part, and keys come from each
// part's place, so redrawing the same screen animates nothing new.

function Appear(_: { children: ReactNode; delay?: number }) {
  return null;
}

const parts = (children: ReactNode) =>
  staggered(children, Appear) as ReactElement<{ children: ReactNode; delay: number }>[];

describe("staggered", () => {
  it("wraps each part, each a step later than the one above", () => {
    const out = parts([<p key="a" />, null, <p key="b" />, <p key="c" />]);
    expect(out).toHaveLength(3);
    expect(out.map((el) => el.props.delay)).toEqual([0, 45, 90]);
  });

  it("opens fragments, so a conditional group enters part by part", () => {
    const out = parts(
      <>
        <p />
        <>
          <p />
          <p />
        </>
      </>,
    );
    expect(out).toHaveLength(3);
  });

  it("keys parts by their place, the same on every redraw", () => {
    const draw = () => parts([<p key="hero" />, <p key="list" />]).map((el) => el.key);
    expect(draw()).toEqual(draw());
    expect(new Set(draw()).size).toBe(2);
  });

  it("stops stretching the delay after a few parts", () => {
    const out = parts(Array.from({ length: 20 }, (_, i) => <p key={i} />));
    expect(Math.max(...out.map((el) => el.props.delay))).toBe(8 * 45);
  });
});
