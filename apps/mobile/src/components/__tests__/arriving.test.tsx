import { describe, expect, it } from "@jest/globals";
import type { ReactElement, ReactNode } from "react";

import { arriving } from "@/components/m3/stagger";

// What a screen shows as it opens just shows; what mounts after it settled
// eases in. Fragments open, so a group drawn conditionally arrives part by
// part, and keys come from each part's place, so a redraw mounts nothing new.

function Appear(_: { children: ReactNode; animate?: boolean }) {
  return null;
}

const parts = (children: ReactNode, settled: boolean) =>
  arriving(children, Appear, settled) as ReactElement<{ children: ReactNode; animate: boolean }>[];

describe("arriving", () => {
  it("animates nothing while the screen opens, and what arrives after", () => {
    expect(parts([<p key="a" />, null, <p key="b" />], false).map((el) => el.props.animate)).toEqual([false, false]);
    expect(parts([<p key="a" />, <p key="b" />], true).map((el) => el.props.animate)).toEqual([true, true]);
  });

  it("opens fragments, so a conditional group arrives part by part", () => {
    const out = parts(
      <>
        <p />
        <>
          <p />
          <p />
        </>
      </>,
      true,
    );
    expect(out).toHaveLength(3);
  });

  it("keys parts by their place, the same on every redraw", () => {
    const draw = () => parts([<p key="hero" />, <p key="list" />], true).map((el) => el.key);
    expect(draw()).toEqual(draw());
    expect(new Set(draw()).size).toBe(2);
  });
});
