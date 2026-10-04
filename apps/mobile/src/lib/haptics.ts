import { ImpactFeedbackStyle, impactAsync, NotificationFeedbackType, notificationAsync, selectionAsync } from "expo-haptics";

// iOS (and web, where these are no-ops). Apple keeps haptics for choices,
// long presses and outcomes; an ordinary button press gives none, so `tap` is
// silent here. Android's answer is haptics.android.ts.

const quiet = (p: Promise<void>) => void p.catch(() => undefined);

export const haptics = {
  /** Something that acts was pressed: silent on iOS, as the system's controls are. */
  tap: () => undefined,
  /** A long press opened something's actions. */
  longPress: () => quiet(impactAsync(ImpactFeedbackStyle.Medium)),
  /** A choice changed: a tab, a segment, a picker row. */
  select: () => quiet(selectionAsync()),
  /** A pull reached the point where it refreshes. */
  refresh: () => quiet(impactAsync(ImpactFeedbackStyle.Light)),
  /** The thing asked for worked. */
  success: () => quiet(notificationAsync(NotificationFeedbackType.Success)),
  /** It didn't. */
  failure: () => quiet(notificationAsync(NotificationFeedbackType.Error)),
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
