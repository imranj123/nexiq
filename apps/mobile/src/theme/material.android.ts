import { getMaterialColors, isDynamicColorAvailable } from "@expo/ui/jetpack-compose";
import { resolvedScheme } from "./appearance";
import type { AppPalette } from "./palette";

function read(): AppPalette {
  // Spread into a plain object: the native palette may be frozen, and this one
  // has to stay writable for `refreshPalette`.
  return { ...getMaterialColors({ scheme: resolvedScheme() }) };
}

/**
 * Material You. On Android 12+ these roles come from the user's wallpaper; on
 * older releases they fall back to the Material 3 baseline.
 *
 * Light or dark comes from {@link resolvedScheme} — the operator's choice, or
 * the phone's when they have not made one. Every Compose `Host` must be given
 * the same scheme, or its surfaces disagree with the React Native chrome around
 * them.
 *
 * The object identity is deliberately stable. Every `palette.x` read in the app
 * holds this exact reference, so a new system palette is written *into* it
 * rather than replacing it — see {@link refreshPalette}.
 */
export const palette: AppPalette = read();

/**
 * Re-reads the system palette, writing any change into {@link palette}.
 * Returns whether anything actually moved.
 *
 * This exists because nothing else would ever re-read it. `MainActivity`
 * declares `assetsPaths` in `configChanges`, which is the resource-overlay
 * change a Material You colour change arrives as — so Android hands it over
 * without recreating the activity, the JS context survives, and a palette read
 * once at module load stays frozen until the process is killed.
 *
 * It also covers a light/dark switch, since that changes every role at once.
 */
export function refreshPalette(): boolean {
  const next = read() as Record<string, string>;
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

export const usesDynamicColor = isDynamicColorAvailable;
