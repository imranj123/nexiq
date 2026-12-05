import { AppState, Platform } from "react-native";
import { requireOptionalNativeModule } from "expo-modules-core";
import * as Haptics from "expo-haptics";

// Each platform answers in its own voice. Android plays its own haptic
// constants (View.performHapticFeedback), which follow the phone's
// touch-feedback setting. Apple keeps haptics for choices, long presses and
// outcomes; an ordinary button press (`tap`) gives none on iOS, as the
// system's controls don't. Web is silent.

export type HapticCue =
  | "selection"
  | "press"
  | "success"
  | "error"
  | "refresh"
  | "toggleOn"
  | "toggleOff"
  | "longPress"
  /** Something that acts was pressed: silent on iOS, a key click on Android. */
  | "tap"
  /** Alias of `selection`. */
  | "select"
  /** Alias of `error`. */
  | "failure";

let lastAt = 0;
let lastCue: HapticCue | undefined;

/** Native semantic feedback; no background buzz or stacked repeated effects. */
export function haptic(cue: HapticCue = "press"): void {
  if (
    Platform.OS === "web" ||
    AppState.currentState !== "active" ||
    !requireOptionalNativeModule("ExpoHaptics")
  )
    return;
  if (cue === "select") cue = "selection";
  if (cue === "failure") cue = "error";
  if (cue === "tap" && Platform.OS !== "android") return;
  const now = Date.now();
  if (cue === lastCue && now - lastAt < 70) return;
  lastAt = now;
  lastCue = cue;
  const effect = Platform.OS === "android"
    ? Haptics.performAndroidHapticsAsync(androidEffect(cue, Number(Platform.Version)))
    : cue === "selection" || cue === "toggleOn" || cue === "toggleOff"
      ? Haptics.selectionAsync()
      : cue === "success" || cue === "error"
        ? Haptics.notificationAsync(cue === "success" ? Haptics.NotificationFeedbackType.Success : Haptics.NotificationFeedbackType.Error)
        : Haptics.impactAsync(cue === "longPress" ? Haptics.ImpactFeedbackStyle.Medium : cue === "refresh" ? Haptics.ImpactFeedbackStyle.Light : Haptics.ImpactFeedbackStyle.Soft);
  void effect.catch(() => {});
}

/** Use each effect on the Android version that introduced it. No vibration waveform fallback. */
function androidEffect(cue: HapticCue, api: number): Haptics.AndroidHaptics {
  const effects = Haptics.AndroidHaptics;
  switch (cue) {
    case "tap": return effects.Virtual_Key;
    case "selection": return api >= 34 ? effects.Segment_Tick : effects.Clock_Tick;
    case "toggleOn": return api >= 34 ? effects.Toggle_On : effects.Context_Click;
    case "toggleOff": return api >= 34 ? effects.Toggle_Off : effects.Context_Click;
    case "success": return api >= 30 ? effects.Confirm : effects.Context_Click;
    case "error": return api >= 30 ? effects.Reject : effects.Long_Press;
    case "refresh": return api >= 30 ? effects.Gesture_Start : effects.Context_Click;
    case "longPress": return effects.Long_Press;
    default: return effects.Context_Click;
  }
}

/** The kit's named moments, each a cue above. */
export const haptics = {
  /** Something that acts was pressed: a button, card, row or FAB. */
  tap: () => haptic("tap"),
  /** A long press opened something's actions. */
  longPress: () => haptic("longPress"),
  /** A choice changed: a tab, a segment, a picker row. */
  select: () => haptic("selection"),
  /** A pull reached the point where it refreshes. */
  refresh: () => haptic("refresh"),
  /** The thing asked for worked. */
  success: () => haptic("success"),
  /** It didn't. */
  failure: () => haptic("error"),
};

/**
 * `action`, with a haptic before it. The action stays synchronous and keeps
 * its result; undefined stays undefined.
 */
export function withHaptic<T extends (...args: never[]) => unknown>(action: T, cue?: HapticCue): T;
export function withHaptic<T extends (...args: never[]) => unknown>(action: T | undefined, cue?: HapticCue): T | undefined;
export function withHaptic<T extends (...args: never[]) => unknown>(
  action: T | undefined,
  cue: HapticCue = "tap",
): T | undefined {
  if (!action) return undefined;
  return ((...args: never[]) => {
    haptic(cue);
    return action(...args);
  }) as T;
}

/** Wrap actual user mutations, never polling, cancellation or swallowed failures. */
export async function performWithFeedback<T>(action: () => Promise<T>): Promise<T> {
  try {
    const result = await action();
    haptic("success");
    return result;
  } catch (error) {
    haptic("error");
    throw error;
  }
}
