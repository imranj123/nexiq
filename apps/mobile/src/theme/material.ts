import type { AppPalette } from "./palette";

/**
 * Material 3 baseline dark roles for platforms without Material You. Keeps the
 * role names identical so screens never branch on platform.
 */
export const palette: AppPalette = {
  background: "#0a0a0aff",
  onBackground: "#e6e1e5ff",
  surface: "#0a0a0aff",
  onSurface: "#e6e1e5ff",
  surfaceVariant: "#49454fff",
  onSurfaceVariant: "#cac4d0ff",
  surfaceContainerLowest: "#050505ff",
  surfaceContainerLow: "#1d1b20ff",
  surfaceContainer: "#211f26ff",
  surfaceContainerHigh: "#2b2930ff",
  surfaceContainerHighest: "#36343bff",
  primary: "#d0bcffff",
  onPrimary: "#381e72ff",
  primaryContainer: "#4f378bff",
  onPrimaryContainer: "#eaddffff",
  secondary: "#ccc2dcff",
  secondaryContainer: "#4a4458ff",
  onSecondaryContainer: "#e8def8ff",
  tertiary: "#efb8c8ff",
  tertiaryContainer: "#633b48ff",
  onTertiaryContainer: "#ffd8e4ff",
  error: "#f2b8b5ff",
  onError: "#601410ff",
  errorContainer: "#8c1d18ff",
  onErrorContainer: "#f9dedcff",
  outline: "#938f99ff",
  outlineVariant: "#49454fff",
  inverseSurface: "#e6e1e5ff",
  inverseOnSurface: "#313033ff",
  inversePrimary: "#6750a4ff",
};

/**
 * Platforms without Material You have a fixed palette, so there is never
 * anything to re-read. Kept so the module surface matches the Android one.
 */
export function refreshPalette(): boolean {
  return false;
}

export const usesDynamicColor = false;
