import { useRef, type PointerEvent as ReactPointerEvent } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { cn } from "@/lib/utils";

/** One piece of a free board, placed as a percentage of the screen. */
export type BoardElement = {
  id: string;
  kind: "text" | "products" | "badge" | "bar";
  x: number;
  y: number;
  w: number;
  h: number;
  text: string;
  size: number;
  color: string;
  enter: "none" | "fade" | "rise" | "pop";
  delay: number;
};

type DragMode = "move" | "resize";

const ENTERS = [
  ["none", "Still"],
  ["fade", "Fade"],
  ["rise", "Rise"],
  ["pop", "Pop"],
] as const;

const clamp = (n: number, min: number, max: number) => Math.min(max, Math.max(min, n));
const snap = (n: number) => Math.round(n * 2) / 2;

function pieceName(el: BoardElement) {
  if (el.kind === "products") return "Products";
  if (el.kind === "badge") return el.text || "Offer";
  if (el.kind === "bar") return el.text || "Bar";
  return el.text || "Title";
}

/**
 * The screen, drawn the same way a layout's zones are: drag to move, the
 * corner to resize, arrow keys to nudge.
 */
export function MenuCanvas({
  elements,
  background,
  accent,
  ink,
  disabled,
  selectedId,
  onSelect,
  onChange,
  sampleItems,
}: {
  elements: BoardElement[];
  background: string;
  accent: string;
  ink: string;
  disabled: boolean;
  selectedId: string | null;
  onSelect: (id: string | null) => void;
  onChange: (elements: BoardElement[]) => void;
  sampleItems?: { name: string; price: string }[];
}) {
  const canvas = useRef<HTMLDivElement>(null);
  const drag = useRef<{
    id: string;
    mode: DragMode;
    x: number;
    y: number;
    orig: BoardElement;
  } | null>(null);
  const update = (id: string, patch: Partial<BoardElement>) => {
    onChange(elements.map((el) => (el.id === id ? { ...el, ...patch } : el)));
  };
  const down = (e: ReactPointerEvent, el: BoardElement, mode: DragMode) => {
    if (disabled) return;
    e.preventDefault();
    e.stopPropagation();
    onSelect(el.id);
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    drag.current = { id: el.id, mode, x: e.clientX, y: e.clientY, orig: { ...el } };
  };
  const move = (e: ReactPointerEvent) => {
    const d = drag.current;
    const rect = canvas.current?.getBoundingClientRect();
    if (!d || !rect) return;
    const dx = ((e.clientX - d.x) / rect.width) * 100;
    const dy = ((e.clientY - d.y) / rect.height) * 100;
    if (d.mode === "move") {
      update(d.id, {
        x: snap(clamp(d.orig.x + dx, 0, 100 - d.orig.w)),
        y: snap(clamp(d.orig.y + dy, 0, 100 - d.orig.h)),
      });
    } else {
      update(d.id, {
        w: snap(clamp(d.orig.w + dx, 4, 100 - d.orig.x)),
        h: snap(clamp(d.orig.h + dy, 4, 100 - d.orig.y)),
      });
    }
  };
  const up = (e: ReactPointerEvent) => {
    try {
      (e.currentTarget as HTMLElement).releasePointerCapture(e.pointerId);
    } catch {
      // Already released.
    }
    drag.current = null;
  };
  const key = (e: React.KeyboardEvent, el: BoardElement) => {
    if (disabled) return;
    const step = e.shiftKey ? 5 : 1;
    const moves: Record<string, [number, number]> = {
      ArrowLeft: [-step, 0],
      ArrowRight: [step, 0],
      ArrowUp: [0, -step],
      ArrowDown: [0, step],
    };
    const delta = moves[e.key];
    if (!delta) return;
    e.preventDefault();
    update(el.id, {
      x: clamp(el.x + delta[0], 0, 100 - el.w),
      y: clamp(el.y + delta[1], 0, 100 - el.h),
    });
  };

  const bg = /^#[0-9A-Fa-f]{6}$/.test(background) ? background : "#121214";
  const accentColor = /^#[0-9A-Fa-f]{6}$/.test(accent) ? accent : "#ffb020";
  const inkColor = /^#[0-9A-Fa-f]{6}$/.test(ink) ? ink : "#ffffff";

  return (
    <div
      ref={canvas}
      className="relative aspect-video touch-none overflow-hidden rounded-xl border"
      style={{ background: bg }}
      onPointerDown={() => onSelect(null)}
    >
      {elements.map((el) => (
        <div
          key={el.id}
          role="button"
          tabIndex={0}
          aria-label={pieceName(el)}
          aria-pressed={selectedId === el.id}
          className={cn(
            "absolute cursor-move overflow-hidden rounded-lg border-2 bg-card/80 text-left backdrop-blur select-none focus-visible:outline-none",
            selectedId === el.id ? "border-primary shadow-lg" : "border-border",
            disabled && "cursor-default",
          )}
          style={{
            left: `${el.x}%`,
            top: `${el.y}%`,
            width: `${el.w}%`,
            height: `${el.h}%`,
            zIndex: selectedId === el.id ? 10 : 1,
          }}
          onPointerDown={(e) => down(e, el, "move")}
          onPointerMove={move}
          onPointerUp={up}
          onFocus={() => onSelect(el.id)}
          onKeyDown={(e) => key(e, el)}
        >
          <PieceView
            element={el}
            accent={accentColor}
            ink={inkColor}
            sampleItems={sampleItems}
          />
          {!disabled && (
            <span
              aria-hidden="true"
              className="absolute right-0 bottom-0 size-4 cursor-nwse-resize rounded-tl-md bg-primary"
              onPointerDown={(e) => down(e, el, "resize")}
              onPointerMove={move}
              onPointerUp={up}
            />
          )}
        </div>
      ))}
    </div>
  );
}

