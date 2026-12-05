import type { CSSProperties } from "react";
import { clamp } from "./board-metrics";

export type LayerWeight = "" | "regular" | "medium" | "bold";
export type LayerAlign = "" | "start" | "center";
export type LayerShape = "" | "rect" | "round" | "circle";
export type LayerFit = "" | "cover" | "contain";

export type LayerShadow = { x: number; y: number; blur: number; color: string };

/** Designer chrome shared by a board piece and a card part. */
export type LayerChrome = {
  name: string;
  hidden: boolean;
  locked: boolean;
  rotation: number;
  opacity: number;
  radius: number;
  stroke: string;
  stroke_width: number;
  weight: LayerWeight;
  fill_to: string;
  fill_angle: number;
  shadow: LayerShadow;
};

export const EMPTY_SHADOW: LayerShadow = { x: 0, y: 0, blur: 0, color: "" };

export const EMPTY_CHROME: LayerChrome = {
  name: "",
  hidden: false,
  locked: false,
  rotation: 0,
  opacity: 0,
  radius: 0,
  stroke: "",
  stroke_width: 0,
  weight: "",
  fill_to: "",
  fill_angle: 0,
  shadow: EMPTY_SHADOW,
};

const WEIGHTS = new Set(["regular", "medium", "bold"]);
const HEX = /^#[0-9A-Fa-f]{6}([0-9A-Fa-f]{2})?$/;

function int(value: unknown, min: number, max: number, fallback = 0) {
  const n = typeof value === "number" ? value : Number(value);
  if (!Number.isFinite(n)) return fallback;
  return Math.min(max, Math.max(min, Math.round(n)));
}

export function parseChrome(raw: Record<string, unknown>): LayerChrome {
  const weight =
    typeof raw.weight === "string" && WEIGHTS.has(raw.weight) ? (raw.weight as LayerWeight) : "";
  const fill_to = typeof raw.fill_to === "string" && HEX.test(raw.fill_to) ? raw.fill_to : "";
  return {
    name: typeof raw.name === "string" ? raw.name.slice(0, 40) : "",
    hidden: raw.hidden === true,
    locked: raw.locked === true,
    rotation: int(raw.rotation, -180, 180),
    opacity: int(raw.opacity, 0, 100),
    radius: int(raw.radius, 0, 200),
    stroke: typeof raw.stroke === "string" && HEX.test(raw.stroke) ? raw.stroke : "",
    stroke_width: int(raw.stroke_width, 0, 40),
    weight,
    fill_to,
    fill_angle: int(raw.fill_angle, 0, 360),
    shadow: parseShadow(raw.shadow),
  };
}

function parseShadow(raw: unknown): LayerShadow {
  if (!raw || typeof raw !== "object") return { ...EMPTY_SHADOW };
  const o = raw as Record<string, unknown>;
  const color = typeof o.color === "string" && HEX.test(o.color) ? o.color : "";
  const x = int(o.x, -80, 80);
  const y = int(o.y, -80, 80);
  const blur = int(o.blur, 0, 24);
  if (!color || (x === 0 && y === 0 && blur === 0)) return { ...EMPTY_SHADOW };
  return { x, y, blur, color };
}

export function paintedShadow(shadow: LayerShadow) {
  return HEX.test(shadow.color) && (shadow.x !== 0 || shadow.y !== 0 || shadow.blur > 0);
}

/** Keys the API should persist; omit empty so old boards stay sparse. */
export function paintPayload(chrome: Pick<LayerChrome, "fill_to" | "fill_angle" | "shadow">) {
  return {
    fill_to: chrome.fill_to || undefined,
    fill_angle: chrome.fill_to ? chrome.fill_angle || undefined : undefined,
    shadow: paintedShadow(chrome.shadow) ? chrome.shadow : undefined,
  };
}

/** Solid fill, or a two-stop linear gradient. CSS 0deg is to-top, so add 90. */
export function fillStyle(color: string, chrome: LayerChrome, _scale = 1): CSSProperties {
  if (chrome.fill_to) {
    const deg = (chrome.fill_angle + 90) % 360;
    return { background: `linear-gradient(${deg}deg, ${color}, ${chrome.fill_to})` };
  }
  return { background: color };
}

export function shadowStyle(chrome: LayerChrome, scale: number): CSSProperties {
  if (!paintedShadow(chrome.shadow)) return {};
  const { x, y, blur, color } = chrome.shadow;
  return { boxShadow: `${cssPx(x * scale)} ${cssPx(y * scale)} ${cssPx(blur * scale)} ${color}` };
}

function cssPx(n: number) {
  return `${Math.round(n * 10) / 10}px`;
}

/** 0 or omitted is fully opaque, matching the cloud. */
export function paintedOpacity(opacity: number) {
  return opacity > 0 ? clamp(opacity, 0, 100) / 100 : 1;
}

/** CSS the wrapper around a piece uses so the admin matches the TV. */
export function chromeBoxStyle(chrome: LayerChrome): CSSProperties {
  return {
    transform: chrome.rotation ? `rotate(${chrome.rotation}deg)` : undefined,
    opacity: paintedOpacity(chrome.opacity),
    visibility: chrome.hidden ? "hidden" : undefined,
    pointerEvents: chrome.hidden ? "none" : undefined,
  };
}

export function strokeStyle(chrome: LayerChrome, scale: number): CSSProperties {
  if (chrome.stroke_width <= 0 || !chrome.stroke) return {};
  return { border: `${chrome.stroke_width * scale}px solid ${chrome.stroke}` };
}

export function radiusPx(chrome: LayerChrome, scale: number, shape: LayerShape) {
  if (shape === "circle") return 999;
  if (chrome.radius > 0) return chrome.radius * scale;
  if (shape === "round") return 18 * scale;
  return 0;
}
