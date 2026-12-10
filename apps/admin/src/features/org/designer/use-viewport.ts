import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type PointerEvent as ReactPointerEvent,
  type RefObject,
} from "react";
import { clamp } from "./board-metrics";

export type View = { zoom: number; x: number; y: number };

export const MIN_ZOOM = 0.05;
export const MAX_ZOOM = 8;
const FIT_PAD = 40;

/** The view that shows the whole stage in the well, centred. */
export function fitView(well: { w: number; h: number }, stage: { w: number; h: number }): View {
  if (well.w <= 0 || well.h <= 0) return { zoom: 1, x: 0, y: 0 };
  const zoom = clamp(
    Math.min((well.w - FIT_PAD * 2) / stage.w, (well.h - FIT_PAD * 2) / stage.h),
    MIN_ZOOM,
    4,
  );
  return { zoom, x: (well.w - stage.w * zoom) / 2, y: (well.h - stage.h * zoom) / 2 };
}

/** Zoom keeping the stage point under `at` (well pixels) still. */
export function zoomAt(view: View, next: number, at: { x: number; y: number }): View {
  const zoom = clamp(next, MIN_ZOOM, MAX_ZOOM);
  const sx = (at.x - view.x) / view.zoom;
  const sy = (at.y - view.y) / view.zoom;
  return { zoom, x: at.x - sx * zoom, y: at.y - sy * zoom };
}

/**
 * Where the stage sits in the well: `x`, `y` in well pixels, `zoom` stage
 * pixels to screen pixels. Until someone zooms or pans the stage fits the
 * well, and a new stage (opening a card) fits again.
 */
export function useViewport(
  well: RefObject<HTMLDivElement | null>,
  stage: { w: number; h: number },
) {
  const [size, setSize] = useState({ w: 0, h: 0 });
  const [moved, setMoved] = useState<{ stage: string; view: View } | null>(null);
  const [spaceDown, setSpaceDown] = useState(false);
  const [panning, setPanning] = useState(false);
  const stageKey = `${stage.w}x${stage.h}`;
  const view = moved && moved.stage === stageKey ? moved.view : fitView(size, stage);

  const latest = useRef({ view, stageKey, spaceDown });
  useLayoutEffect(() => {
    latest.current = { view, stageKey, spaceDown };
  });

  const setView = (next: View) => setMoved({ stage: latest.current.stageKey, view: next });
  const fit = () => setMoved(null);
  const zoomTo = (next: number, anchor?: { x: number; y: number }) => {
    const box = well.current?.getBoundingClientRect();
    const at = anchor ?? { x: (box?.width ?? 0) / 2, y: (box?.height ?? 0) / 2 };
    setView(zoomAt(latest.current.view, next, at));
  };

  useEffect(() => {
    const node = well.current;
    if (!node || typeof ResizeObserver === "undefined") return;
    const watch = new ResizeObserver(([entry]) => {
      if (entry) setSize({ w: entry.contentRect.width, h: entry.contentRect.height });
    });
    watch.observe(node);
    return () => watch.disconnect();
  }, [well]);

  // Cmd/Ctrl+wheel (and a trackpad pinch, which arrives as one) zooms to the
  // cursor; the plain wheel pans.
  useEffect(() => {
    const node = well.current;
    if (!node) return;
    const onWheel = (event: WheelEvent) => {
      event.preventDefault();
      const v = latest.current.view;
      const box = node.getBoundingClientRect();
      const next =
        event.ctrlKey || event.metaKey
          ? zoomAt(v, v.zoom * Math.exp(-event.deltaY * 0.01), {
              x: event.clientX - box.left,
              y: event.clientY - box.top,
            })
          : { ...v, x: v.x - event.deltaX, y: v.y - event.deltaY };
      setMoved({ stage: latest.current.stageKey, view: next });
    };
    node.addEventListener("wheel", onWheel, { passive: false });
    return () => node.removeEventListener("wheel", onWheel);
  }, [well]);

  useEffect(() => {
    const typing = (target: EventTarget | null) =>
      target instanceof HTMLElement &&
      (target.isContentEditable || /^(INPUT|TEXTAREA|SELECT|BUTTON)$/.test(target.tagName));
    const down = (event: KeyboardEvent) => {
      if (event.code === "Space" && !typing(event.target)) {
        event.preventDefault();
        setSpaceDown(true);
      }
    };
    const up = (event: KeyboardEvent) => {
      if (event.code === "Space") setSpaceDown(false);
    };
    const blur = () => setSpaceDown(false);
    window.addEventListener("keydown", down);
    window.addEventListener("keyup", up);
    window.addEventListener("blur", blur);
    return () => {
      window.removeEventListener("keydown", down);
      window.removeEventListener("keyup", up);
      window.removeEventListener("blur", blur);
    };
  }, []);

  /** Space+drag or the middle button pans. Returns true when it took the press. */
  const panStart = (event: ReactPointerEvent) => {
    if (!(event.button === 1 || (event.button === 0 && latest.current.spaceDown))) return false;
    event.preventDefault();
    event.stopPropagation();
    const start = { x: event.clientX, y: event.clientY, v: latest.current.view };
    setPanning(true);
    const move = (e: PointerEvent) => {
      setMoved({
        stage: latest.current.stageKey,
        view: {
          ...start.v,
          x: start.v.x + e.clientX - start.x,
          y: start.v.y + e.clientY - start.y,
        },
      });
    };
    const end = () => {
      setPanning(false);
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", end);
      window.removeEventListener("pointercancel", end);
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", end);
    window.addEventListener("pointercancel", end);
    return true;
  };

  /** A point on screen, in stage pixels. */
  const toStage = (clientX: number, clientY: number) => {
    const box = well.current?.getBoundingClientRect();
    const v = latest.current.view;
    return {
      x: (clientX - (box?.left ?? 0) - v.x) / v.zoom,
      y: (clientY - (box?.top ?? 0) - v.y) / v.zoom,
    };
  };

  return { view, fit, zoomTo, panStart, toStage, spaceDown, panning };
}
