import { useEffect, useState } from "react";
import { AppState, Appearance } from "react-native";
import { onAppearanceChoiceChange } from "./appearance";
import { refreshPalette } from "./material";

/**
 * Keeps the app's colours in step with the system palette.
 *
 * Returns a revision that changes whenever the palette did. Use it as a `key`
 * on the navigator: React Navigation holds screen content in a `StaticContainer`
 * that deliberately will not re-render just because an ancestor did, so a plain
 * re-render reaches the chrome and leaves the focused screen on its old colours.
 * Remounting is also what Android does by default on a theme change — this app
 * only opts out of it via `configChanges` in the manifest.
 *
 * Returning to the foreground is the signal, because changing the colour means
 * leaving for Settings or the wallpaper picker. `Appearance` covers a
 * dark/light flip arriving while the app is already up.
 */
export function useSystemPalette(): number {
  const [revision, setRevision] = useState(0);

  useEffect(() => {
    const sync = () => {
      if (refreshPalette()) setRevision((current) => current + 1);
    };
    // A wallpaper change can land a beat after the activity is handed the new
    // overlay, so re-read once more shortly after coming back.
    const settle = () => {
      sync();
      return setTimeout(sync, 350);
    };

    let pending: ReturnType<typeof setTimeout> | undefined;
    const app = AppState.addEventListener("change", (state) => {
      if (state === "active") pending = settle();
    });
    const appearance = Appearance.addChangeListener(sync);
    // A manual Light/Dark choice takes the same path as a system one, so there
    // is a single way colours ever change.
    const chosen = onAppearanceChoiceChange(sync);

    return () => {
      if (pending) clearTimeout(pending);
      app.remove();
      appearance.remove();
      chosen();
    };
  }, []);

  return revision;
}
