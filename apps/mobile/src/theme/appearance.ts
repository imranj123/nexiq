import { useSyncExternalStore } from "react";
import * as SecureStore from "expo-secure-store";
import { Appearance, Platform } from "react-native";

/** What the operator chose. "system" is the default and follows the phone. */
export type AppearanceChoice = "light" | "dark" | "system";

/** What that choice resolves to right now. */
export type Scheme = "light" | "dark";

const KEY = "nexiq_appearance";

const CHOICES: readonly AppearanceChoice[] = ["system", "light", "dark"];

/**
 * Held in a module variable rather than React state because the palette is read
 * from plain functions all over the app, outside any component. The stored
 * value is loaded once at launch; until then this is "system", which is both
 * the default and the right answer for everyone who never changed it.
 */
let choice: AppearanceChoice = "system";

const listeners = new Set<() => void>();

/** A subscribed snapshot, so React Compiler never caches a stale preference. */
export function useAppearanceChoice(): AppearanceChoice {
  return useSyncExternalStore(onAppearanceChoiceChange, appearanceChoice, appearanceChoice);
}

export function appearanceChoice(): AppearanceChoice {
  return choice;
}

/**
 * The scheme to draw with. Synchronous on purpose: the palette needs an answer
 * while the module is still loading, and `Appearance` provides one.
 */
export function resolvedScheme(): Scheme {
  if (choice !== "system") return choice;
  return Appearance.getColorScheme() === "light" ? "light" : "dark";
}

/** Reads the stored choice. Call once, before the first screen draws. */
export async function loadAppearanceChoice(): Promise<void> {
  try {
    const stored = await SecureStore.getItemAsync(KEY);
    if (stored && (CHOICES as readonly string[]).includes(stored)) {
      choice = stored as AppearanceChoice;
      applyToNativeChrome();
      notify();
    }
  } catch {
    // An unreadable preference is not worth failing launch over; "system" is a
    // perfectly good answer.
  }
}

export async function setAppearanceChoice(next: AppearanceChoice): Promise<void> {
  if (next === choice) return;
  choice = next;
  applyToNativeChrome();
  notify();
  try {
    await SecureStore.setItemAsync(KEY, next);
  } catch {
    // The choice still applies for this run.
  }
}

/**
 * Notified whenever the choice changes. `useSystemPalette` uses this so a
 * manual switch and a system switch travel the same path — re-read the
 * palette and notify mounted routes through the revision context.
 */
export function onAppearanceChoiceChange(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/**
 * On iOS the choice must also reach UIKit. Sheets, alerts, the navigation bar
 * and the tab bar are system chrome drawn from the window's interface style,
 * not from our palette — without this a "Light" app on a dark phone presents
 * dark sheets over light screens. Overriding the window's style is how iOS
 * apps offer their own appearance setting; `"auto"` hands it back to the phone.
 *
 * Android is left alone: there the override goes through AppCompat night mode,
 * which recreates the activity — and this app deliberately avoids recreation.
 */
function applyToNativeChrome(): void {
  if (Platform.OS !== "ios") return;
  Appearance.setColorScheme(choice === "system" ? "auto" : choice);
}

function notify(): void {
  for (const listener of listeners) listener();
}
