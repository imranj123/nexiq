import {
  useCallback,
  useLayoutEffect,
  useRef,
  useState,
  type PointerEvent as ReactPointerEvent,
} from "react";
import { clamp, toPct, toPx } from "./board-metrics";
import { MIN_SIZE, type Box } from "./ops";
import { bounds, intersects, snapMove, snapResize, type Gap, type Guide, type Rect } from "./snap";

export type Handle = "n" | "s" | "e" | "w" | "ne" | "nw" | "se" | "sw";

export const HANDLES: Handle[] = ["nw", "n", "ne", "e", "se", "s", "sw", "w"];

/** Degrees from the box centre to a stage point. */
export function angleDeg(cx: number, cy: number, x: number, y: number) {
  return (Math.atan2(y - cy, x - cx) * 180) / Math.PI;
}

/** Wrap to −180…180, matching the cloud. */
export function wrap180(deg: number) {
  return ((((deg + 180) % 360) + 360) % 360) - 180;
}

export function shortestDelta(from: number, to: number) {
  let d = to - from;
  while (d > 180) d -= 360;
  while (d < -180) d += 360;
  return d;
}

/** Apply a drag delta; Shift snaps to 15°. */
export function applyRotation(origin: number, delta: number, snap: boolean) {
  let next = wrap180(origin + delta);
  if (snap) next = Math.round(next / 15) * 15;
  return clamp(Math.round(next), -180, 180);
}

/** Screen pixels a press moves before it counts as a drag. */
const DRAG_START = 3;
/** Screen pixels within which an edge snaps. */
const SNAP = 6;

export function rectOf(item: Box, stage: { w: number; h: number }): Rect {
  return {
    x: toPx(item.x, stage.w),
    y: toPx(item.y, stage.h),
    w: toPx(item.w, stage.w),
    h: toPx(item.h, stage.h),
  };
}

function boxOf<T extends Box>(item: T, rect: Rect, stage: { w: number; h: number }): T {
  return {
    ...item,
    x: toPct(rect.x, stage.w),
    y: toPct(rect.y, stage.h),
    w: toPct(rect.w, stage.w),
    h: toPct(rect.h, stage.h),
  };
}

/** Resize `rect` by dragging `handle` by (dx, dy). */
export function resizeRect(
  rect: Rect,
  handle: Handle,
  dx: number,
  dy: number,
  opts: { keepRatio: boolean; fromCentre: boolean; min: { w: number; h: number } },
): Rect {
  const east = handle.includes("e");
  const west = handle.includes("w");
  const south = handle.includes("s");
  const north = handle.includes("n");
  let left = rect.x;
  let top = rect.y;
  let right = rect.x + rect.w;
  let bottom = rect.y + rect.h;
  if (east) right += dx;
  if (west) left += dx;
  if (south) bottom += dy;
  if (north) top += dy;
  if (opts.fromCentre) {
    if (east) left -= dx;
    if (west) right -= dx;
    if (south) top -= dy;
    if (north) bottom -= dy;
  }
  let w = Math.max(opts.min.w, right - left);
  let h = Math.max(opts.min.h, bottom - top);
  if (opts.keepRatio && rect.w > 0 && rect.h > 0) {
    const corner = (east || west) && (north || south);
    const k = corner ? Math.max(w / rect.w, h / rect.h) : east || west ? w / rect.w : h / rect.h;
    w = Math.max(opts.min.w, rect.w * k);
    h = Math.max(opts.min.h, rect.h * k);
  }
  const cx = rect.x + rect.w / 2;
  const cy = rect.y + rect.h / 2;
  const x = opts.fromCentre ? cx - w / 2 : west ? right - w : east ? left : cx - w / 2;
  const y = opts.fromCentre ? cy - h / 2 : north ? bottom - h : south ? top : cy - h / 2;
  // An edge handle with the ratio kept grows the other side from the middle.
  const keepX = !(east || west) && !opts.keepRatio;
  const keepY = !(north || south) && !opts.keepRatio;
  return {
    x: keepX ? rect.x : x,
    y: keepY ? rect.y : y,
    w: keepX ? rect.w : w,
    h: keepY ? rect.h : h,
  };
}

/** Keep a rect on the stage, shrinking it if it has to. */
function onStage(rect: Rect, stage: { w: number; h: number }): Rect {
  const x = clamp(rect.x, 0, stage.w);
  const y = clamp(rect.y, 0, stage.h);
  return {
    x,
    y,
    w: Math.min(rect.w - (x - rect.x), stage.w - x),
    h: Math.min(rect.h - (y - rect.y), stage.h - y),
  };
}

