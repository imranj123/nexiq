import { resolvedScheme, type Scheme } from "./appearance";
import type { AppPalette } from "./palette";

/**
 * iOS draws with Apple's semantic system colours, not Material roles. The role
 * *names* are kept so screens never branch on platform, but each one is filled
 * with the UIKit colour that plays the same part:
 *
 * - `background` is a system grouped ground and `surfaceContainer*` the
 *   opaque content cards on it.
 * - `inverseSurface` is the dark hero card (a summary, a device's headline
 *   numbers), dark in both appearances; `inverseOnSurface` is its text.
 * - `onSurface*` play `label` / `secondaryLabel`.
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
    background: "#000000ff",
    onBackground: "#f2f2f7ff",
    surface: "#000000ff",
    onSurface: "#f2f2f7ff",
    surfaceVariant: "#1c1c1eff",
    onSurfaceVariant: "#aeaeb2ff",
    surfaceContainerLowest: "#000000ff",
    surfaceContainerLow: "#1c1c1eff",
    surfaceContainer: "#1c1c1eff",
    surfaceContainerHigh: "#2c2c2eff",
    surfaceContainerHighest: "#3a3a3cff",
    primary: "#f26a35ff",
    onPrimary: "#ffffffff",
    primaryContainer: "#f26a3533",
    onPrimaryContainer: "#ff9466ff",
    secondary: "#8e8e93ff",
    secondaryContainer: "#2c2c2eff",
    onSecondaryContainer: "#f2f2f7ff",
    tertiary: "#bf5af2ff",
    tertiaryContainer: "#bf5af233",
    onTertiaryContainer: "#da8fffff",
    error: "#ff453aff",
    onError: "#ffffffff",
    errorContainer: "#ff453a33",
    onErrorContainer: "#ff6961ff",
    outline: "#545458ff",
    outlineVariant: "#38383aff",
    inverseSurface: "#2c2c2eff",
    inverseOnSurface: "#f2f2f7ff",
    inversePrimary: "#e5561fff",
  },
  light: {
    background: "#f2f2f7ff",
    onBackground: "#1c1c1eff",
    surface: "#f2f2f7ff",
    onSurface: "#1c1c1eff",
    surfaceVariant: "#ffffffff",
    onSurfaceVariant: "#636366ff",
    surfaceContainerLowest: "#ffffffff",
    surfaceContainerLow: "#ffffffff",
    surfaceContainer: "#ffffffff",
    surfaceContainerHigh: "#e5e5eaff",
    surfaceContainerHighest: "#d1d1d6ff",
    primary: "#e5561fff",
    onPrimary: "#ffffffff",
    primaryContainer: "#e5561f1f",
    onPrimaryContainer: "#a8360cff",
    secondary: "#8e8e93ff",
    secondaryContainer: "#e5e5eaff",
    onSecondaryContainer: "#1c1c1eff",
    tertiary: "#af52deff",
    tertiaryContainer: "#af52de1f",
    onTertiaryContainer: "#8944abff",
    error: "#ff3b30ff",
    onError: "#ffffffff",
    errorContainer: "#ff3b301f",
    onErrorContainer: "#d70015ff",
    outline: "#c7c7ccff",
    outlineVariant: "#e5e5eaff",
    inverseSurface: "#1c1c1eff",
    inverseOnSurface: "#ffffffff",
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