/** The fields for the piece selected on the screen. */
export function PieceInspector({
  element,
  accent,
  disabled,
  onChange,
  onRemove,
}: {
  element: BoardElement;
  accent: string;
  disabled: boolean;
  onChange: (patch: Partial<BoardElement>) => void;
  onRemove: () => void;
}) {
  return (
    <div className="grid gap-4">
      {element.kind !== "products" ? (
        <div className="grid gap-2">
          <Label htmlFor="piece-text">Words</Label>
          <Input
            id="piece-text"
            value={element.text}
            disabled={disabled}
            onChange={(e) => onChange({ text: e.target.value.slice(0, 120) })}
          />
        </div>
      ) : (
        <p className="text-xs text-muted-foreground">
          Shows this menu’s products, prices, and photos.
        </p>
      )}
      <div className="grid gap-2">
        <Label htmlFor="piece-color">Colour</Label>
        <div className="flex items-center gap-2">
          <Input
            id="piece-color"
            type="color"
            className="h-9 w-14 p-1"
            value={/^#[0-9A-Fa-f]{6}$/.test(element.color) ? element.color : accent || "#ffb020"}
            disabled={disabled}
            onChange={(e) => onChange({ color: e.target.value })}
          />
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={disabled}
            onClick={() => onChange({ color: "" })}
          >
            Use the look
          </Button>
        </div>
      </div>
      <div className="grid gap-2">
        <Label htmlFor="piece-size">Size</Label>
        <Input
          id="piece-size"
          type="number"
          min={0}
          max={120}
          value={element.size}
          disabled={disabled}
          onChange={(e) => onChange({ size: clamp(Number(e.target.value) || 0, 0, 120) })}
        />
      </div>
      <div className="grid gap-2">
        <Label htmlFor="piece-enter">Entrance</Label>
        <Select
          value={element.enter}
          disabled={disabled}
          onValueChange={(enter) => {
            if (enter === "none" || enter === "fade" || enter === "rise" || enter === "pop")
              onChange({ enter });
          }}
        >
          <SelectTrigger id="piece-enter" className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {ENTERS.map(([id, label]) => (
              <SelectItem key={id} value={id}>
                {label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <div className="grid gap-2">
        <Label htmlFor="piece-delay">Wait, ms</Label>
        <Input
          id="piece-delay"
          type="number"
          min={0}
          max={4000}
          step={50}
          value={element.delay}
          disabled={disabled}
          onChange={(e) => onChange({ delay: clamp(Number(e.target.value) || 0, 0, 4000) })}
        />
      </div>
      <div className="grid grid-cols-2 gap-2">
        {(["x", "y", "w", "h"] as const).map((key) => (
          <div key={key} className="grid gap-1">
            <Label htmlFor={`piece-${key}`} className="text-xs text-muted-foreground uppercase">
              {key} %
            </Label>
            <Input
              id={`piece-${key}`}
              type="number"
              min={0}
              max={100}
              step={0.5}
              value={element[key]}
              disabled={disabled}
              onChange={(e) =>
                onChange({
                  [key]: clamp(
                    Number(e.target.value) || 0,
                    key === "w" || key === "h" ? 4 : 0,
                    100,
                  ),
                })
              }
            />
          </div>
        ))}
      </div>
      <Button type="button" variant="outline" disabled={disabled} onClick={onRemove}>
        Remove
      </Button>
    </div>
  );
}

function PieceView({
  element,
  accent,
  ink,
  sampleItems,
}: {
  element: BoardElement;
  accent: string;
  ink: string;
  sampleItems?: { name: string; price: string }[];
}) {
  const color = /^#[0-9A-Fa-f]{6}$/.test(element.color)
    ? element.color
    : element.kind === "text"
      ? ink
      : accent;
  if (element.kind === "products") {
    const lines = sampleItems ?? [];
    return (
      <div
        className="h-full w-full p-2 text-left"
        style={{ color: ink, fontSize: Math.max(10, element.size * 0.28) }}
      >
        {lines.length === 0 ? (
          <p className="text-xs opacity-70">Your menu items appear here after you add them.</p>
        ) : (
          lines.slice(0, 4).map((line) => (
            <div key={line.name} className="flex justify-between gap-2">
              <span className="truncate">{line.name}</span>
              <span className="shrink-0" style={{ color: accent }}>
                {line.price}
              </span>
            </div>
          ))
        )}
      </div>
    );
  }
  if (element.kind === "badge") {
    return (
      <span
        className="inline-block rounded-full px-3 py-1 font-extrabold"
        style={{ background: color, color: "#1a1a1a", fontSize: Math.max(11, element.size * 0.45) }}
      >
        {element.text || "Offer"}
      </span>
    );
  }
  if (element.kind === "bar") {
    return (
      <div
        className="flex h-full items-center px-3 font-extrabold tracking-wide"
        style={{ background: color, color: "#1a1a1a", fontSize: Math.max(11, element.size * 0.4) }}
      >
        {element.text}
      </div>
    );
  }
  return (
    <div
      className="p-2 font-extrabold leading-none"
      style={{ color, fontSize: Math.max(12, element.size * 0.4) }}
    >
      {element.text}
    </div>
  );
}