type Options<T extends Box> = {
  items: T[];
  stage: { w: number; h: number };
  zoom: number;
  disabled: boolean;
  selected: string[];
  onSelect: (ids: string[]) => void;
  onChange: (items: T[], key: string) => void;
  onEnd: () => void;
  toStage: (clientX: number, clientY: number) => { x: number; y: number };
};

/**
 * Pointer gestures on a stage of boxes: select, move, resize, rotate and marquee.
 * Positions stay percentages; the gesture works in stage pixels.
 */
export function useBoardEditor<T extends Box>(options: Options<T>) {
  const [guides, setGuides] = useState<Guide[]>([]);
  const [gaps, setGaps] = useState<Gap[]>([]);
  const [marquee, setMarquee] = useState<Rect | null>(null);
  const [dragging, setDragging] = useState(false);
  const opts = useRef(options);
  useLayoutEffect(() => {
    opts.current = options;
  });

  const track = useCallback(
    (onMove: (e: PointerEvent) => void, onUp: (e: PointerEvent) => void) => {
      const up = (e: PointerEvent) => {
        window.removeEventListener("pointermove", onMove);
        window.removeEventListener("pointerup", up);
        window.removeEventListener("pointercancel", up);
        onUp(e);
      };
      window.addEventListener("pointermove", onMove);
      window.addEventListener("pointerup", up);
      window.addEventListener("pointercancel", up);
    },
    [],
  );

  const finish = useCallback(() => {
    setGuides([]);
    setGaps([]);
    setDragging(false);
    opts.current.onEnd();
  }, []);

  /** Press on an item: select it (Shift adds or removes), then drag the selection. */
  const startMove = useCallback(
    (event: ReactPointerEvent, id: string) => {
      if (event.button !== 0) return;
      event.stopPropagation();
      const o = opts.current;
      let ids = o.selected;
      if (event.shiftKey) {
        ids = ids.includes(id) ? ids.filter((x) => x !== id) : [...ids, id];
        o.onSelect(ids);
        if (!ids.includes(id)) return;
      } else if (!ids.includes(id)) {
        ids = [id];
        o.onSelect(ids);
      }
      if (o.disabled) return;
      const hit = o.items.find((item) => item.id === id);
      if (hit?.locked) return;
      event.preventDefault();
      const key = `move:${Date.now()}`;
      const start = { x: event.clientX, y: event.clientY };
      const origin = o.items.filter((item) => ids.includes(item.id) && !item.locked);
      const rects = origin.map((item) => rectOf(item, o.stage));
      const box = bounds(rects);
      const others = o.items
        .filter((item) => !ids.includes(item.id))
        .map((item) => rectOf(item, o.stage));
      if (!box) return;
      let moved = false;
      track(
        (e) => {
          const cur = opts.current;
          let dx = (e.clientX - start.x) / cur.zoom;
          let dy = (e.clientY - start.y) / cur.zoom;
          if (!moved && Math.hypot(dx * cur.zoom, dy * cur.zoom) < DRAG_START) return;
          if (!moved) setDragging(true);
          moved = true;
          if (e.shiftKey) {
            if (Math.abs(dx) > Math.abs(dy)) dy = 0;
            else dx = 0;
          }
          let next = { ...box, x: box.x + dx, y: box.y + dy };
          if (!(e.metaKey || e.ctrlKey)) {
            const snapped = snapMove(next, others, cur.stage, SNAP / cur.zoom);
            next = snapped.rect;
            setGuides(snapped.guides);
            setGaps(snapped.gaps);
          } else {
            setGuides([]);
            setGaps([]);
          }
          next.x = clamp(next.x, 0, cur.stage.w - box.w);
          next.y = clamp(next.y, 0, cur.stage.h - box.h);
          const ox = next.x - box.x;
          const oy = next.y - box.y;
          const byId = new Map(origin.map((item, i) => [item.id, rects[i]]));
          cur.onChange(
            cur.items.map((item) => {
              const r = byId.get(item.id);
              return r ? boxOf(item, { ...r, x: r.x + ox, y: r.y + oy }, cur.stage) : item;
            }),
            key,
          );
        },
        () => {
          if (moved) finish();
        },
      );
    },
    [track, finish],
  );

  /** Drag a handle of the selection box. Several items scale inside it. */
  const startResize = useCallback(
    (event: ReactPointerEvent, handle: Handle) => {
      const o = opts.current;
      if (o.disabled || event.button !== 0) return;
      event.preventDefault();
      event.stopPropagation();
      const key = `resize:${Date.now()}`;
      const start = { x: event.clientX, y: event.clientY };
      const origin = o.items.filter((item) => o.selected.includes(item.id) && !item.locked);
      if (!origin.length) return;
      const rects = origin.map((item) => rectOf(item, o.stage));
      const box = bounds(rects);
      const others = o.items
        .filter((item) => !o.selected.includes(item.id))
        .map((item) => rectOf(item, o.stage));
      if (!box) return;
      const min = {
        w:
          toPx(MIN_SIZE, o.stage.w) *
          (origin.length > 1 ? box.w / Math.min(...rects.map((r) => r.w)) : 1),
        h:
          toPx(MIN_SIZE, o.stage.h) *
          (origin.length > 1 ? box.h / Math.min(...rects.map((r) => r.h)) : 1),
      };
      setDragging(true);
      track((e) => {
        const cur = opts.current;
        const dx = (e.clientX - start.x) / cur.zoom;
        const dy = (e.clientY - start.y) / cur.zoom;
        let next = resizeRect(box, handle, dx, dy, {
          keepRatio: e.shiftKey,
          fromCentre: e.altKey,
          min,
        });
        if (!(e.metaKey || e.ctrlKey) && !e.shiftKey && !e.altKey) {
          const snapped = snapResize(
            next,
            {
              left: handle.includes("w"),
              right: handle.includes("e"),
              top: handle.includes("n"),
              bottom: handle.includes("s"),
            },
            others,
            cur.stage,
            SNAP / cur.zoom,
          );
          next = snapped.rect;
          setGuides(snapped.guides);
        } else {
          setGuides([]);
        }
        next = onStage(next, cur.stage);
        const kx = box.w > 0 ? next.w / box.w : 1;
        const ky = box.h > 0 ? next.h / box.h : 1;
        const byId = new Map(origin.map((item, i) => [item.id, rects[i]]));
        cur.onChange(
          cur.items.map((item) => {
            const r = byId.get(item.id);
            if (!r) return item;
            return boxOf(
              item,
              {
                x: next.x + (r.x - box.x) * kx,
                y: next.y + (r.y - box.y) * ky,
                w: r.w * kx,
                h: r.h * ky,
              },
              cur.stage,
            );
          }),
          key,
        );
      }, finish);
    },
    [track, finish],
  );

  /** Drag the rotate handle: every unlocked selected item turns by the same delta. */
  const startRotate = useCallback(
    (event: ReactPointerEvent) => {
      const o = opts.current;
      if (o.disabled || event.button !== 0) return;
      event.preventDefault();
      event.stopPropagation();
      const origin = o.items.filter((item) => o.selected.includes(item.id) && !item.locked);
      if (!origin.length) return;
      const box = bounds(origin.map((item) => rectOf(item, o.stage)));
      if (!box) return;
      const cx = box.x + box.w / 2;
      const cy = box.y + box.h / 2;
      const start = o.toStage(event.clientX, event.clientY);
      const startAng = angleDeg(cx, cy, start.x, start.y);
      const rotations = new Map(origin.map((item) => [item.id, item.rotation ?? 0]));
      const key = `rotate:${Date.now()}`;
      setDragging(true);
      track((e) => {
        const cur = opts.current;
        const at = cur.toStage(e.clientX, e.clientY);
        const delta = shortestDelta(startAng, angleDeg(cx, cy, at.x, at.y));
        cur.onChange(
          cur.items.map((item) => {
            const base = rotations.get(item.id);
            if (base === undefined) return item;
            return { ...item, rotation: applyRotation(base, delta, e.shiftKey) };
          }),
          key,
        );
      }, finish);
    },
    [track, finish],
  );

  /** Press on empty canvas: clear the selection (Shift keeps it) and draw a marquee. */
  const startMarquee = useCallback(
    (event: ReactPointerEvent) => {
      if (event.button !== 0) return;
      const o = opts.current;
      const keep = event.shiftKey ? o.selected : [];
      if (!event.shiftKey) o.onSelect([]);
      const from = o.toStage(event.clientX, event.clientY);
      let moved = false;
      track(
        (e) => {
          const cur = opts.current;
          const to = cur.toStage(e.clientX, e.clientY);
          if (!moved && Math.hypot(to.x - from.x, to.y - from.y) * cur.zoom < DRAG_START) return;
          moved = true;
          const rect = {
            x: Math.min(from.x, to.x),
            y: Math.min(from.y, to.y),
            w: Math.abs(to.x - from.x),
            h: Math.abs(to.y - from.y),
          };
          setMarquee(rect);
          const hit = cur.items
            .filter((item) => intersects(rect, rectOf(item, cur.stage)))
            .map((item) => item.id);
          cur.onSelect([...new Set([...keep, ...hit])]);
        },
        () => setMarquee(null),
      );
    },
    [track],
  );

  return { guides, gaps, marquee, dragging, startMove, startResize, startRotate, startMarquee };
}
