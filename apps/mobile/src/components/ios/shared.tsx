import Animated, { FadeInUp, FadeOutDown } from "react-native-reanimated";
import { useAccessibilityPreferences } from "@/lib/use-accessibility-preferences";
import { useEffect, useRef, useState } from "react";
import { StyleSheet, useWindowDimensions } from "react-native";
import { Button, HStack, Host, Image, ProgressView, Text } from "@expo/ui/swift-ui";
import {
  font,
  background,
  shapes,
  foregroundStyle,
  frame,
  glassEffect,
  listRowBackground,
  listRowInsets,
  listRowSeparator,
  multilineTextAlignment,
  padding,
  tint,
} from "@expo/ui/swift-ui/modifiers";
import { usePalette } from "@/theme/use-palette";
import type { M3SnackbarRequest } from "../m3/types";

/**
 * Pieces every iOS screen shares — the kit (`ios/m3`) and the screens that draw
 * their own layout (`ios/fleet-list.tsx`, …). They live here rather than in
 * the kit because the kit may export only the names the shared kit exports.
 */

/** SwiftUI clamps a frame to the width on offer, so this fills the row. */
export const FILL = 100_000;

export const secondary = foregroundStyle({ type: "hierarchical", style: "secondary" });
export const tertiary = foregroundStyle({ type: "hierarchical", style: "tertiary" });
/** A row that floats on the grouped background instead of sitting in a cell. */
export const bare = [
  listRowBackground("clear"),
  listRowInsets({ top: 0, bottom: 0, leading: 0, trailing: 0 }),
  listRowSeparator("hidden"),
];

/** The same beat the fallback kit holds its busy signal for; see `useHeldBusy` there. */
export const BUSY_MIN_VISIBLE_MS = 700;

/**
 * The spinner that replaces a button's label while it works. A `ProgressView`
 * takes the tint, which on a prominent button is the button's own fill, so it
 * vanished into it. On a prominent button it takes the label colour instead.
 */
export function ButtonSpinner({ prominent = true }: { prominent?: boolean }) {
  const palette = usePalette();
  return (
    <ProgressView modifiers={[frame({ maxWidth: FILL }), tint(prominent ? palette.onPrimary : palette.primary)]} />
  );
}

export function useHeldBusy(active: boolean): boolean {
  const [held, setHeld] = useState(false);
  const since = useRef(0);
  useEffect(() => {
    if (active) {
      since.current = Date.now();
      setHeld(true);
      return;
    }
    const remaining = BUSY_MIN_VISIBLE_MS - (Date.now() - since.current);
    if (remaining <= 0) {
      setHeld(false);
      return;
    }
    const timer = setTimeout(() => setHeld(false), remaining);
    return () => clearTimeout(timer);
  }, [active]);
  return held;
}

/**
 * iOS has no snackbar. A transient message floats as a Liquid Glass capsule
 * above the bottom edge, the way system toasts (AirPods, Wallet) appear, and
 * clears itself after a few seconds.
 */
export function GlassToast({ request, bottom }: { request?: M3SnackbarRequest; bottom: number }) {
  const palette = usePalette();
  const { width } = useWindowDimensions();
  const message = request?.message;
  const displayMessage = message?.includes("fetch failed") ? "Couldn’t connect. Check your connection and try again." : message;
  const { reducedMotion, reducedTransparency } = useAccessibilityPreferences();
  const dismiss = useRef(request?.onDismiss);
  useEffect(() => { dismiss.current = request?.onDismiss; }, [request?.onDismiss]);
  useEffect(() => {
    if (!message) return;
    const timer = setTimeout(() => dismiss.current?.(), 4000);
    return () => clearTimeout(timer);
  }, [message]);

  if (!message) return null;

  return (
    <Animated.View key={message} entering={reducedMotion ? undefined : FadeInUp.duration(180)} exiting={reducedMotion ? undefined : FadeOutDown.duration(150)} pointerEvents="box-none" style={[styles.toast, { bottom }]}>
      <Host matchContents={{ vertical: true }} style={{ width: width - 32 }} colorScheme={palette.scheme}>
        <HStack
          spacing={12}
          modifiers={[
            frame({ maxWidth: FILL }),
            padding({ horizontal: 18, vertical: 12 }),
            reducedTransparency ? background(palette.surfaceContainerHigh, shapes.roundedRectangle({ cornerRadius: 24, roundedCornerStyle: "continuous" })) : glassEffect({ glass: { variant: "regular", interactive: true }, shape: "roundedRectangle", cornerRadius: 24 }),
            foregroundStyle(palette.onSurface),
          ]}
        >
          <Image systemName="exclamationmark.circle.fill" modifiers={[foregroundStyle(palette.error)]} />
          <Text modifiers={[font({ textStyle: "subheadline" }), multilineTextAlignment("leading"), frame({ maxWidth: FILL, alignment: "leading" })]}>{displayMessage}</Text>
          {request?.actionLabel ? (
            <Button
              label={request.actionLabel}
              onPress={() => {
                request.onAction?.();
                request.onDismiss?.();
              }}
              modifiers={[font({ textStyle: "subheadline", weight: "semibold" }), tint(palette.primary)]}
            />
          ) : null}
        </HStack>
      </Host>
    </Animated.View>
  );
}


const styles = StyleSheet.create({
  toast: { position: "absolute", left: 16, right: 16, alignItems: "center" },
});
