/** A box in stage pixels. */
export type Rect = { x: number; y: number; w: number; h: number };

/** A line to draw: `axis: "x"` is vertical, at x = `at`, from y = `from` to `to`. */
export type Guide = { axis: "x" | "y"; at: number; from: number; to: number };

/** A measured gap between two boxes, drawn along `axis`. */
export type Gap = { axis: "x" | "y"; from: number; to: number; at: number; size: number };

export type Edges = { left?: boolean; right?: boolean; top?: boolean; bottom?: boolean };

type Line = { at: number; from: number; to: number; rect: Rect | null };

function linesOf(rects: Rect[], stage: { w: number; h: number }, axis: "x" | "y"): Line[] {
  const board: Rect = { x: 0, y: 0, w: stage.w, h: stage.h };
  const out: Line[] = [];
  for (const rect of [board, ...rects]) {
    const own = rect === board ? null : rect;
    const [start, size, cross, crossSize] =
      axis === "x" ? [rect.x, rect.w, rect.y, rect.h] : [rect.y, rect.h, rect.x, rect.w];
    for (const at of [start, start + size / 2, start + size]) {
      out.push({ at, from: cross, to: cross + crossSize, rect: own });
    }
  }
  return out;
}

/** The smallest move that puts one of `values` on a line, within `threshold`. */
function nearest(values: number[], lines: Line[], threshold: number) {
  let best: { offset: number; matches: Line[] } | null = null;
  for (const value of values) {
    for (const line of lines) {
      const offset = line.at - value;
      if (Math.abs(offset) > threshold) continue;
      if (!best || Math.abs(offset) < Math.abs(best.offset) - 0.01) {
        best = { offset, matches: [line] };
      } else if (Math.abs(offset - best.offset) < 0.01) {
        best.matches.push(line);
      }
    }
  }
  return best;
}

function guidesFor(axis: "x" | "y", moved: Rect, matches: Line[]): Guide[] {
  const [cross, crossSize] = axis === "x" ? [moved.y, moved.h] : [moved.x, moved.w];
  const seen = new Set<number>();
  const out: Guide[] = [];
  for (const line of matches) {
    const key = Math.round(line.at * 100);
    const edges = [
      axis === "x" ? moved.x : moved.y,
      axis === "x" ? moved.x + moved.w / 2 : moved.y + moved.h / 2,
      axis === "x" ? moved.x + moved.w : moved.y + moved.h,
    ];
    if (!edges.some((edge) => Math.abs(edge - line.at) < 0.5)) continue;
    if (seen.has(key)) {
      const guide = out.find((g) => Math.round(g.at * 100) === key);
      if (guide) {
        guide.from = Math.min(guide.from, line.from);
        guide.to = Math.max(guide.to, line.to);
      }
      continue;
    }
    seen.add(key);
    out.push({
      axis,
      at: line.at,
      from: Math.min(cross, line.from),
      to: Math.max(cross + crossSize, line.to),
    });
  }
  return out;
}

/** Gaps to the boxes the moved box lines up with, beside it on the other axis. */
function gapsFor(moved: Rect, lines: Line[]): Gap[] {
  const out: Gap[] = [];
  for (const line of lines) {
    const other = line.rect;
    if (!other) continue;
    const overlapY = moved.y < other.y + other.h && other.y < moved.y + moved.h;
    const overlapX = moved.x < other.x + other.w && other.x < moved.x + moved.w;
    if (overlapY && !overlapX) {
      const [from, to] =
        other.x + other.w <= moved.x ? [other.x + other.w, moved.x] : [moved.x + moved.w, other.x];
      const top = Math.max(moved.y, other.y);
      const bottom = Math.min(moved.y + moved.h, other.y + other.h);
      out.push({ axis: "x", from, to, at: (top + bottom) / 2, size: to - from });
    } else if (overlapX && !overlapY) {
      const [from, to] =
        other.y + other.h <= moved.y ? [other.y + other.h, moved.y] : [moved.y + moved.h, other.y];
      const left = Math.max(moved.x, other.x);
      const right = Math.min(moved.x + moved.w, other.x + other.w);
      out.push({ axis: "y", from, to, at: (left + right) / 2, size: to - from });
    }
  }
  const unique = new Map<string, Gap>();
  for (const gap of out)
    unique.set(`${gap.axis}:${Math.round(gap.from)}:${Math.round(gap.to)}`, gap);
  return [...unique.values()];
}

/** Snap a moving box's edges and centre to the board and the other boxes. */
export function snapMove(
  rect: Rect,
  others: Rect[],
  stage: { w: number; h: number },
  threshold: number,
): { rect: Rect; guides: Guide[]; gaps: Gap[] } {
  const xs = linesOf(others, stage, "x");
  const ys = linesOf(others, stage, "y");
  const bx = nearest([rect.x, rect.x + rect.w / 2, rect.x + rect.w], xs, threshold);
  const by = nearest([rect.y, rect.y + rect.h / 2, rect.y + rect.h], ys, threshold);
  const moved = { ...rect, x: rect.x + (bx?.offset ?? 0), y: rect.y + (by?.offset ?? 0) };
  const guides = [
    ...(bx ? guidesFor("x", moved, bx.matches) : []),
    ...(by ? guidesFor("y", moved, by.matches) : []),
  ];
  const matched = [...(bx?.matches ?? []), ...(by?.matches ?? [])];
  return { rect: moved, guides, gaps: gapsFor(moved, matched) };
}

/** Snap only the edges a resize moves. */
export function snapResize(
  rect: Rect,
  edges: Edges,
  others: Rect[],
  stage: { w: number; h: number },
  threshold: number,
): { rect: Rect; guides: Guide[] } {
  const next = { ...rect };
  const guides: Guide[] = [];
  const xs = linesOf(others, stage, "x");
  const ys = linesOf(others, stage, "y");
  if (edges.left || edges.right) {
    const edge = edges.left ? rect.x : rect.x + rect.w;
    const hit = nearest([edge], xs, threshold);
    if (hit) {
      if (edges.left) {
        next.x += hit.offset;
        next.w -= hit.offset;
      } else {
        next.w += hit.offset;
      }
      guides.push(...guidesFor("x", next, hit.matches));
    }
  }
  if (edges.top || edges.bottom) {
    const edge = edges.top ? rect.y : rect.y + rect.h;
    const hit = nearest([edge], ys, threshold);
    if (hit) {
      if (edges.top) {
        next.y += hit.offset;
        next.h -= hit.offset;
      } else {
        next.h += hit.offset;
      }
      guides.push(...guidesFor("y", next, hit.matches));
    }
  }
  return { rect: next, guides };
}

/** The box around every box. */
export function bounds(rects: Rect[]): Rect | null {
  if (!rects.length) return null;
  const x = Math.min(...rects.map((r) => r.x));
  const y = Math.min(...rects.map((r) => r.y));
  const right = Math.max(...rects.map((r) => r.x + r.w));
  const bottom = Math.max(...rects.map((r) => r.y + r.h));
  return { x, y, w: right - x, h: bottom - y };
}

export function intersects(a: Rect, b: Rect) {
  return a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;
}
