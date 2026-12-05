/**
 * The TV's sizes, in the TV's pixels. Every number here is the player's
 * (player/lib/widgets/menu_board.dart): change one side and the other drifts.
 */

export const STAGE_W = 1920;
export const STAGE_H = 1080;

/** `_DesignBoard`: text and padding grow with the board's height. */
export function stageScale(height = STAGE_H) {
  return clamp(height / 900, 0.55, 1.6);
}

/** `_Piece`: a missing or zero size is 28. */
export function pieceSize(size: number, scale: number) {
  return (size > 0 ? size : 28) * scale;
}

export function titleFont(size: number, scale: number) {
  return pieceSize(size, scale);
}

export function badgeMetrics(size: number, scale: number) {
  return { font: pieceSize(size, scale) * 0.7, padX: 18 * scale, padY: 8 * scale };
}

export function barMetrics(size: number, scale: number) {
  return { font: pieceSize(size, scale) * 0.55, padX: 16 * scale, tracking: 1.2 };
}

/** `_ProductBlock` without parts: one row a product. */
export function rowMetrics(size: number, scale: number, cutout: boolean) {
  const s = pieceSize(size, scale);
  return {
    heading: s * 0.45,
    headingTop: 8 * scale,
    headingBottom: 4 * scale,
    text: s * 0.42,
    photo: cutout ? s * 0.9 : s * 0.7,
    gap: 8 * scale,
    padY: 3 * scale,
  };
}

/** `_ProductBlock` with parts: 3:4 cards in a row, as tall as fits. */
export function cardRow(
  width: number,
  height: number,
  count: number,
  size: number,
  scale: number,
  heading: boolean,
) {
  const gap = 12 * scale;
  const n = Math.max(1, count);
  const head = heading ? pieceSize(size, scale) * 0.7 : 0;
  const availH = Math.max(1, height - head);
  const availW = Math.max(1, width - gap * (n - 1));
  let cardW = availH * 0.75;
  if (cardW * n > availW) cardW = availW / n;
  const cardH = Math.min(availH, cardW / 0.75);
  return { gap, head, headFont: pieceSize(size, scale) * 0.45, cardW, cardH };
}

/** `_CardLayer._words`: the line fits its box, between 8 and 32 px. */
export function partText(line: string, size: number, width: number, height: number, scale: number) {
  const w = width <= 0 ? 1 : width;
  const h = height <= 0 ? 1 : height;
  const padX = w * 0.1;
  const padY = h * 0.16;
  const innerW = Math.max(1, w - padX * 2);
  const innerH = Math.max(1, h - padY * 2);
  const designed = (size > 0 ? size : 22) * scale;
  const fromLine = (innerW / Math.max(line.length, 1)) * 1.5;
  const font = clamp(Math.min(designed, Math.min(fromLine, innerH * 0.7)), 8, 32);
  return { font, padX, padY };
}

/** `_CardLayer._picture`: a rounded shape's corner. */
export function partRadius(shape: string, scale: number) {
  if (shape === "circle") return "50%";
  if (shape === "round") return `${18 * scale}px`;
  return "0";
}

/** `MenuLook.radius`. */
export function lookRadius(radius: string) {
  if (radius === "sharp") return 0;
  if (radius === "round") return 28;
  return 12;
}

/** `_weight`. */
export function lookWeight(weight: string) {
  if (weight === "regular") return 400;
  if (weight === "medium") return 500;
  if (weight === "bold") return 700;
  return 600;
}

/** `_hex`: `#RRGGBB` or `#RRGGBBAA`, else the fallback. CSS reads both the same way. */
export function hexColor(value: string | undefined, fallback: string) {
  const raw = (value ?? "").trim();
  return /^#([0-9A-Fa-f]{6}|[0-9A-Fa-f]{8})$/.test(raw) ? raw : fallback;
}

/** `_onAccent`: dark words on a light accent, white on a dark one. */
export function onAccent(color: string) {
  const hex = /^#[0-9A-Fa-f]{6}/.test(color) ? color.slice(1, 7) : "000000";
  const n = Number.parseInt(hex, 16);
  const luma = (((n >> 16) & 255) * 0.299 + ((n >> 8) & 255) * 0.587 + (n & 255) * 0.114) / 255;
  return luma > 0.6 ? "#1a1a1a" : "#ffffff";
}

/** Percent of the board to pixels, and back. */
export function toPx(pct: number, span: number) {
  return (pct / 100) * span;
}

export function toPct(px: number, span: number) {
  return span > 0 ? (px / span) * 100 : 0;
}

export function clamp(n: number, min: number, max: number) {
  return Math.min(max, Math.max(min, n));
}
