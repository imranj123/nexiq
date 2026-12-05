import { useState, type KeyboardEvent, type PointerEvent as ReactPointerEvent } from "react";
import { Input } from "@/components/ui/input";
import { cn } from "@/lib/utils";
import { clamp } from "./board-metrics";

/**
 * A number with a short label. Drag the label left or right to change it
 * (Shift for tens); type and press Enter, or use the arrow keys.
 */
export function NumberField({
  id,
  label,
  value,
  min,
  max,
  step = 1,
  disabled,
  title,
  onChange,
  onDone,
}: {
  id: string;
  label: string;
  value: number;
  min: number;
  max: number;
  step?: number;
  disabled?: boolean;
  title?: string;
  onChange: (value: number) => void;
  onDone?: () => void;
}) {
  const [draft, setDraft] = useState<string | null>(null);
  const shown = draft ?? String(Math.round(value * 100) / 100);
  const set = (next: number) => onChange(clamp(Math.round(next / step) * step, min, max));
  const commit = () => {
    if (draft === null) return;
    const n = Number(draft);
    if (draft.trim() !== "" && Number.isFinite(n)) set(n);
    setDraft(null);
    onDone?.();
  };
  const keys = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === "Enter") {
      commit();
      event.currentTarget.blur();
    } else if (event.key === "Escape") {
      setDraft(null);
      event.currentTarget.blur();
    } else if (event.key === "ArrowUp" || event.key === "ArrowDown") {
      event.preventDefault();
      setDraft(null);
      set(value + (event.key === "ArrowUp" ? 1 : -1) * step * (event.shiftKey ? 10 : 1));
    }
  };
  const scrub = (event: ReactPointerEvent<HTMLLabelElement>) => {
    if (disabled || event.button !== 0) return;
    event.preventDefault();
    const start = event.clientX;
    const from = value;
    const move = (e: PointerEvent) => {
      const moved = Math.round(e.clientX - start);
      set(from + moved * step * (e.shiftKey ? 10 : 1));
    };
    const up = () => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", up);
      onDone?.();
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", up);
  };
  return (
    <div className="flex h-8 min-w-0 items-center rounded-md border bg-muted/40 focus-within:border-ring focus-within:ring-2 focus-within:ring-ring/30">
      <label
        htmlFor={id}
        title={title}
        onPointerDown={scrub}
        className={cn(
          "flex h-full w-7 shrink-0 items-center justify-center text-[11px] font-medium text-muted-foreground select-none",
          !disabled && "cursor-ew-resize hover:text-foreground",
        )}
      >
        {label}
      </label>
      <Input
        id={id}
        inputMode="decimal"
        value={shown}
        disabled={disabled}
        className="h-full min-w-0 border-0 bg-transparent px-1 text-xs tabular-nums shadow-none focus-visible:ring-0"
        onChange={(e) => setDraft(e.target.value)}
        onBlur={commit}
        onKeyDown={keys}
      />
    </div>
  );
}

/** A colour: the swatch, its hex, and a way back to the look's colour. */
export function ColorField({
  id,
  label,
  value,
  fallback,
  disabled,
  onChange,
  onReset,
}: {
  id: string;
  label: string;
  value: string;
  fallback: string;
  disabled?: boolean;
  onChange: (hex: string) => void;
  onReset?: () => void;
}) {
  const hex = /^#[0-9A-Fa-f]{6}/.test(value) ? value.slice(0, 7) : fallback;
  const [draft, setDraft] = useState<string | null>(null);
  const commit = () => {
    if (draft !== null && /^#?[0-9A-Fa-f]{6}$/.test(draft.trim())) {
      const next = draft.trim().startsWith("#") ? draft.trim() : `#${draft.trim()}`;
      onChange(next.toLowerCase());
    }
    setDraft(null);
  };
  return (
    <div className="grid gap-1">
      <span className="text-xs text-muted-foreground">{label}</span>
      <div className="flex items-center gap-2">
        <div className="flex h-8 min-w-0 flex-1 items-center gap-2 rounded-md border bg-muted/40 pl-1">
          <input
            aria-label={`${label} swatch`}
            type="color"
            value={hex}
            disabled={disabled}
            onChange={(e) => onChange(e.target.value)}
            className="size-6 shrink-0 cursor-pointer rounded border-0 bg-transparent p-0"
          />
          <input
            id={id}
            aria-label={label}
            value={draft ?? (value ? hex.toUpperCase().slice(1) : "Look")}
            disabled={disabled}
            onChange={(e) => setDraft(e.target.value)}
            onFocus={() => setDraft(hex.slice(1))}
            onBlur={commit}
            onKeyDown={(e) => {
              if (e.key === "Enter") e.currentTarget.blur();
            }}
            className="min-w-0 flex-1 bg-transparent text-xs uppercase tabular-nums outline-none placeholder:normal-case placeholder:text-muted-foreground"
          />
        </div>
        {onReset ? (
          <button
            type="button"
            disabled={disabled || !value}
            onClick={onReset}
            className="shrink-0 rounded-md px-2 text-xs text-muted-foreground hover:text-foreground disabled:opacity-40"
          >
            Look
          </button>
        ) : null}
      </div>
    </div>
  );
}
