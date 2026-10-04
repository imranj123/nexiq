import { AndroidHaptics, performAndroidHapticsAsync } from "expo-haptics";

// Android's own haptic constants (View.performHapticFeedback): they follow the
// phone's touch-feedback setting and feel like the rest of the system. The
// iOS and web answer is haptics.ts.

const play = (type: AndroidHaptics) => void performAndroidHapticsAsync(type).catch(() => undefined);

export const haptics = {
  /** Something that acts was pressed: a button, card, row or FAB. */
  tap: () => play(AndroidHaptics.Virtual_Key),
  /** A long press opened something's actions. */
  longPress: () => play(AndroidHaptics.Long_Press),
  /** A choice changed: a tab, a chip, a picker row. */
  select: () => play(AndroidHaptics.Segment_Tick),
  /** A pull reached the point where it refreshes. */
  refresh: () => play(AndroidHaptics.Gesture_End),
  /** The thing asked for worked. */
  success: () => play(AndroidHaptics.Confirm),
  /** It didn't. */
  failure: () => play(AndroidHaptics.Reject),
};

/** `fn`, with a haptic before it; undefined stays undefined. */
export function withHaptic<A extends unknown[]>(fn: ((...args: A) => void) | undefined, kind: keyof typeof haptics = "tap") {
  return fn
    ? (...args: A) => {
        haptics[kind]();
        fn(...args);
      }
    : undefined;
}
