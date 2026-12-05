import { clamp } from "./board-metrics";

/** Anything placed on a board or a card, as a percentage of it. */
export type Box = {
  id: string;
  x: number;
  y: number;
  w: number;
  h: number;
  locked?: boolean;
  hidden?: boolean;
  rotation?: number;
};

/** The cloud's smallest width and height, in percent. */
export const MIN_SIZE = 4;

export function freshId(prefix: string) {
  return `${prefix}_${Math.random().toString(16).slice(2, 10)}`;
}

/** Keep a box inside its board. */
export function contain<T extends Box>(item: T): T {
  const w = clamp(item.w, MIN_SIZE, 100);
  const h = clamp(item.h, MIN_SIZE, 100);
  return { ...item, w, h, x: clamp(item.x, 0, 100 - w), y: clamp(item.y, 0, 100 - h) };
}

export function removeIds<T extends Box>(items: T[], ids: string[]) {
  return items.filter((item) => !ids.includes(item.id));
}

/** Copies of `ids`, each just in front of its original, nudged by `offset` percent. */
export function duplicateIds<T extends Box>(
  items: T[],
  ids: string[],
  clone: (item: T) => T,
  offset: { x: number; y: number },
  limit: number,
): { items: T[]; ids: string[] } {
  const room = Math.max(0, limit - items.length);
  const made: string[] = [];
  const out: T[] = [];
  for (const item of items) {
    out.push(item);
    if (!ids.includes(item.id) || made.length >= room) continue;
    const copy = contain({ ...clone(item), x: item.x + offset.x, y: item.y + offset.y });
    out.push(copy);
    made.push(copy.id);
  }
  return { items: out, ids: made };
}

/** Paste copies on top of everything. */
export function pasteItems<T extends Box>(
  items: T[],
  clip: T[],
  clone: (item: T) => T,
  offset: { x: number; y: number },
  limit: number,
): { items: T[]; ids: string[] } {
  const room = Math.max(0, limit - items.length);
  const copies = clip
    .slice(0, room)
    .map((item) => contain({ ...clone(item), x: item.x + offset.x, y: item.y + offset.y }));
  return { items: [...items, ...copies], ids: copies.map((item) => item.id) };
}

export type Arrange = "forward" | "backward" | "front" | "back";

/** The list is back to front: the last item is drawn on top. */
export function arrange<T extends Box>(items: T[], ids: string[], how: Arrange): T[] {
  const chosen = items.filter((item) => ids.includes(item.id));
  const rest = items.filter((item) => !ids.includes(item.id));
  if (!chosen.length) return items;
  if (how === "front") return [...rest, ...chosen];
  if (how === "back") return [...chosen, ...rest];
  const out = [...items];
  if (how === "forward") {
    for (let i = out.length - 2; i >= 0; i--) {
      const a = out[i];
      const b = out[i + 1];
      if (a && b && ids.includes(a.id) && !ids.includes(b.id)) {
        out[i] = b;
        out[i + 1] = a;
      }
    }
  } else {
    for (let i = 1; i < out.length; i++) {
      const a = out[i - 1];
      const b = out[i];
      if (a && b && ids.includes(b.id) && !ids.includes(a.id)) {
        out[i - 1] = b;
        out[i] = a;
      }
    }
  }
  return out;
}

/** Move one item from one place in the stack to another. */
export function moveIndex<T>(items: T[], from: number, to: number): T[] {
  if (from === to || from < 0 || to < 0 || from >= items.length || to >= items.length) return items;
  const out = [...items];
  const [item] = out.splice(from, 1);
  if (item === undefined) return items;
  out.splice(to, 0, item);
  return out;
}

export type AlignMode = "left" | "center" | "right" | "top" | "middle" | "bottom";

/** One item lines up with the board; several with the box around them. */
export function alignIds<T extends Box>(items: T[], ids: string[], mode: AlignMode): T[] {
  const chosen = items.filter((item) => ids.includes(item.id));
  if (!chosen.length) return items;
  const frame =
    chosen.length === 1
      ? { x: 0, y: 0, w: 100, h: 100 }
      : {
          x: Math.min(...chosen.map((i) => i.x)),
          y: Math.min(...chosen.map((i) => i.y)),
          w: Math.max(...chosen.map((i) => i.x + i.w)) - Math.min(...chosen.map((i) => i.x)),
          h: Math.max(...chosen.map((i) => i.y + i.h)) - Math.min(...chosen.map((i) => i.y)),
        };
  return items.map((item) => {
    if (!ids.includes(item.id)) return item;
    if (mode === "left") return { ...item, x: frame.x };
    if (mode === "center") return { ...item, x: frame.x + (frame.w - item.w) / 2 };
    if (mode === "right") return { ...item, x: frame.x + frame.w - item.w };
    if (mode === "top") return { ...item, y: frame.y };
    if (mode === "middle") return { ...item, y: frame.y + (frame.h - item.h) / 2 };
    return { ...item, y: frame.y + frame.h - item.h };
  });
}

/** Equal gaps between three or more items. */
export function distributeIds<T extends Box>(items: T[], ids: string[], axis: "x" | "y"): T[] {
  const chosen = items.filter((item) => ids.includes(item.id));
  if (chosen.length < 3) return items;
  const pos = (i: Box) => (axis === "x" ? i.x : i.y);
  const size = (i: Box) => (axis === "x" ? i.w : i.h);
  const sorted = [...chosen].sort((a, b) => pos(a) - pos(b));
  const first = sorted[0];
  const last = sorted[sorted.length - 1];
  if (!first || !last) return items;
  const span = pos(last) + size(last) - pos(first);
  const used = sorted.reduce((sum, item) => sum + size(item), 0);
  const gap = (span - used) / (sorted.length - 1);
  const next = new Map<string, number>();
  let at = pos(first);
  for (const item of sorted) {
    next.set(item.id, at);
    at += size(item) + gap;
  }
  return items.map((item) => {
    const value = next.get(item.id);
    if (value === undefined) return item;
    return axis === "x" ? { ...item, x: value } : { ...item, y: value };
  });
}

/** Move by a step in percent, staying on the board. */
export function nudgeIds<T extends Box>(items: T[], ids: string[], dx: number, dy: number): T[] {
  return items.map((item) =>
    ids.includes(item.id)
      ? { ...item, x: clamp(item.x + dx, 0, 100 - item.w), y: clamp(item.y + dy, 0, 100 - item.h) }
      : item,
  );
}

/** A shape's outline with one more point: a square to start, then halving its first edge. */
export function nextPoints(points: { x: number; y: number }[]) {
  if (points.length < 3) {
    return [
      { x: 0, y: 0 },
      { x: 100, y: 0 },
      { x: 100, y: 100 },
      { x: 0, y: 100 },
    ];
  }
  if (points.length >= 8) return points;
  const a = points[0];
  const b = points[1];
  if (!a || !b) return points;
  return [
    a,
    { x: Math.round((a.x + b.x) / 2), y: Math.round((a.y + b.y) / 2) },
    ...points.slice(1),
  ];
}
