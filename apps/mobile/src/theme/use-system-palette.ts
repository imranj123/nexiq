import { useEffect, useState } from "react";
import { AppState, Appearance } from "react-native";
import { onAppearanceChoiceChange } from "./appearance";
import { refreshPalette } from "./material";

/**
 * Keeps the app's colours in step with the system palette.
 *
 * Returns the context revision consumed by each route. This updates native
 * surfaces without discarding navigation state or unsaved edits.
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
      if (state === "active") {
        clearTimeout(pending);
        pending = settle();
      }
    });
    const appearance = Appearance.addChangeListener(sync);
    // A manual Light/Dark choice takes the same path as a system one, so there
    // is a single way colours ever change.
    const chosen = onAppearanceChoiceChange(() => {
      refreshPalette();
      // Scheme changes also affect native hosts/chrome, even when role values
      // remain the same (for example a temporarily unavailable native palette).
      setRevision((current) => current + 1);
    });

    return () => {
      if (pending) clearTimeout(pending);
      app.remove();
      appearance.remove();
      chosen();
    };
  }, []);

  return revision;
}
