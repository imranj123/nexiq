import { resolvedScheme, type Scheme } from "./appearance";
import type { AppPalette } from "./palette";

/**
 * iOS draws with Apple's semantic system colours, not Material roles. The role
 * *names* are kept so screens never branch on platform, but each one is filled
 * with the UIKit colour that plays the same part:
 *
 * - `background` is a warm neutral ground and `surfaceContainer*` the soft
 *   cards on it — the NEXIQ look on iOS, in place of Apple's cool greys.
 * - `inverseSurface` is the dark hero card (a summary, a device's headline
 *   numbers), dark in both appearances; `inverseOnSurface` is its text.
 * - `onSurface*` play `label` / `secondaryLabel`, warmed to match.
 * - `primary` is the app tint: NEXIQ orange on iOS. It is set a touch lighter
 *   in dark mode, as Apple's system colours are, so it holds its contrast on
 *   black. Android keeps its Material You colours; this file is iOS only.
 *
 * Hex values rather than `PlatformColor` because SwiftUI modifiers and
 * `AppPalette` both take plain strings; {@link refreshPalette} swaps them on a
 * light/dark change. Error keeps Apple's system red.
 */
const SCHEMES: Record<Scheme, AppPalette> = {
  dark: {
    background: "#0f0e0dff",
    onBackground: "#f5f3f0ff",
    surface: "#0f0e0dff",
    onSurface: "#f5f3f0ff",
    surfaceVariant: "#1d1b1aff",
    onSurfaceVariant: "#a8a29cff",
    surfaceContainerLowest: "#0f0e0dff",
    surfaceContainerLow: "#1a1817ff",
    surfaceContainer: "#1d1b1aff",
    surfaceContainerHigh: "#2a2826ff",
    surfaceContainerHighest: "#363330ff",
    primary: "#f26a35ff",
    onPrimary: "#ffffffff",
    primaryContainer: "#f26a3533",
    onPrimaryContainer: "#ff9466ff",
    secondary: "#8e8e93ff",
    secondaryContainer: "#2a2826ff",
    onSecondaryContainer: "#f5f3f0ff",
    tertiary: "#bf5af2ff",
    tertiaryContainer: "#bf5af233",
    onTertiaryContainer: "#da8fffff",
    error: "#ff453aff",
    onError: "#ffffffff",
    errorContainer: "#ff453a33",
    onErrorContainer: "#ff6961ff",
    outline: "#4a4643ff",
    outlineVariant: "#2f2c2aff",
    inverseSurface: "#2a2826ff",
    inverseOnSurface: "#f5f3f0ff",
    inversePrimary: "#e5561fff",
  },
  light: {
    background: "#ecebe8ff",
    onBackground: "#1c1b1aff",
    surface: "#ecebe8ff",
    onSurface: "#1c1b1aff",
    surfaceVariant: "#f8f7f5ff",
    onSurfaceVariant: "#7a756fff",
    surfaceContainerLowest: "#ffffffff",
    surfaceContainerLow: "#f8f7f5ff",
    surfaceContainer: "#f8f7f5ff",
    surfaceContainerHigh: "#e3e1ddff",
    surfaceContainerHighest: "#d8d5d0ff",
    primary: "#e5561fff",
    onPrimary: "#ffffffff",
    primaryContainer: "#e5561f1f",
    onPrimaryContainer: "#a8360cff",
    secondary: "#8e8e93ff",
    secondaryContainer: "#e3e1ddff",
    onSecondaryContainer: "#1c1b1aff",
    tertiary: "#af52deff",
    tertiaryContainer: "#af52de1f",
    onTertiaryContainer: "#8944abff",
    error: "#ff3b30ff",
    onError: "#ffffffff",
    errorContainer: "#ff3b301f",
    onErrorContainer: "#d70015ff",
    outline: "#c9c5bfff",
    outlineVariant: "#e3e1ddff",
    inverseSurface: "#2b2927ff",
    inverseOnSurface: "#f8f7f5ff",
    inversePrimary: "#f26a35ff",
  },
};

/** Stable identity, same contract as the Android palette — see its docs. */
export const palette: AppPalette = { ...SCHEMES[resolvedScheme()] };

/** Writes the current scheme's colours into {@link palette}. */
export function refreshPalette(): boolean {
  const next = SCHEMES[resolvedScheme()] as unknown as Record<string, string>;
  const live = palette as unknown as Record<string, string>;
  let changed = false;
  for (const role of Object.keys(next)) {
    if (live[role] !== next[role]) {
      live[role] = next[role];
      changed = true;
    }
  }
  return changed;
}

export const usesDynamicColor = false;
