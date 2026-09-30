import { useEffect, useRef, useState } from "react";
import { StyleSheet, View } from "react-native";
import { Button, HStack, Host, Image, ProgressView, Text } from "@expo/ui/swift-ui";
import {
  font,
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
import { resolvedScheme } from "@/theme/appearance";
import { palette } from "@/theme/material";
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
  const message = request?.message;
  const shown = useRef<string | undefined>(undefined);

  useEffect(() => {
    if (!message) {
      shown.current = undefined;
      return;
    }
    if (shown.current === message) return;
    shown.current = message;
    const timer = setTimeout(() => request?.onDismiss?.(), 4000);
    return () => clearTimeout(timer);
  }, [message, request]);

  if (!message) return null;

  return (
    <View pointerEvents="box-none" style={[styles.toast, { bottom }]}>
      <Host matchContents colorScheme={resolvedScheme()}>
        <HStack
          spacing={12}
          modifiers={[
            padding({ horizontal: 18, vertical: 12 }),
            glassEffect({ glass: { variant: "regular", interactive: true }, shape: "capsule" }),
          ]}
        >
          <Image systemName="exclamationmark.circle.fill" modifiers={[foregroundStyle(palette.error)]} />
          <Text modifiers={[font({ textStyle: "subheadline" }), multilineTextAlignment("leading")]}>{message}</Text>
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
    </View>
  );
}


const styles = StyleSheet.create({
  toast: { position: "absolute", left: 16, right: 16, alignItems: "center" },
});
