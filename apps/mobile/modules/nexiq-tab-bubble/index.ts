import { Platform } from "react-native";
import { requireOptionalNativeModule, type EventSubscription } from "expo-modules-core";

type Native = {
  promote: (title: string, systemImage: string, action: boolean) => Promise<boolean>;
  addListener: (event: "onBubblePress", listener: () => void) => EventSubscription;
};

/** iOS only; absent elsewhere, so every call below no-ops. */
const native = Platform.OS === "ios" ? requireOptionalNativeModule<Native>("NexiqTabBubble") : null;

/**
 * Moves the native tab titled `title` into the separate Liquid Glass bubble
 * iOS 26 gives a search tab, drawn with the SF Symbol `systemImage`.
 *
 * With `action`, the bubble is a button rather than a tab: pressing it never
 * switches tabs and fires {@link onBubblePress} instead.
 *
 * Resolves `false` until the tab bar exists and has that tab, so callers retry;
 * see `components/ios/app-tabs.tsx`.
 */
export async function promoteTabToBubble(
  title: string,
  systemImage: string,
  { action = false }: { action?: boolean } = {},
): Promise<boolean> {
  if (!native) return false;
  return native.promote(title, systemImage, action);
}

/** Called when an action bubble is pressed. Returns an unsubscribe function. */
export function onBubblePress(listener: () => void): () => void {
  if (!native) return () => {};
  const subscription = native.addListener("onBubblePress", listener);
  return () => subscription.remove();
}
