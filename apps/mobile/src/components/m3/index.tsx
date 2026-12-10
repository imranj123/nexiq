import { haptic, withHaptic } from "@/lib/haptics";
import { useEffect, useRef, useState } from "react";
import {
  ActivityIndicator,
  Alert,
  Animated,
  Modal,
  Image,
  Pressable,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Switch,
  Text,
  TextInput,
  View,
} from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { corner, groupedCorners, typeScale } from "@/constants/m3";
import { resolvedScheme } from "@/theme/appearance";
import { palette } from "@/theme/material";
import { SkeletonBlocks } from "@/components/skeleton";
import type {
  M3BannerProps,
  M3PickerProps,
  M3PickerRowProps,
  M3GlowProps,
  M3FabMenuProps,
  M3FabProps,
  M3SnackbarRequest,
  M3SubmitButtonProps,
  M3HeroCarouselProps,
  M3DialogProps,
  M3PromptDialogProps,
  M3ThumbProps,
  M3ChipProps,

  M3StepsProps,
  M3ZonePreviewProps,
  M3ButtonProps,
  M3EmptyProps,
  M3OfflineProps,
  M3AppearProps,
  M3SkeletonProps,
  M3ToggleProps,
  M3LoadingProps,
  M3MeterProps,
  M3StatProps,
  M3HeadlineProps,
  M3RowProps,
  M3ScreenProps,
  M3SectionProps,
} from "./types";

const TONES = {
  positive: { container: "#123021", content: "#7ee2a8" },
  warning: { container: "#3a2a12", content: "#f5c26b" },
  neutral: { container: palette.surfaceContainerHighest, content: palette.onSurfaceVariant },
} as const;

/** Screen scaffold for platforms without the Jetpack Compose kit. */
/**
 * Mirrors the Compose kit: the app bar takes the title over once the headline
 * has scrolled `COLLAPSE_AT` of its own height away, and hands it back at the
 * top. Here the scroll offset is available directly, so the crossfade runs on
 * the native driver across a short band instead of flipping at a threshold.
 */
const COLLAPSE_AT = 0.7;
const COLLAPSE_BAND = 12;

/**
 * A busy signal that flashes for a frame communicates nothing. Against the
 * local cloud an assignment resolves in ~60ms, so the bar appeared and left
 * before it could register — the same trap `useRefresh` documents for the
 * refresh indicator. Hold it for a beat once it has started.
 */
const BUSY_MIN_VISIBLE_MS = 700;

