import { useCallback, useEffect, useRef } from "react";
import {
  animateSpring,
  type Animation,
  project,
  rubberband,
  springs,
  VelocityTracker,
} from "./spring";

export type Side = "top" | "right" | "bottom" | "left";

/** How far to move before a drag commits to a direction (hysteresis). */
const SLOP = 10;
/** A release faster than this decides by its direction, not its position. */
const FLICK = 300;

/**
 * Drag a sheet towards its edge to dismiss it, by touch or pen (a mouse has
 * the close button and Escape). It tracks the finger 1:1 from where it was
 * grabbed, resists past fully open, and on release throws the sheet where
 * its momentum points: off the edge (then `close`), or back open on a
 * slightly bouncy spring. The scrim fades with the drag.
 */
export function useDragDismiss(side: Side, close: () => void) {
  const sheet = useRef<HTMLElement | null>(null);
  const scrim = useRef<HTMLElement | null>(null);
  const cleanup = useRef<(() => void) | null>(null);

  const attach = useCallback(
    (el: HTMLElement | null) => {
      cleanup.current?.();
      cleanup.current = null;
      sheet.current = el;
      if (!el) return;

      const horizontal = side === "left" || side === "right";
      // +1 when dismissing moves along +x / +y.
      const sign = side === "right" || side === "bottom" ? 1 : -1;
      const axis = (e: PointerEvent) => (horizontal ? e.clientX : e.clientY);
      const other = (e: PointerEvent) => (horizontal ? e.clientY : e.clientX);

      let pointer: number | null = null;
      let start = 0;
      let startOther = 0;
      let base = 0; // the sheet's offset when grabbed (it may be mid-flight)
      let offset = 0;
      let dragging = false;
      let anim: Animation | null = null;
      const tracker = new VelocityTracker();
      const size = () => (horizontal ? el.offsetWidth : el.offsetHeight);

      const apply = (o: number) => {
        offset = o;
        el.style.transform = o
          ? horizontal
            ? `translate3d(${o}px,0,0)`
            : `translate3d(0,${o}px,0)`
          : "";
        if (scrim.current) {
          const progress = Math.min(Math.max((o * sign) / size(), 0), 1);
          scrim.current.style.opacity = progress ? String(1 - progress) : "";
        }
      };

      const down = (e: PointerEvent) => {
        if (e.pointerType === "mouse" || pointer !== null) return;
        const t = e.target as HTMLElement;
        if (t.closest("input, textarea, select, [contenteditable], [data-no-drag]")) return;
        pointer = e.pointerId;
        start = axis(e);
        startOther = other(e);
        dragging = false;
        // Grab it mid-flight: stop the spring where it is, keep going from there.
        base = anim ? anim.stop().value : offset;
        anim = null;
        tracker.reset();
        tracker.add(axis(e), e.timeStamp);
      };

      const move = (e: PointerEvent) => {
        if (e.pointerId !== pointer) return;
        const d = axis(e) - start;
        if (!dragging) {
          const across = Math.abs(other(e) - startOther);
          if (Math.abs(d) < SLOP && across < SLOP) return;
          // Moving across the dismiss axis (scrolling): let it go.
          if (across > Math.abs(d)) {
            pointer = null;
            return;
          }
          dragging = true;
          el.setPointerCapture(e.pointerId);
        }
        tracker.add(axis(e), e.timeStamp);
        const raw = base + d;
        // Towards the edge: 1:1. Past fully open: resist.
        apply(raw * sign >= 0 ? raw : rubberband(raw, size()));
      };

      const up = (e: PointerEvent) => {
        if (e.pointerId !== pointer) return;
        pointer = null;
        if (!dragging) return;
        dragging = false;
        const v = tracker.velocity(e.timeStamp);
        const full = size() * sign;
        // Decide by the flick's direction when there is one, else by where
        // momentum would carry it.
        const dismiss =
          Math.abs(v) > FLICK ? v * sign > 0 : (offset + project(v)) * sign > size() / 2;
        if (dismiss) {
          anim = animateSpring(offset, full, apply, { ...springs.default, velocity: v });
          void anim.finished.then(() => {
            anim = null;
            // It is already off the edge: no exit animation from where it was.
            el.style.animation = "none";
            if (scrim.current) scrim.current.style.animation = "none";
            close();
          });
        } else {
          anim = animateSpring(offset, 0, apply, { ...springs.bouncy, velocity: v });
          void anim.finished.then(() => (anim = null));
        }
      };

      const cancel = (e: PointerEvent) => {
        if (e.pointerId !== pointer) return;
        pointer = null;
        if (!dragging) return;
        dragging = false;
        anim = animateSpring(offset, 0, apply, springs.default);
      };

      el.addEventListener("pointerdown", down);
      el.addEventListener("pointermove", move);
      el.addEventListener("pointerup", up);
      el.addEventListener("pointercancel", cancel);
      cleanup.current = () => {
        anim?.stop();
        el.removeEventListener("pointerdown", down);
        el.removeEventListener("pointermove", move);
        el.removeEventListener("pointerup", up);
        el.removeEventListener("pointercancel", cancel);
      };
    },
    [side, close],
  );

  useEffect(() => () => cleanup.current?.(), []);

  return { sheetRef: attach, scrimRef: scrim };
}
