import { haptic } from "@/lib/haptics";
import { useEffect } from "react";
import { useRouter } from "expo-router";
import { NativeTabs } from "expo-router/native-tabs";
import { usePalette } from "@/theme/use-palette";
import { onBubblePress, promoteTabToBubble } from "../../../modules/nexiq-tab-bubble";

/** Shared across remounts, so two tab bars cannot each present the sheet. */
let lastBubblePress = 0;

/** How often, and how long, to wait for UIKit to build the tab bar. */
const PROMOTE_RETRY_MS = 150;
const PROMOTE_ATTEMPTS = 40;
/** Successes to see, ~150ms apart, before it stops checking. */
const PROMOTE_CONFIRMATIONS = 10;

/**
 * The system tab bar — `UITabBarController`, so on iOS 26+ it is the floating
 * Liquid Glass bar, minimises on scroll, and uses SF Symbols, exactly as system
 * apps do.
 *
 * Setup is the one action tab, so it takes the separate glass bubble the way
 * Search does in News and Music. react-native-screens can't produce that bubble,
 * so `modules/nexiq-tab-bubble` rebuilds the bar with UIKit's `UITab` API once
 * it exists. UIKit always puts the bubble at the trailing end.
 *
 * The bubble is an action, not a tab: it presents the Add Screen card
 * (`app/(app)/add-screen.tsx`) over whatever tab is showing, the way Mail's
 * compose button does, instead of switching to a Setup tab.
 */
export function AppTabs() {
  const palette = usePalette();
  const router = useRouter();

  useEffect(() => onBubblePress(() => {
    // UIKit reports the bubble press twice, and a remounted tab bar can have
    // two listeners for a moment. One press presents the sheet once.
    const now = Date.now();
    if (now - lastBubblePress < 800) return;
    lastBubblePress = now;
    haptic();
    router.push("/(app)/add-screen");
  }), [router]);

  useEffect(() => {
    let cancelled = false;
    let attempts = 0;
    let timer: ReturnType<typeof setTimeout> | undefined;
    // Keeps checking for a moment even after it succeeds: when a theme change
    // remounts the navigator, the first success can land on the outgoing tab
    // bar before the new one is on screen. Promoting is idempotent.
    let confirmations = 0;
    const attempt = async () => {
      const done = await promoteTabToBubble("Setup", "plus", { action: true }).catch(() => false);
      if (cancelled) return;
      if (done) confirmations += 1;
      if (confirmations < PROMOTE_CONFIRMATIONS && ++attempts < PROMOTE_ATTEMPTS) {
        timer = setTimeout(attempt, PROMOTE_RETRY_MS);
      }
    };
    void attempt();
    return () => { cancelled = true; clearTimeout(timer); };
  }, []);

  return (
    <NativeTabs tintColor={palette.primary} minimizeBehavior="onScrollDown">
      <NativeTabs.Trigger name="(fleet)">
        <NativeTabs.Trigger.Icon sf="tv" />
        <NativeTabs.Trigger.Label>Fleet</NativeTabs.Trigger.Label>
      </NativeTabs.Trigger>
      <NativeTabs.Trigger name="more">
        <NativeTabs.Trigger.Icon sf="ellipsis.circle" />
        <NativeTabs.Trigger.Label>More</NativeTabs.Trigger.Label>
      </NativeTabs.Trigger>
      {/* Last, and titled "Setup": the bubble module finds it by title. */}
      <NativeTabs.Trigger name="setup">
        <NativeTabs.Trigger.Icon sf="plus" />
        <NativeTabs.Trigger.Label>Setup</NativeTabs.Trigger.Label>
      </NativeTabs.Trigger>
    </NativeTabs>
  );
}