function useHeldBusy(active: boolean): boolean {
  const [held, setHeld] = useState(false);
  const since = useRef(0);

  useEffect(() => {
    if (active) {
      since.current = Date.now();
      setHeld(true);
      return;
    }
    // `active` is the only dependency on purpose: including `held` would let
    // the effect re-run while still busy and restart the clock.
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

export function M3Screen({
  children,
  title,
  subtitle,
  onBack,
  header,
  footer,
  dialog,
  sheet,
  snackbar,
  fab,
  backdrop,
  busy,
  refreshing,
  onRefresh,
}: M3ScreenProps) {
  const insets = useSafeAreaInsets();
  const pinned = !!header;
  const showBusy = useHeldBusy(!!busy);
  const [footerHeight, setFooterHeight] = useState(0);
  const [fabHeight, setFabHeight] = useState(0);
  const [headlineHeight, setHeadlineHeight] = useState(0);
  const scrollY = useRef(new Animated.Value(0)).current;

  const collapsePoint = Math.max(COLLAPSE_BAND + 1, headlineHeight * COLLAPSE_AT);
  const collapseBand = [collapsePoint - COLLAPSE_BAND, collapsePoint];

  const headline = title ? (
    <View
      style={styles.headline}
      onLayout={(event) => setHeadlineHeight(event.nativeEvent.layout.height)}
    >
      <Text style={[typeScale.displaySmall, { color: palette.onSurface }]}>{title}</Text>
      {subtitle ? (
        <Text style={[typeScale.bodyMedium, { color: palette.onSurfaceVariant }]}>
          {subtitle}
        </Text>
      ) : null}
    </View>
  ) : null;

  return (
    <View style={styles.screen}>
      {backdrop}
      <View style={[styles.navRow, { paddingTop: insets.top + 4 }]}>
        {/* Matches the Compose kit: a scrolled app bar takes a container
            colour so the list is not running into the title. */}
        {title && !pinned ? (
          <Animated.View
            pointerEvents="none"
            style={[
              StyleSheet.absoluteFill,
              {
                backgroundColor: palette.surfaceContainer,
                opacity: scrollY.interpolate({
                  inputRange: collapseBand,
                  outputRange: [0, 1],
                  extrapolate: "clamp",
                }),
              },
            ]}
          />
        ) : null}
        {onBack ? (
          <Pressable onPress={onBack} hitSlop={12} style={styles.back}>
            <Text style={[typeScale.titleLarge, { color: palette.onSurface }]}>←</Text>
          </Pressable>
        ) : null}
        {title && !pinned ? (
          <Animated.Text
            numberOfLines={1}
            style={[
              typeScale.titleLarge,
              styles.barTitle,
              {
                color: palette.onSurface,
                opacity: scrollY.interpolate({
                  inputRange: collapseBand,
                  outputRange: [0, 1],
                  extrapolate: "clamp",
                }),
                transform: [
                  {
                    translateY: scrollY.interpolate({
                      inputRange: collapseBand,
                      outputRange: [8, 0],
                      extrapolate: "clamp",
                    }),
                  },
                ],
              },
            ]}
          >
            {title}
          </Animated.Text>
        ) : null}
        {/*
          The Compose kit draws a wavy indicator here. React Native has no
          indeterminate linear bar, and a hand-rolled one reads as a rendering
          artefact rather than progress — so this uses the real platform
          control. `busy` carries state, so it must show something.
        */}
        {showBusy ? (
          <ActivityIndicator
            size="small"
            color={palette.primary}
            style={styles.barBusy}
          />
        ) : null}
      </View>

      {pinned ? (
        <View style={styles.pinnedHead}>
          {headline}
          {header}
        </View>
      ) : null}

      <Animated.ScrollView
        style={styles.scroll}
        contentContainerStyle={styles.screenContent}
        scrollEventThrottle={16}
        onScroll={Animated.event(
          [{ nativeEvent: { contentOffset: { y: scrollY } } }],
          { useNativeDriver: true },
        )}
        refreshControl={
          onRefresh ? (
            <RefreshControl
              refreshing={!!refreshing}
              onRefresh={onRefresh}
              tintColor={palette.primary}
            />
          ) : undefined
        }
      >
        {pinned ? null : headline}
        {children}
      </Animated.ScrollView>

      {footer ? (
        <View
          style={[styles.footer, { paddingBottom: insets.bottom + 12 }]}
          onLayout={(event) => setFooterHeight(event.nativeEvent.layout.height)}
        >
          {footer}
        </View>
      ) : null}

      {dialog}
      {sheet}
      {fab ? (
        <View
          style={[
            styles.fab,
            { bottom: (footer ? footerHeight : insets.bottom) + 16 },
          ]}
          onLayout={(event) => setFabHeight(event.nativeEvent.layout.height)}
        >
          {fab}
        </View>
      ) : null}
      <FallbackSnackbar
        request={snackbar}
        bottomInset={
          (footer ? footerHeight : insets.bottom) + 12 + (fab ? fabHeight + 8 : 0)
        }
      />
    </View>
  );
}

/** Bottom message for platforms without the Compose snackbar host. */
function FallbackSnackbar({
  request,
  bottomInset,
}: {
  request?: M3SnackbarRequest;
  bottomInset: number;
}) {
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
    <View style={[styles.snackbar, { bottom: bottomInset }]}>
      <Text
        style={[typeScale.bodyMedium, { color: palette.inverseOnSurface, flex: 1 }]}
      >
        {message}
      </Text>
      {request?.actionLabel ? (
        <Pressable
          onPress={() => {
            request.onAction?.();
            request.onDismiss?.();
          }}
          hitSlop={8}
        >
          <Text style={[typeScale.labelLarge, { color: palette.inversePrimary }]}>
            {request.actionLabel}
          </Text>
        </Pressable>
      ) : null}
    </View>
  );
}

export function M3Headline({ title, meta }: M3HeadlineProps) {
  return (
    <View style={[styles.headline, { marginBottom: meta ? 20 : 16 }]}>
      <Text style={[typeScale.displaySmall, { color: palette.onSurface }]}>{title}</Text>
      {meta ? (
        <Text style={[typeScale.bodyMedium, { color: palette.onSurfaceVariant }]}>
          {meta}
        </Text>
      ) : null}
    </View>
  );
}

export function M3Section({ label }: M3SectionProps) {
  return (
    <Text style={[typeScale.labelLarge, styles.section, { color: palette.primary }]}>
      {label}
    </Text>
  );
}

export function M3Row({
  index,
  count,
  title,
  meta,
  caption,
  onPress,
  badge,
  actions,
  media,
  leading,
  leadingIcon,
  trailing,
}: M3RowProps) {
  const radii = groupedCorners(index, count);
  const body = (
    <View
      style={[
        media ? styles.rowStacked : styles.row,
        {
          backgroundColor: palette.surfaceContainer,
          borderTopLeftRadius: radii.topStart,
          borderTopRightRadius: radii.topEnd,
          borderBottomLeftRadius: radii.bottomStart,
          borderBottomRightRadius: radii.bottomEnd,
        },
      ]}
    >
      {media}
      {leading}
      {leadingIcon ? <Image source={leadingIcon} style={styles.rowIcon} /> : null}
      <View style={styles.rowText}>
        <Text style={[typeScale.titleMedium, { color: palette.onSurface }]}>{title}</Text>
        {meta ? (
          <Text style={[typeScale.bodyMedium, { color: palette.onSurfaceVariant }]}>
            {meta}
          </Text>
        ) : null}
        {caption ? (
          <Text style={[typeScale.labelMedium, { color: palette.onSurfaceVariant }]}>
            {caption}
          </Text>
        ) : null}
      </View>
      {badge ? (
        <Text
          style={[
            typeScale.labelMedium,
            styles.badge,
            {
              backgroundColor: TONES[badge.tone].container,
              color: TONES[badge.tone].content,
            },
          ]}
        >
          {badge.label}
        </Text>
      ) : null}
      {trailing}
    </View>
  );

  const wrapped = (
    <View>
      {body}
      {actions ? <View style={styles.rowActions}>{actions}</View> : null}
    </View>
  );

  return onPress ? <Pressable onPress={onPress}>{wrapped}</Pressable> : wrapped;
}

export function M3Empty({ title, body, icon }: M3EmptyProps) {
  return (
    <View style={styles.empty}>
      {icon ? (
        <View style={[styles.emptyIcon, { backgroundColor: palette.surfaceContainerHigh }]}>
          <Image source={icon} style={styles.emptyIconImage} />
        </View>
      ) : null}
      <Text style={[typeScale.titleLarge, styles.emptyText, { color: palette.onSurface }]}>
        {title}
      </Text>
      <Text
        style={[typeScale.bodyMedium, styles.emptyText, { color: palette.onSurfaceVariant }]}
      >
        {body}
      </Text>
    </View>
  );
}

export function M3Button({
  title,
  onPress,
  variant = "filled",
  loading,
  disabled,
  layout = "block",
}: M3ButtonProps) {
  const enabled = !loading && !disabled;
  const filled = variant !== "outlined";
  return (
    <Pressable
      onPress={onPress ? withHaptic(onPress) : undefined}
      disabled={!enabled}
      style={[
        styles.button,
        layout === "inline" && styles.buttonInline,
        filled
          ? {
              backgroundColor:
                variant === "error" ? palette.errorContainer : palette.primary,
            }
          : { borderWidth: 1, borderColor: palette.outline },
        !enabled && { opacity: 0.55 },
      ]}
    >
      <Text
        style={[
          typeScale.labelLarge,
          {
            color: filled
              ? variant === "error"
                ? palette.onErrorContainer
                : palette.onPrimary
              : palette.primary,
          },
        ]}
      >
        {loading ? "Working…" : title}
      </Text>
    </Pressable>
  );
}

export function M3Stat({ label, value }: M3StatProps) {
  return (
    <View style={[styles.stat, { backgroundColor: palette.secondaryContainer }]}>
      <Text style={[typeScale.labelMedium, { color: palette.onSecondaryContainer }]}>
        {label}
      </Text>
      <Text style={[typeScale.titleLarge, { color: palette.onSecondaryContainer }]}>
        {value}
      </Text>
    </View>
  );
}

export function M3Meter({ label, pct, caption }: M3MeterProps) {
  const clamped = Math.min(100, Math.max(0, pct));
  return (
    <View style={styles.meter}>
      <View style={styles.meterHead}>
        <Text style={[typeScale.bodyMedium, { color: palette.onSurface }]}>{label}</Text>
        <Text style={[typeScale.labelMedium, { color: palette.onSurfaceVariant }]}>
          {caption ?? `${clamped.toFixed(0)}%`}
        </Text>
      </View>
      <View style={[styles.meterTrack, { backgroundColor: palette.surfaceContainerHighest }]}>
        <View
          style={[
            styles.meterFill,
            { width: `${clamped}%`, backgroundColor: palette.primary },
          ]}
        />
      </View>
    </View>
  );
}

export function M3StatRow({ children }: { children: React.ReactNode }) {
  return <View style={styles.statRow}>{children}</View>;
}

export function M3Banner({ message, onRetry, actionLabel = "Retry" }: M3BannerProps) {
  return (
    <View style={[styles.banner, { backgroundColor: palette.errorContainer }]}>
      <Text
        style={[typeScale.bodyMedium, { color: palette.onErrorContainer, flex: 1 }]}
      >
        {message}
      </Text>
      {onRetry ? (
        <Pressable onPress={onRetry} hitSlop={8}>
          <Text style={[typeScale.labelLarge, { color: palette.onErrorContainer }]}>
            {actionLabel}
          </Text>
        </Pressable>
      ) : null}
    </View>
  );
}

export function M3Loading({ label }: M3LoadingProps) {
  return (
    <View style={styles.loading}>
      <ActivityIndicator color={palette.primary} />
      {label ? (
        <Text style={[typeScale.bodyMedium, { color: palette.onSurfaceVariant }]}>
          {label}
        </Text>
      ) : null}
    </View>
  );
}

export function M3ZonePreview({
  zones,
  height,
  selectedId,
  onSelect,
  captionFor,
}: M3ZonePreviewProps) {
  return (
    <View
      style={[
        styles.preview,
        height ? { height } : { aspectRatio: 16 / 9 },
        { backgroundColor: palette.surfaceContainerHighest },
      ]}
    >
      {zones.map((zone, index) => {
        const isSelected = selectedId === zone.id;
        const body = (
          <View style={zone.name ? styles.zoneInner : undefined}>
            {zone.name ? (
              <Text
                numberOfLines={1}
                style={[
                  typeScale.labelMedium,
                  {
                    color: isSelected
                      ? palette.onPrimary
                      : index % 2 === 0
                        ? palette.onPrimaryContainer
                        : palette.onTertiaryContainer,
                  },
                ]}
              >
                {zone.name}
              </Text>
            ) : null}
            {zone.name && captionFor?.(zone.id) ? (
              <Text
                numberOfLines={1}
                style={[
                  typeScale.labelMedium,
                  {
                    color: isSelected
                      ? palette.onPrimary
                      : index % 2 === 0
                        ? palette.onPrimaryContainer
                        : palette.onTertiaryContainer,
                  },
                ]}
              >
                {captionFor(zone.id)}
              </Text>
            ) : null}
          </View>
        );

        const style = {
          position: "absolute" as const,
          left: `${zone.x}%` as const,
          top: `${zone.y}%` as const,
          width: `${zone.w}%` as const,
          height: `${zone.h}%` as const,
          borderRadius: corner.extraSmall,
          borderWidth: 1.5,
          borderColor: palette.surfaceContainerHighest,
          backgroundColor: isSelected
            ? palette.primary
            : index % 2 === 0
              ? palette.primaryContainer
              : palette.tertiaryContainer,
        };

        return onSelect ? (
          <Pressable key={zone.id} style={style} onPress={() => onSelect(zone.id)}>
            {body}
          </Pressable>
        ) : (
          <View key={zone.id} style={style}>
            {body}
          </View>
        );
      })}
    </View>
  );
}

export function M3Chip({ label, selected, onPress, disabled }: M3ChipProps) {
  return (
    <Pressable
      onPress={onPress ? () => { if (!selected) haptic("selection"); onPress(); } : undefined}
      disabled={disabled}
      style={[
        styles.chip,
        selected
          ? { backgroundColor: palette.secondaryContainer }
          : { borderWidth: 1, borderColor: palette.outlineVariant },
        disabled && { opacity: 0.5 },
      ]}
    >
      <Text
        style={[
          typeScale.labelLarge,
          {
            color: selected
              ? palette.onSecondaryContainer
              : palette.onSurfaceVariant,
          },
        ]}
      >
        {label}
      </Text>
    </Pressable>
  );
}

export function M3ChipRow({ children }: { children: React.ReactNode }) {
  return <View style={styles.chipRow}>{children}</View>;
}

export function M3Steps({ count, current, gap = 24 }: M3StepsProps) {
  return (
    <View style={[styles.steps, { paddingBottom: gap }]}>
      {Array.from({ length: count }, (_, index) => (
        <View
          key={index}
          style={[
            styles.step,
            {
              width: index === current ? 28 : 8,
              backgroundColor:
                index === current ? palette.primary : palette.surfaceContainerHighest,
            },
          ]}
        />
      ))}
    </View>
  );
}

export function M3Thumb({ uri, kind }: M3ThumbProps) {
  if (uri) {
    return <Image source={{ uri }} style={styles.thumb} resizeMode="cover" />;
  }
  return (
    <View style={[styles.thumb, styles.thumbFallback, { backgroundColor: palette.secondaryContainer }]}>
      <Text style={[typeScale.labelMedium, { color: palette.onSecondaryContainer }]}>
        {(kind ?? "?").slice(0, 3).toUpperCase()}
      </Text>
    </View>
  );
}

/**
 * Platforms without the Compose kit get the system alert, which is already the
 * correct native control there.
 */
export function M3Dialog({
  visible,
  title,
  message,
  confirmLabel = "Confirm",
  dismissLabel = "Cancel",
  destructive,
  hideDismiss,
  onConfirm,
  onDismiss,
}: M3DialogProps) {
  const shown = useRef(false);

  useEffect(() => {
    if (!visible) {
      shown.current = false;
      return;
    }
    if (shown.current) return;
    shown.current = true;
    Alert.alert(title, message, [
      ...(hideDismiss
        ? []
        : [{ text: dismissLabel, style: "cancel" as const, onPress: onDismiss }]),
      {
        text: confirmLabel,
        style: destructive ? ("destructive" as const) : ("default" as const),
        onPress: onConfirm,
      },
    ]);
  }, [
    visible,
    title,
    message,
    confirmLabel,
    dismissLabel,
    destructive,
    hideDismiss,
    onConfirm,
    onDismiss,
  ]);

  return null;
}

/**
 * The system's text prompt. `Alert.prompt` exists on iOS only; elsewhere the
 * browser's prompt stands in (web), so the fallback kit still collects a name.
 */
export function M3PromptDialog({
  visible,
  title,
  message,
  initialValue = "",
  confirmLabel = "Save",
  optional,
  onConfirm,
  onDismiss,
}: M3PromptDialogProps) {
  const shown = useRef(false);
  useEffect(() => {
    if (!visible) {
      shown.current = false;
      return;
    }
    if (shown.current) return;
    shown.current = true;
    const submit = (text?: string) => {
      const value = (text ?? "").trim();
      if (value || optional) onConfirm(value);
      else onDismiss();
    };
    if (typeof Alert.prompt === "function") {
      Alert.prompt(
        title,
        message,
        [
          { text: "Cancel", style: "cancel", onPress: onDismiss },
          { text: confirmLabel, onPress: submit },
        ],
        "plain-text",
        initialValue,
      );
      return;
    }
    const browserPrompt = (globalThis as { prompt?: (text: string, value?: string) => string | null }).prompt;
    submit(browserPrompt?.(message ? `${title}\n${message}` : title, initialValue) ?? "");
  }, [visible, title, message, initialValue, confirmLabel, optional, onConfirm, onDismiss]);
  return null;
}

export function M3HeroCarousel({ slides, current, size: edge = 290 }: M3HeroCarouselProps) {
  // The expressive shapes and their rotation are Jetpack Compose only; other
  // platforms get a circle, which at least keeps the composition.
  const slide = slides[current];
  const round = { width: edge, height: edge, borderRadius: edge / 2 };
  return (
    <View style={styles.heroRow}>
      {slide?.logo ? (
        <Image
          source={
            resolvedScheme() === "dark"
              ? require("@/assets/images/logo-mark.png")
              : require("@/assets/images/logo-mark-light.png")
          }
          style={{ width: edge, height: edge }}
          resizeMode="contain"
        />
      ) : slide?.image ? (
        <Image source={slide.image} style={round} resizeMode="cover" />
      ) : (
        <View style={[round, { backgroundColor: palette.primaryContainer }]} />
      )}
    </View>
  );
}

const SUBMIT_HOLD_MS = 1200;

export function M3SubmitButton({ title, onPress, disabled }: M3SubmitButtonProps) {
  const [busy, setBusy] = useState(false);

  async function run() {
    if (busy || disabled) return;
    haptic();
    setBusy(true);
    const startedAt = Date.now();
    try {
      await onPress();
    } finally {
      const elapsed = Date.now() - startedAt;
      if (elapsed < SUBMIT_HOLD_MS) {
        await new Promise((resolve) => setTimeout(resolve, SUBMIT_HOLD_MS - elapsed));
      }
      setBusy(false);
    }
  }

  return (
    <View style={styles.submitRow}>
      <Pressable
        onPress={() => void run()}
        disabled={busy || disabled}
        style={[
          styles.submit,
          busy ? styles.submitBusy : styles.submitWide,
          {
            backgroundColor: disabled
              ? palette.surfaceContainerHigh
              : palette.primary,
          },
        ]}
      >
        {busy ? (
          <ActivityIndicator color={palette.onPrimary} />
        ) : (
          <Text
            style={[
              typeScale.labelLarge,
              { color: disabled ? palette.onSurfaceVariant : palette.onPrimary },
            ]}
          >
            {title}
          </Text>
        )}
      </Pressable>
    </View>
  );
}

export function M3Fab({ label, onPress, tone = "primary" }: M3FabProps) {
  // The Compose extended FAB is Android only; other platforms get an
  // equivalent pill with the same placement.
  const container =
    tone === "error" ? palette.errorContainer : palette.primaryContainer;
  const content =
    tone === "error" ? palette.onErrorContainer : palette.onPrimaryContainer;
  return (
    <Pressable
      onPress={onPress ? withHaptic(onPress) : undefined}
      style={[styles.fabButton, { backgroundColor: container }]}
    >
      <Text style={[typeScale.labelLarge, { color: content }]}>{label}</Text>
    </Pressable>
  );
}

export function M3FabMenu({ label, actions }: M3FabMenuProps) {
  const [open, setOpen] = useState(false);
  return (
    <View style={styles.fabMenu}>
      {open
        ? actions.map((action) => (
            <Pressable
              key={action.label}
              onPress={() => {
                setOpen(false);
                action.onPress();
              }}
              style={[
                styles.fabMenuItem,
                { backgroundColor: palette.surfaceContainerHigh },
              ]}
            >
              <Text style={[typeScale.labelLarge, { color: palette.onSurface }]}>
                {action.label}
              </Text>
            </Pressable>
          ))
        : null}
      <Pressable
        onPress={() => setOpen((current) => !current)}
        style={[styles.fabButton, { backgroundColor: palette.primaryContainer }]}
      >
        <Text style={[typeScale.labelLarge, { color: palette.onPrimaryContainer }]}>
          {open ? "Close" : label}
        </Text>
      </Pressable>
    </View>
  );
}

export function M3Glow(_props: M3GlowProps) {
  // The glow is a blurred Compose layer. React Native has no equivalent blur on
  // Android or web, and un-blurred circles read as a rendering bug rather than
  // ambience — so other platforms keep the plain dark background.
  return null;
}

const styles = StyleSheet.create({
  offline: { flex: 1, alignItems: "center", justifyContent: "center", padding: 32 },
  offlineBody: { alignItems: "center", gap: 16, maxWidth: 420 },
  fab: { position: "absolute", right: 16 },
  launch: {
    flex: 1,
    backgroundColor: palette.background,
    alignItems: "center",
    justifyContent: "center",
    gap: 28,
  },
  launchMark: { width: 120, height: 120 },
  fabMenu: { alignItems: "flex-end", gap: 12 },
  fabMenuItem: {
    minHeight: 48,
    paddingHorizontal: 20,
    borderRadius: corner.full,
    alignItems: "center",
    justifyContent: "center",
  },
  fabButton: {
    minHeight: 56,
    paddingHorizontal: 20,
    borderRadius: corner.large,
    alignItems: "center",
    justifyContent: "center",
  },
  snackbar: {
    position: "absolute",
    left: 12,
    right: 12,
    flexDirection: "row",
    alignItems: "center",
    gap: 12,
    backgroundColor: palette.inverseSurface,
    borderRadius: corner.extraSmall,
    paddingHorizontal: 16,
    paddingVertical: 14,
  },
  submitRow: { marginTop: 16, alignItems: "center" },
  submit: {
    height: 56,
    borderRadius: 999,
    alignItems: "center",
    justifyContent: "center",
  },
  submitWide: { alignSelf: "stretch" },
  submitBusy: { width: 56 },
  thumb: { width: 56, height: 56, borderRadius: corner.medium },
  thumbFallback: { alignItems: "center", justifyContent: "center" },
  heroRow: { alignItems: "center", paddingTop: 4, paddingBottom: 16 },
  hero: { width: 148, height: 148, borderRadius: 74 },
  steps: {
    flexDirection: "row",
    justifyContent: "center",
    alignItems: "center",
    gap: 8,
  },
  step: { height: 8, borderRadius: 999 },
  zoneInner: { padding: 8, gap: 2 },
  chip: { paddingHorizontal: 16, paddingVertical: 8, borderRadius: 999 },
  chipRow: { flexDirection: "row", gap: 8, marginBottom: 12, flexWrap: "wrap" },
  preview: {
    borderRadius: corner.medium,
    overflow: "hidden",
    marginBottom: 10,
  },
  loading: { paddingTop: 48, paddingBottom: 8, alignItems: "center", gap: 16 },
  banner: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    gap: 12,
    borderRadius: corner.large,
    padding: 16,
    marginBottom: 8,
  },
  stat: { flex: 1, borderRadius: corner.extraLarge, padding: 16, gap: 4 },
  statRow: { flexDirection: "row", gap: 8, marginBottom: 16 },
  meter: { padding: 4, gap: 6 },
  meterHead: { flexDirection: "row", justifyContent: "space-between", alignItems: "center" },
  meterTrack: { height: 10, borderRadius: corner.small, overflow: "hidden" },
  meterFill: { height: 10, borderRadius: corner.small },
  buttonInline: { flex: 1, marginTop: 0 },
  button: {
    marginTop: 16,
    minHeight: 56,
    borderRadius: corner.full,
    alignItems: "center",
    justifyContent: "center",
  },
  screen: { flex: 1, backgroundColor: palette.background },
  navRow: {
    paddingHorizontal: 16,
    paddingBottom: 4,
    minHeight: 48,
    flexDirection: "row",
    alignItems: "center",
  },
  barTitle: { flex: 1 },
  barBusy: { marginLeft: 12 },
  sheetScrim: { flex: 1, backgroundColor: "#00000080" },
  sheet: {
    borderTopLeftRadius: 28,
    borderTopRightRadius: 28,
    paddingHorizontal: 16,
    paddingTop: 12,
    paddingBottom: 24,
    gap: 8,
    maxHeight: "70%",
  },
  sheetGrip: {
    width: 32,
    height: 4,
    borderRadius: 2,
    alignSelf: "center",
    marginBottom: 8,
  },
  sheetSearch: {
    borderWidth: 1,
    borderRadius: 12,
    paddingHorizontal: 14,
    paddingVertical: 10,
  },
  sheetList: { gap: 2 },
  rowIcon: { width: 24, height: 24, marginRight: 14 },
  pinnedHead: { paddingHorizontal: 16 },
  scroll: { flex: 1 },
  footer: { paddingHorizontal: 16, paddingTop: 8 },
  back: { paddingVertical: 8, width: 40 },
  screenContent: { paddingHorizontal: 16, paddingTop: 4, paddingBottom: 32, gap: 2 },
  headline: { paddingTop: 4, paddingBottom: 16, gap: 2 },
  section: { paddingTop: 20, paddingBottom: 8, paddingHorizontal: 4 },
  row: {
    padding: 18,
    flexDirection: "row",
    alignItems: "center",
    gap: 14,
  },
  rowStacked: { padding: 18 },
  rowText: { flex: 1, gap: 3 },
  rowActions: { flexDirection: "row", gap: 8, paddingHorizontal: 18, paddingBottom: 14 },
  badge: {
    overflow: "hidden",
    borderRadius: corner.small,
    paddingHorizontal: 14,
    paddingVertical: 7,
  },
  empty: { paddingTop: 48, paddingHorizontal: 24, paddingBottom: 24, gap: 12, alignItems: "center" },
  emptyText: { textAlign: "center" },
  emptyIcon: { width: 88, height: 88, borderRadius: 28, alignItems: "center", justifyContent: "center" },
  emptyIconImage: { width: 36, height: 36 },
});

/** Matches the Compose kit: a search field earns its place at this length. */
const PICKER_SEARCH_MIN = 8;

export function M3PickerRow({
  label,
  value,
  placeholder,
  onPress,
  disabled,
  index = 0,
  count = 1,
}: M3PickerRowProps) {
  return (
    <M3Row
      index={index}
      count={count}
      title={label}
      meta={value ?? placeholder}
      onPress={disabled ? undefined : withHaptic(onPress)}
      trailing={
        disabled ? undefined : (
          <Text style={[typeScale.titleMedium, { color: palette.onSurfaceVariant }]}>
            ⌄
          </Text>
        )
      }
    />
  );
}

/**
 * A slide-up modal rather than Compose's bottom sheet — the nearest thing React
 * Native ships, and close enough in behaviour that the screen code is identical
 * across platforms.
 */
export function M3Picker({
  visible,
  title,
  options,
  value,
  onChange,
  onDismiss,
  searchable,
  emptyTitle = "Nothing to choose from",
  emptyBody = "There is nothing here yet.",
  icon,
}: M3PickerProps) {
  const [query, setQuery] = useState("");

  useEffect(() => {
    if (!visible) setQuery("");
  }, [visible]);

  const showSearch = searchable ?? options.length >= PICKER_SEARCH_MIN;
  const needle = query.trim().toLowerCase();
  const shown = needle
    ? options.filter((option) =>
        `${option.label} ${option.meta ?? ""}`.toLowerCase().includes(needle),
      )
    : options;

  return (
    <Modal
      visible={visible}
      animationType="slide"
      transparent
      onRequestClose={onDismiss}
    >
      <Pressable style={styles.sheetScrim} onPress={onDismiss} />
      <View style={[styles.sheet, { backgroundColor: palette.surfaceContainerLow }]}>
        <View style={[styles.sheetGrip, { backgroundColor: palette.outlineVariant }]} />
        <Text style={[typeScale.titleLarge, { color: palette.onSurface }]}>{title}</Text>
        {showSearch ? (
          <TextInput
            placeholder="Search"
            placeholderTextColor={palette.onSurfaceVariant}
            value={query}
            onChangeText={setQuery}
            style={[
              styles.sheetSearch,
              { color: palette.onSurface, borderColor: palette.outline },
            ]}
          />
        ) : null}
        {shown.length === 0 ? (
          <M3Empty
            title={needle ? "No matches" : emptyTitle}
            body={needle ? `Nothing here matches “${query.trim()}”.` : emptyBody}
            icon={icon}
          />
        ) : (
          <ScrollView contentContainerStyle={styles.sheetList}>
            {shown.map((option, index) => (
              <M3Row
                key={index}
                index={index}
                count={shown.length}
                title={option.label}
                meta={option.meta}
                leadingIcon={option.icon}
                onPress={() => {
                  onChange(option.id);
                  onDismiss();
                }}
                trailing={
                  option.id === value ? (
                    <Text style={[typeScale.titleMedium, { color: palette.primary }]}>
                      ✓
                    </Text>
                  ) : undefined
                }
              />
            ))}
          </ScrollView>
        )}
      </View>
    </Modal>
  );
}

// Public types, so screens import everything from the kit entry.
export type { M3HeroShape, M3HeroSlide } from "./types";

/** An on/off switch at a row's end. */
export function M3Toggle({ value, onChange, disabled, label }: M3ToggleProps) {
  return <Switch value={value} onValueChange={onChange} disabled={disabled} accessibilityLabel={label} />;
}

/** The shape of what's coming while a screen loads for the first time. */
export function M3Skeleton(props: M3SkeletonProps) {
  return <SkeletonBlocks {...props} />;
}

/** Something new arriving in a list: a short rise and fade. */
export function M3Appear({ children, animate = true }: M3AppearProps) {
  const [rise] = useState(() => new Animated.Value(animate ? 0 : 1));
  useEffect(() => {
    Animated.spring(rise, { toValue: 1, useNativeDriver: true }).start();
  }, [rise]);
  return (
    <Animated.View
      style={{ opacity: rise, transform: [{ translateY: rise.interpolate({ inputRange: [0, 1], outputRange: [12, 0] }) }] }}
    >
      {children}
    </Animated.View>
  );
}

/** The whole screen, when the app opened signed in but couldn't reach the cloud. */
export function M3Offline({ checking, onRetry }: M3OfflineProps) {
  const [rise] = useState(() => new Animated.Value(0));
  useEffect(() => {
    Animated.spring(rise, { toValue: 1, useNativeDriver: true }).start();
  }, [rise]);
  return (
    <View style={[styles.offline, { backgroundColor: palette.background }]}>
      <Animated.View
        style={[
          styles.offlineBody,
          { opacity: rise, transform: [{ scale: rise.interpolate({ inputRange: [0, 1], outputRange: [0.92, 1] }) }] },
        ]}
      >
        <View style={[styles.emptyIcon, { backgroundColor: palette.secondaryContainer }]}>
          {checking ? <ActivityIndicator color={palette.onSecondaryContainer} /> : <Image source={require("@/assets/icons/wifi_off.xml")} style={styles.emptyIconImage} />}
        </View>
        <Text style={[typeScale.headlineMedium, { color: palette.onSurface, textAlign: "center" }]}>Can’t reach NEXIQ</Text>
        <Text style={[typeScale.bodyLarge, { color: palette.onSurfaceVariant, textAlign: "center" }]}>
          Your phone is offline, or NEXIQ isn’t answering. Your screens keep playing what they have. This tries again on its own.
        </Text>
        <M3Button title={checking ? "Checking…" : "Try again"} disabled={checking} onPress={onRetry} />
      </Animated.View>
    </View>
  );
}

export function M3Launch() {
  // No Compose glow off Android; the mark on the brand ground still matches
  // the system splash, which is the part that has to line up.
  return (
    <View style={styles.launch}>
      <Image
        source={require("@/assets/images/splash-icon.png")}
        style={styles.launchMark}
        resizeMode="contain"
      />
      <ActivityIndicator color={palette.primary} />
    </View>
  );
}

export function M3Segmented({ options, value, onChange }: import("./types").M3SegmentedProps) {
  return <M3ChipRow>{options.map(option => <M3Chip key={option.id} label={option.label} selected={value === option.id} onPress={() => onChange(option.id)} />)}</M3ChipRow>;
}
