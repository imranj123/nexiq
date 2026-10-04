import { Children, Fragment, isValidElement, useEffect, useState, type ComponentType, type ReactNode } from "react";

import type { M3AppearProps } from "./types";

/** How long after a screen opens before what mounts in it counts as arriving. */
const SETTLE_MS = 1000;

/**
 * Whether the screen has settled: false while it opens, then true. What a
 * screen shows as it opens comes in with the system's own transition, so
 * animating it again reads as a page assembling itself; what mounts after
 * (a screen just linked, an upload, data that came late) is news, and eases in.
 */
export function useSettled(): boolean {
  const [settled, setSettled] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(true), SETTLE_MS);
    return () => clearTimeout(timer);
  }, []);
  return settled;
}

/**
 * A screen's content, each top-level element wrapped so that one mounting
 * after the screen settled eases in. Fragments are opened, so a group drawn
 * conditionally (`{ok ? <>…</> : …}`) still arrives element by element. Keys
 * follow each element's place, so a live refresh that redraws the same
 * content mounts nothing new and animates nothing.
 */
export function arriving(
  children: ReactNode,
  Appear: ComponentType<M3AppearProps & { key?: string }>,
  settled: boolean,
): ReactNode[] {
  return flatten(children).map((child) => (
    <Appear key={child.key} animate={settled}>
      {child.node}
    </Appear>
  ));
}

function flatten(children: ReactNode, prefix = ""): { key: string; node: ReactNode }[] {
  return Children.toArray(children).flatMap((child) => {
    const key = prefix + (isValidElement(child) && child.key != null ? String(child.key) : "");
    if (isValidElement<{ children?: ReactNode }>(child) && child.type === Fragment) {
      return flatten(child.props.children, key + "/");
    }
    return [{ key, node: child }];
  });
}
