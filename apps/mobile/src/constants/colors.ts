/**
 * Material 3 surface roles, tuned to NEXIQ's near-black palette. Dark M3 draws
 * hierarchy with progressively lighter neutral tones instead of outlines, so
 * containers step up from the background rather than being drawn around.
 */
const surfaces = {
  surfaceContainerLowest: "#0a0a0a",
  surfaceContainerLow: "#141414",
  surfaceContainer: "#1a1a1a",
  surfaceContainerHigh: "#212121",
  surfaceContainerHighest: "#2b2b2b",
} as const;

/** Material 3 corner size tokens. */
export const shape = {
  extraSmall: 4,
  small: 8,
  medium: 12,
  large: 16,
  extraLarge: 28,
  full: 999,
} as const;

export const colors = {
  bg: "#0a0a0a",
  ...surfaces,
  surface: "rgba(255,255,255,0.06)",
  surfaceBorder: "rgba(255,255,255,0.12)",
  /** Pill behind the selected navigation item. */
  secondaryContainer: "#2f2f2f",
  text: "#f5f5f5",
  textMuted: "#888888",
  textDim: "#666666",
  primary: "#f5f5f5",
  primaryText: "#0a0a0a",
  danger: "#ef4444",
  /** Flattened M3 error container against the background. */
  errorContainer: "#261111",
  online: "#22c55e",
  offline: "#888888",
  chip: "rgba(255,255,255,0.08)",
  chipActive: "rgba(245,245,245,0.16)",
  errorBg: "rgba(239,68,68,0.12)",
  success: "#22c55e",
} as const;
