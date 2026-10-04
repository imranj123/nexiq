import { Children, Fragment, isValidElement, type ComponentType, type ReactNode } from "react";

import type { M3AppearProps } from "./types";

/** The gap between one element's entrance and the next. */
const STEP_MS = 45;
/** Past this many, the rest arrive together rather than trickling in. */
const MAX_STEPS = 8;

/**
 * A screen's content, each top-level element wrapped to rise in after the
 * one above it, so a page assembles itself instead of appearing at once.
 *
 * Fragments are opened, so a group drawn conditionally (`{ok ? <>…</> : …}`)
 * still enters element by element. Keys come from each element's place in
 * the screen, so a live refresh that redraws the same content animates
 * nothing; only what newly mounts (a screen just linked, an upload) does.
 */
export function staggered(children: ReactNode, Appear: ComponentType<M3AppearProps & { key?: string }>): ReactNode[] {
  return flatten(children).map((child, index) => (
    <Appear key={child.key} delay={Math.min(index, MAX_STEPS) * STEP_MS}>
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
