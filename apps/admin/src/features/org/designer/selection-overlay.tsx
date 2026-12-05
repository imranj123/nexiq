import type { PointerEvent as ReactPointerEvent } from "react";
import { cn } from "@/lib/utils";
import { HANDLES, type Handle } from "./use-board-editor";
import type { Gap, Guide, Rect } from "./snap";
import type { View } from "./use-viewport";

const CURSOR: Record<Handle, string> = {
  n: "cursor-ns-resize",
  s: "cursor-ns-resize",
  e: "cursor-ew-resize",
  w: "cursor-ew-resize",
  ne: "cursor-nesw-resize",
  sw: "cursor-nesw-resize",
  nw: "cursor-nwse-resize",
  se: "cursor-nwse-resize",
};

function handleAt(handle: Handle, r: Rect) {
  const x = handle.includes("w") ? r.x : handle.includes("e") ? r.x + r.w : r.x + r.w / 2;
  const y = handle.includes("n") ? r.y : handle.includes("s") ? r.y + r.h : r.y + r.h / 2;
  return { x, y };
}

/**
 * What sits over the stage, in screen pixels so it keeps its size at any zoom:
 * the hover outline, the selection and its handles, snap guides and gaps, the
 * marquee, and a shape's points.
 */
export function SelectionOverlay({
  view,
  hover,
  selected,
  box,
  guides,
  gaps,
  marquee,
  editable,
  showHandles,
  points,
  onHandle,
  onRotate,
  onPoint,
}: {
  view: View;
  hover: Rect | null;
  selected: Rect[];
  box: Rect | null;
  guides: Guide[];
  gaps: Gap[];
  marquee: Rect | null;
  editable: boolean;
  showHandles: boolean;
  points: { x: number; y: number }[];
  onHandle: (event: ReactPointerEvent, handle: Handle) => void;
  onRotate: (event: ReactPointerEvent) => void;
  onPoint: (event: ReactPointerEvent, index: number) => void;
}) {
  const screen = (r: Rect): Rect => ({
    x: view.x + r.x * view.zoom,
    y: view.y + r.y * view.zoom,
    w: r.w * view.zoom,
    h: r.h * view.zoom,
  });
  const at = (x: number, y: number) => ({ x: view.x + x * view.zoom, y: view.y + y * view.zoom });
  const frame = box ? screen(box) : null;
  const small = frame ? frame.w < 24 || frame.h < 24 : false;
  return (
    <div aria-hidden="true" className="pointer-events-none absolute inset-0 overflow-hidden">
      {hover ? <Outline rect={screen(hover)} className="border-primary" /> : null}
      {selected.length > 1
        ? selected.map((r, i) => <Outline key={i} rect={screen(r)} className="border-primary/60" />)
        : null}
      {frame ? <Outline rect={frame} className="border-primary" /> : null}
      {guides.map((g, i) => {
        const a = g.axis === "x" ? at(g.at, g.from) : at(g.from, g.at);
        const b = g.axis === "x" ? at(g.at, g.to) : at(g.to, g.at);
        return (
          <div
            key={`g${i}`}
            className="absolute bg-primary"
            style={
              g.axis === "x"
                ? { left: a.x, top: a.y, width: 1, height: Math.max(1, b.y - a.y) }
                : { left: a.x, top: a.y, height: 1, width: Math.max(1, b.x - a.x) }
            }
          />
        );
      })}
      {gaps.map((g, i) => {
        const a = g.axis === "x" ? at(g.from, g.at) : at(g.at, g.from);
        const b = g.axis === "x" ? at(g.to, g.at) : at(g.at, g.to);
        return (
          <div key={`d${i}`}>
            <div
              className="absolute bg-primary"
              style={
                g.axis === "x"
                  ? { left: a.x, top: a.y, height: 1, width: Math.max(1, b.x - a.x) }
                  : { left: a.x, top: a.y, width: 1, height: Math.max(1, b.y - a.y) }
              }
            />
            <span
              className="absolute -translate-x-1/2 -translate-y-1/2 rounded bg-primary px-1 text-[10px] leading-4 font-medium text-primary-foreground tabular-nums"
              style={{ left: (a.x + b.x) / 2, top: (a.y + b.y) / 2 }}
            >
              {Math.round(g.size)}
            </span>
          </div>
        );
      })}
      {frame && box ? (
        <span
          className="absolute -translate-x-1/2 rounded bg-primary px-1.5 text-[11px] leading-5 font-medium text-primary-foreground tabular-nums"
          style={{ left: frame.x + frame.w / 2, top: frame.y + frame.h + 6 }}
        >
          {Math.round(box.w)} × {Math.round(box.h)}
        </span>
      ) : null}
      {frame && box && editable && showHandles
        ? HANDLES.filter((h) => !small || h.length === 2).map((handle) => {
            const p = handleAt(handle, frame);
            return (
              <span
                key={handle}
                data-handle={handle}
                className={cn(
                  "pointer-events-auto absolute size-2 -translate-x-1/2 -translate-y-1/2 border border-primary bg-background",
                  CURSOR[handle],
                )}
                style={{ left: p.x, top: p.y }}
                onPointerDown={(event) => onHandle(event, handle)}
              />
            );
          })
        : null}
      {frame && editable && showHandles ? (
        <>
          <div
            className="absolute bg-primary"
            style={{
              left: frame.x + frame.w / 2,
              top: frame.y - 20,
              width: 1,
              height: 20,
            }}
          />
          <span
            data-handle="rotate"
            className="pointer-events-auto absolute size-2.5 -translate-x-1/2 -translate-y-1/2 cursor-grab rounded-full border border-primary bg-background"
            style={{ left: frame.x + frame.w / 2, top: frame.y - 20 }}
            onPointerDown={onRotate}
          />
        </>
      ) : null}
      {frame && editable && points.length
        ? points.map((point, index) => (
            <span
              key={`p${index}`}
              data-point={index}
              className="pointer-events-auto absolute size-2.5 -translate-x-1/2 -translate-y-1/2 cursor-crosshair rounded-full border-2 border-primary bg-background"
              style={{
                left: frame.x + (point.x / 100) * frame.w,
                top: frame.y + (point.y / 100) * frame.h,
              }}
              onPointerDown={(event) => onPoint(event, index)}
            />
          ))
        : null}
      {marquee ? (
        <div
          className="absolute border border-primary bg-primary/10"
          style={screenStyle(screen(marquee))}
        />
      ) : null}
    </div>
  );
}

function screenStyle(r: Rect) {
  return { left: r.x, top: r.y, width: r.w, height: r.h };
}

function Outline({ rect, className }: { rect: Rect; className: string }) {
  return <div className={cn("absolute border", className)} style={screenStyle(rect)} />;
}
