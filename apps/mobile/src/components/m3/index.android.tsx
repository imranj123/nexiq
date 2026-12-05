import {
  SegmentedButton,
  SingleChoiceSegmentedButtonRow,
  Button,
  Column,
  Host,
  AlertDialog,
  AnimatedVisibility,
  EnterTransition,
  ExtendedFloatingActionButton,
  ExitTransition,
  Icon,
  IconButton,
  Image,
  Box,
  FilterChip,
  LazyColumn,
  LinearWavyProgressIndicator,
  ModalBottomSheet,
  type ModalBottomSheetRef,
  LoadingIndicator,
  OutlinedButton,
  PullToRefreshBox,
  Row,
  Shape,
  Snackbar,
  Switch,
  SnackbarHost,
  type SnackbarHostRef,
  type SnackbarResult,
  TextButton,
  Text,
} from "@expo/ui/jetpack-compose";
import {
  alpha,
  background,
  clickable,
  clip,
  fillMaxSize,
  fillMaxWidth,
  height,
  horizontalScroll,
  matchParentSize,
  padding,
  align,
  animateContentSize,
  animated,
  blur,
  graphicsLayer,
  offset,
  onGloballyPositioned,
  imePadding,
  onSizeChanged,
  paddingAll,
  rotate,
  verticalScroll,
  Shapes,
  size,
  spring,
  tween,
  weight,
  width,
} from "@expo/ui/jetpack-compose/modifiers";
import { useCallback, useEffect, useRef, useState } from "react";
import { useWindowDimensions } from "react-native";
import { useReducedMotion } from "react-native-reanimated";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { corner, groupedCorners, typeScale } from "@/constants/m3";
import { resolvedScheme } from "@/theme/appearance";
import { usePalette } from "@/theme/use-palette";
import { M3Field } from "./fields";
import { haptic, haptics, withHaptic } from "@/lib/haptics";
import { SheetHandle } from "@/components/m3/sheet-handle.android";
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
  M3HeroSlide,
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

const FILL = [fillMaxSize()];
const ARROW_BACK = require("@/assets/icons/arrow_back.xml");
/**
 * Semantic state colours. Positive and warning stay fixed so "offline" never
 * reads as fine on a green wallpaper; neutral follows the palette, which is
 * why this is a function — see {@link zoneTones}.
 */
function tones(palette: typeof import("@/theme/material").palette) {
  // Fixed per scheme rather than fixed outright: a dark forest container with
  // pale green text is unreadable on a light ground. The rule the fixed values
  // exist for is unchanged — these never come from the wallpaper, so "offline"
  // cannot read as fine because someone's accent happens to be green.
  const light = resolvedScheme() === "light";
  return {
    positive: light
      ? { container: "#cdeeda", content: "#0b3d24" }
      : { container: "#123021", content: "#7ee2a8" },
    warning: light
      ? { container: "#fbe6c4", content: "#4a3208" }
      : { container: "#3a2a12", content: "#f5c26b" },
    neutral: {
      container: palette.surfaceContainerHighest,
      content: palette.onSurfaceVariant,
    },
  } as const;
}

/**
 * A Material 3 Expressive screen: a Compose scroll container with the
 * platform's pull-to-refresh. Children are list items, so every screen gets
 * native scrolling and a real refresh gesture rather than a JS approximation.
 */
/**
 * How far the headline has to scroll away before the app bar takes over the
 * title, as a fraction of the headline's own height. At 0.7 the large title
 * has already left the viewport, so the two are never both readable.
 */
const COLLAPSE_AT = 0.7;

/** Dead band so a fingertip resting on the threshold cannot flicker it. */
const COLLAPSE_HYSTERESIS = 12;

/** Material's small top app bar height, used once the bar has something in it. */
const BAR_HEIGHT = 48;

/** The collapsed bar with a subtitle line under its title. */
const BAR_HEIGHT_WITH_SUBTITLE = 56;

/**
 * How far the content steps down while a refresh runs.
 *
 * Material3's `PullToRefreshBox` draws its indicator *over* the content and
 * translates only itself, so the Expressive look — content easing down to make
 * room for the indicator — has to be added here. It exposes no pull progress,
 * so this is driven by the refresh itself: the step happens when the pull
 * triggers, not while the finger drags.
 *
 * Sized to clear the indicator rather than to look like a nudge — at anything
 * less the headline slides under the spinner instead of below it.
 */
const REFRESH_SHIFT = 96;

/** Long enough to read as the content easing down rather than jumping. */
const REFRESH_SHIFT_MS = 320;

/** Moves the indicator up into the gap, clear of the headline beneath it. */
const REFRESH_INDICATOR_LIFT = 36;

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
  leading,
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
  const palette = usePalette();
  // The Compose tree draws edge to edge, so the app bar owes the status bar
  // its inset.
  const insets = useSafeAreaInsets();
  // A snackbar floats above persistent bottom content rather than over it, so
  // it needs to know how tall the pinned footer actually is.
  const [footerHeight, setFooterHeight] = useState(0);
  const [fabHeight, setFabHeight] = useState(0);

  // With a pinned header the whole head stays put; otherwise the headline
  // scrolls with the content, which is how a large top app bar behaves.
  const pinned = !!header;
  const showBusy = useHeldBusy(!!busy);

  // A large top app bar hands its title to the bar once the headline scrolls
  // away, and takes it back at the top. `LazyColumn` exposes no scroll offset,
  // so the two report their own window positions instead and the gap between
  // them is how far the list has travelled.
  //
  // The reference line is the *top of the scrolling viewport*, not the bottom
  // of the app bar. They sit at the same place today, but measuring the
  // viewport is what makes this immune to anything inserted between the bar and
  // the list — the busy indicator, or a banner added later. Anchoring to the
  // app bar instead would move the headline without moving the reference, and
  // silently shift the collapse point by that element's height.
  //
  // Measuring a gap rather than the headline alone also keeps pull-to-refresh
  // honest: it pushes the headline *down*, which reads as a negative distance
  // instead of a phantom scroll.
  const viewportTop = useRef(0);
  const [collapsed, setCollapsed] = useState(false);

  const trackViewport = useCallback((layout: { y: number }) => {
    viewportTop.current = layout.y;
  }, []);

  const trackHeadline = useCallback((layout: { y: number; height: number }) => {
    const scrolled = viewportTop.current - layout.y;
    const point = layout.height * COLLAPSE_AT;
    // React bails out when the value is unchanged, so this costs a comparison
    // per frame and a render only when it actually flips.
    setCollapsed((current) =>
      current ? scrolled > point - COLLAPSE_HYSTERESIS : scrolled > point,
    );
  }, []);

  const headline = title ? (
    <Column
      modifiers={[
        fillMaxWidth(),
        padding(4, 4, 4, 16),
        ...(pinned ? [] : [onGloballyPositioned(trackHeadline)]),
      ]}
    >
      <Text style={typeScale.displaySmall} color={palette.onSurface}>
        {title}
      </Text>
      {subtitle ? (
        <Text style={typeScale.bodyMedium} color={palette.onSurfaceVariant}>
          {subtitle}
        </Text>
      ) : null}
    </Column>
  ) : null;

  const list = (
    <LazyColumn
      modifiers={[
        ...FILL,
        ...(onRefresh
          ? [
              graphicsLayer({
                translationY: animated(
                  refreshing ? REFRESH_SHIFT : 0,
                  tween({ durationMillis: REFRESH_SHIFT_MS, easing: "ease" }),
                ),
              }),
            ]
          : []),
      ]}
      contentPadding={{ start: 16, end: 16, top: 0, bottom: 32 }}
      verticalArrangement={{ spacedBy: 2 }}
    >
      {pinned ? null : headline}
      {children}
    </LazyColumn>
  );

  const scroller = onRefresh ? (
    <PullToRefreshBox
      modifiers={[
        fillMaxWidth(),
        weight(1),
        onGloballyPositioned(trackViewport),
      ]}
      isRefreshing={!!refreshing}
      onRefresh={withHaptic(onRefresh, "refresh")}
      contentAlignment="topCenter"
      indicator={{
        color: palette.primary,
        containerColor: palette.surfaceContainerHigh,
        // Lifted into the gap the content opens below it. Left alone, Material
        // rests it at the pull distance, which lands level with the headline.
        modifiers: [offset(0, -REFRESH_INDICATOR_LIFT)],
      }}
    >
      {list}
    </PullToRefreshBox>
  ) : (
    <Column
      modifiers={[
        fillMaxWidth(),
        weight(1),
        onGloballyPositioned(trackViewport),
      ]}
    >
      {list}
    </Column>
  );

  return (
    <Host
      style={{ flex: 1 }}
      colorScheme={palette.scheme}
      useViewportSizeMeasurement
    >
      <Box modifiers={FILL} contentAlignment="bottomCenter">
        {backdrop}
        <Column modifiers={FILL}>
          <Box modifiers={[fillMaxWidth()]}>
            {/*
            Material fills a top app bar with a container colour once content
            is scrolling beneath it. Without it the list runs straight into the
            title with nothing separating them. The fill is a layer of its own
            so it can cross-fade — switching `background` outright would snap.
          */}
            <Box
              modifiers={[
                matchParentSize(),
                graphicsLayer({
                  alpha: animated(
                    collapsed && !pinned ? 1 : 0,
                    tween({ durationMillis: 220, easing: "ease" }),
                  ),
                }),
                // Transparent unless collapsed: the alpha above alone didn't hide
                // it, so the fill sat behind the status bar as a lighter band.
                background(
                  collapsed && !pinned ? palette.surfaceContainer : "#00000000",
                ),
              ]}
            />
            {/*
            The row takes its height from whatever it holds, so a tab screen
            with no back button and no collapsed title is just the status bar
            inset rather than an empty 48dp band above the headline. Each thing
            that can appear in it carries the bar height itself, and
            `animateContentSize` turns the arrival into a grow rather than a
            jump.
          */}
            <Column modifiers={[fillMaxWidth()]}>
              <Row
                modifiers={[
                  fillMaxWidth(),
                  padding(4, insets.top + 4, 4, 4),
                  animateContentSize(),
                ]}
                verticalAlignment="center"
              >
                {onBack ? (
                  <IconButton
                    onClick={withHaptic(onBack)}
                    colors={{ contentColor: palette.onSurface }}
                  >
                    <Icon source={ARROW_BACK} size={24} />
                  </IconButton>
                ) : leading ? (
                  <Box
                    modifiers={[height(BAR_HEIGHT), padding(8, 0, 0, 0)]}
                    contentAlignment="center"
                  >
                    {leading}
                  </Box>
                ) : null}
                {title && !pinned ? (
                  <AnimatedVisibility
                    visible={collapsed}
                    enterTransition={EnterTransition.fadeIn().plus(
                      EnterTransition.slideInVertically({
                        initialOffsetY: 0.6,
                      }),
                    )}
                    exitTransition={ExitTransition.fadeOut().plus(
                      ExitTransition.slideOutVertically({ targetOffsetY: 0.6 }),
                    )}
                  >
                    {/* Material 3 Expressive's app bar carries a subtitle under the
                  title, so the collapsed bar keeps the headline's context
                  ("Main Venue · Updated just now"), as iOS's bar does. */}
                    <Column
                      modifiers={[
                        height(
                          subtitle ? BAR_HEIGHT_WITH_SUBTITLE : BAR_HEIGHT,
                        ),
                        padding(onBack || leading ? 8 : 12, 0, 16, 0),
                      ]}
                      verticalArrangement="center"
                    >
                      <Text
                        style={typeScale.titleLarge}
                        color={palette.onSurface}
                        maxLines={1}
                        overflow="ellipsis"
                      >
                        {title}
                      </Text>
                      {subtitle ? (
                        <Text
                          style={typeScale.labelMedium}
                          color={palette.onSurfaceVariant}
                          maxLines={1}
                          overflow="ellipsis"
                        >
                          {subtitle}
                        </Text>
                      ) : null}
                    </Column>
                  </AnimatedVisibility>
                ) : null}
              </Row>
              {/*
            Indeterminate: `fetch` reports no upload progress, so there is no
            honest percentage to draw.

            It animates in rather than snapping for a reason beyond polish. The
            bar and the headline report their positions as separate events, so a
            snapped appearance could land a frame where only one had moved —
            a ~14dp jump against a 12dp hysteresis band, enough to flip the
            collapse. Ramping the height keeps the per-frame delta ~1dp.
            `AnimatedVisibility` already animates its own size, so this must not
            also carry `animateContentSize`.
          */}
              <AnimatedVisibility
                visible={showBusy}
                enterTransition={EnterTransition.fadeIn().plus(
                  EnterTransition.expandVertically(),
                )}
                exitTransition={ExitTransition.fadeOut().plus(
                  ExitTransition.shrinkVertically(),
                )}
              >
                <LinearWavyProgressIndicator
                  modifiers={[fillMaxWidth(), padding(16, 0, 16, 8)]}
                  color={palette.primary}
                  trackColor={palette.surfaceContainerHighest}
                />
              </AnimatedVisibility>
            </Column>
          </Box>

          {pinned ? (
            <Column modifiers={[fillMaxWidth(), padding(16, 0, 16, 0)]}>
              {headline}
              {header}
            </Column>
          ) : null}

          {scroller}

          {footer ? (
            <Column
              modifiers={[
                fillMaxWidth(),
                padding(16, 8, 16, insets.bottom + 12),
                onSizeChanged((next) => setFooterHeight(next.height)),
              ]}
            >
              {footer}
            </Column>
          ) : null}

          {dialog}
          {sheet}
        </Column>

        {fab ? (
          <Column
            modifiers={[
              align("bottomEnd"),
              padding(16, 16, 16, (footer ? footerHeight : insets.bottom) + 16),
              onSizeChanged((next) => setFabHeight(next.height)),
            ]}
          >
            {fab}
          </Column>
        ) : null}

        <M3SnackbarHost
          request={snackbar}
          bottomInset={
            (footer ? footerHeight : insets.bottom) +
            12 +
            (fab ? fabHeight + 8 : 0)
          }
        />
      </Box>
    </Host>
  );
}

/** Gap between attempts to reach a snackbar host that has not composed yet. */
const SNACKBAR_RETRY_MS = 120;

/** About a second of retries — far longer than a mount, short of a hang. */
const SNACKBAR_RETRIES = 8;

/**
 * Bridges a declarative request to Compose's imperative snackbar host. The last
 * shown message is remembered so a re-render does not replay it.
 */
function M3SnackbarHost({
  request,
  bottomInset,
}: {
  request?: M3SnackbarRequest;
  bottomInset: number;
}) {
  const palette = usePalette();
  const host = useRef<SnackbarHostRef>(null);
  const shown = useRef<string | undefined>(undefined);
  // Callers build the request inline, so it is a new object every render. Held
  // in a ref instead of a dependency, the effect runs once per message — which
  // is what lets a retry survive the re-renders that follow a mount.
  const latest = useRef(request);
  latest.current = request;
  const message = request?.message;

  useEffect(() => {
    if (!message) {
      shown.current = undefined;
      return;
    }
    if (shown.current === message) return;
    shown.current = message;

    let cancelled = false;
    let retry: ReturnType<typeof setTimeout> | undefined;

    const attempt = (remaining: number) => {
      if (cancelled) return;
      const current = latest.current;
      void host.current
        ?.showSnackbar({
          message,
          actionLabel: current?.actionLabel,
          withDismissAction: !current?.actionLabel,
          duration: current?.actionLabel ? "long" : "short",
        })
        .then((result: SnackbarResult) => {
          if (cancelled) return;
          if (result === "actionPerformed") latest.current?.onAction?.();
          latest.current?.onDismiss?.();
        })
        .catch(() => {
          // The host registers `showSnackbar` from inside its Compose content,
          // so a message raised in the same commit as the mount arrives before
          // there is a handler — a screen that fails its first load does this
          // every time. Retry briefly rather than dropping the message; once
          // the retries are spent the rejection stays swallowed, because the
          // other way to land here is the host being torn down mid-call.
          if (cancelled || remaining === 0) return;
          retry = setTimeout(() => attempt(remaining - 1), SNACKBAR_RETRY_MS);
        });
    };

    attempt(SNACKBAR_RETRIES);

    return () => {
      cancelled = true;
      if (retry) clearTimeout(retry);
    };
  }, [message]);

  return (
    <SnackbarHost
      ref={host}
      modifiers={[fillMaxWidth(), padding(12, 0, 12, bottomInset)]}
    >
      <Snackbar
        containerColor={palette.inverseSurface}
        contentColor={palette.inverseOnSurface}
        actionContentColor={palette.inversePrimary}
        dismissActionContentColor={palette.inverseOnSurface}
      />
    </SnackbarHost>
  );
}

/** Display-scale screen headline. */
export function M3Headline({ title, meta }: M3HeadlineProps) {
  const palette = usePalette();
  return (
    <Column modifiers={[fillMaxWidth(), padding(0, 4, 0, meta ? 20 : 16)]}>
      <Text style={typeScale.displaySmall} color={palette.onSurface}>
        {title}
      </Text>
      {meta ? (
        <Text style={typeScale.bodyMedium} color={palette.onSurfaceVariant}>
          {meta}
        </Text>
      ) : null}
    </Column>
  );
}

/** Group label that sits above a connected run of rows. */
export function M3Section({ label }: M3SectionProps) {
  const palette = usePalette();
  return (
    <Text
      modifiers={[fillMaxWidth(), padding(4, 20, 4, 8)]}
      style={typeScale.labelLarge}
      color={palette.primary}
    >
      {label}
    </Text>
  );
}

/**
 * One row of a connected group. Large outer corners and tight inner ones make
 * a run of rows read as a single object — the Expressive list shape.
 */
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
  const palette = usePalette();
  const badgeTone = badge ? tones(palette)[badge.tone] : undefined;

  return (
    <Column
      modifiers={[
        fillMaxWidth(),
        clip(Shapes.RoundedCorner(groupedCorners(index, count))),
        background(palette.surfaceContainer),
        ...(onPress ? [clickable(withHaptic(onPress)!)] : []),
        paddingAll(18),
      ]}
      verticalArrangement={{ spacedBy: 3 }}
    >
      {media}
      <Row
        modifiers={[fillMaxWidth()]}
        verticalAlignment="center"
        horizontalArrangement={{ spacedBy: 14 }}
      >
        {leading}
        {leadingIcon ? (
          <Icon
            source={leadingIcon}
            size={24}
            tint={palette.onSurfaceVariant}
          />
        ) : null}
        <Column modifiers={[weight(1)]} verticalArrangement={{ spacedBy: 3 }}>
          <Text style={typeScale.titleMedium} color={palette.onSurface}>
            {title}
          </Text>
          {meta ? (
            <Text style={typeScale.bodyMedium} color={palette.onSurfaceVariant}>
              {meta}
            </Text>
          ) : null}
          {caption ? (
            <Text
              style={typeScale.labelMedium}
              color={palette.onSurfaceVariant}
            >
              {caption}
            </Text>
          ) : null}
        </Column>

        {badge ? (
          <Text
            modifiers={[
              clip(Shapes.RoundedCorner(corner.small)),
              background(badgeTone!.container),
              padding(14, 7, 14, 7),
            ]}
            style={typeScale.labelMedium}
            color={badgeTone!.content}
          >
            {badge.label}
          </Text>
        ) : null}
        {trailing}
      </Row>

      {actions ? (
        <Row
          modifiers={[fillMaxWidth(), padding(0, 10, 0, 0)]}
          horizontalArrangement={{ spacedBy: 8 }}
        >
          {actions}
        </Row>
      ) : null}
    </Column>
  );
}

/**
 * Placeholder for a view with nothing in it yet. Centred with an icon, so a
 * blank screen names what is missing instead of reading as a failure.
 */
export function M3Empty({ title, body, icon }: M3EmptyProps) {
  const palette = usePalette();
  return (
    <Column
      modifiers={[fillMaxWidth(), padding(24, 48, 24, 24)]}
      horizontalAlignment="center"
      verticalArrangement={{ spacedBy: 12 }}
    >
      {icon ? (
        <Row
          modifiers={[
            size(88, 88),
            clip(Shapes.RoundedCorner(corner.extraLargeIncreased)),
            background(palette.surfaceContainerHigh),
          ]}
          horizontalArrangement="center"
          verticalAlignment="center"
        >
          <Icon source={icon} size={36} tint={palette.onSurfaceVariant} />
        </Row>
      ) : null}
      <Text
        style={{ ...typeScale.titleLarge, textAlign: "center" }}
        color={palette.onSurface}
      >
        {title}
      </Text>
      <Text
        style={{ ...typeScale.bodyMedium, textAlign: "center" }}
        color={palette.onSurfaceVariant}
      >
        {body}
      </Text>
    </Column>
  );
}

/** Hidden for the first frame when it should animate, then shown. */
function useShownAfterMount(animate: boolean) {
  const [shown, setShown] = useState(!animate);
  useEffect(() => {
    if (shown) return;
    const timer = setTimeout(() => setShown(true), 16);
    return () => clearTimeout(timer);
  }, [shown]);
  return shown;
}

/**
 * Something new arriving in a list (a screen just linked, an upload):
 * Compose's own enter transition, fading in as it grows into
 * its place. Compose only animates a view that mounts hidden, hence the hook.
 */
export function M3Appear({ children, animate = true }: M3AppearProps) {
  const shown = useShownAfterMount(animate);
  return (
    <AnimatedVisibility
      visible={shown}
      enterTransition={EnterTransition.fadeIn().plus(EnterTransition.expandVertically())}
    >
      {children}
    </AnimatedVisibility>
  );
}

/** How the skeleton breathes: its opacity, step by step, and back. */
const BREATH = [1, 0.86, 0.72, 0.6, 0.52, 0.6, 0.72, 0.86];
const BREATH_STEP_MS = 120;

/**
 * The shape of what's coming while a screen loads for the first time, in
 * place of a spinner: grey blocks where the rows or cards will be, breathing
 * together. Drawn in Compose, not hosted from React Native: a hosted view in
 * a list was re-attached on the way back to a screen and crashed. The breath
 * is driven from JS and remounts each step, since a modifier here applies
 * only when its view mounts (AGENTS.md); it holds still for less motion.
 */
export function M3Skeleton({ variant = "rows", count }: M3SkeletonProps) {
  const palette = usePalette();
  const still = useReducedMotion();
  const [step, setStep] = useState(0);
  useEffect(() => {
    if (still) return;
    const timer = setInterval(() => setStep((s) => (s + 1) % BREATH.length), BREATH_STEP_MS);
    return () => clearInterval(timer);
  }, [still]);
  const fade = alpha(still ? 0.8 : BREATH[step]);
  const block = (h: number, r: number, w?: number) => (
    <Box
      modifiers={[
        ...(w ? [width(w)] : [fillMaxWidth()]),
        height(h),
        clip(Shapes.RoundedCorner(r)),
        background(palette.surfaceContainerHigh),
        fade,
      ]}
    />
  );
  const line = (fraction: number, h = 14) => (
    <Box modifiers={[fillMaxWidth(fraction), height(h), clip(Shapes.RoundedCorner(h / 2)), background(palette.surfaceContainerHigh), fade]} />
  );
  const row = (key: number) => (
    <Row
      key={key}
      modifiers={[fillMaxWidth(), clip(Shapes.RoundedCorner(20)), background(palette.surfaceContainerLow), paddingAll(14)]}
      verticalAlignment="center"
      horizontalArrangement={{ spacedBy: 14 }}
    >
      {block(40, 12, 40)}
      <Column modifiers={[weight(1)]} verticalArrangement={{ spacedBy: 8 }}>
        {line(0.62)}
        {line(0.38, 11)}
      </Column>
    </Row>
  );
  const card = () => (
    <Column
      modifiers={[weight(1), height(150), clip(Shapes.RoundedCorner(32)), background(palette.surfaceContainerLow), paddingAll(18)]}
      verticalArrangement={{ spacedBy: 40 }}
    >
      {block(44, 22, 44)}
      <Column verticalArrangement={{ spacedBy: 8 }}>
        {line(0.7, 16)}
        {line(0.45, 11)}
      </Column>
    </Column>
  );
  return (
    // Keyed by the step: each breath is a fresh mount, so its alpha applies.
    <Column key={step} modifiers={[fillMaxWidth(), padding(0, 8, 0, 8)]} verticalArrangement={{ spacedBy: 12 }}>
      {variant === "cards" ? (
        <>
          {block(170, 32)}
          {Array.from({ length: count ?? 2 }, (_, i) => (
            <Row key={i} modifiers={[fillMaxWidth()]} horizontalArrangement={{ spacedBy: 12 }}>
              {card()}
              {card()}
            </Row>
          ))}
        </>
      ) : variant === "detail" ? (
        <>
          {block(170, 32)}
          {line(0.4, 20)}
          {Array.from({ length: count ?? 4 }, (_, i) => row(i))}
        </>
      ) : (
        Array.from({ length: count ?? 7 }, (_, i) => row(i))
      )}
    </Column>
  );
}

/**
 * The whole screen, when the app opened signed in but couldn't reach the
 * cloud: what happened, and Try again. It rises in with Compose's own
 * enter transition, and while a check runs the Expressive loading indicator
 * morphs where the icon was.
 */
export function M3Offline({ checking, onRetry }: M3OfflineProps) {
  const palette = usePalette();
  // Compose only animates a view that mounts hidden, so it's shown a frame later.
  const [shown, setShown] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setShown(true), 16);
    return () => clearTimeout(timer);
  }, []);
  return (
    <Host style={{ flex: 1 }} colorScheme={palette.scheme} useViewportSizeMeasurement>
      <Box modifiers={[fillMaxSize(), background(palette.background)]} contentAlignment="center">
        <AnimatedVisibility
          visible={shown}
          enterTransition={EnterTransition.fadeIn().plus(EnterTransition.scaleIn({ initialScale: 0.92 }))}
        >
          <Column
            modifiers={[fillMaxWidth(), padding(32, 0, 32, 0)]}
            horizontalAlignment="center"
            verticalArrangement={{ spacedBy: 16 }}
          >
            <Box
              modifiers={[
                size(112, 112),
                clip(Shapes.RoundedCorner(corner.extraLargeIncreased)),
                background(palette.secondaryContainer),
              ]}
              contentAlignment="center"
            >
              {checking ? (
                <LoadingIndicator color={palette.onSecondaryContainer} />
              ) : (
                <Icon source={require("@/assets/icons/wifi_off.xml")} size={48} tint={palette.onSecondaryContainer} />
              )}
            </Box>
            <Text style={{ ...typeScale.headlineMedium, textAlign: "center" }} color={palette.onSurface}>
              Can’t reach NEXIQ
            </Text>
            <Text style={{ ...typeScale.bodyLarge, textAlign: "center" }} color={palette.onSurfaceVariant}>
              Your phone is offline, or NEXIQ isn’t answering. Your screens keep playing what they have. This tries again on its own.
            </Text>
            <M3Button title={checking ? "Checking…" : "Try again"} disabled={checking} onPress={onRetry} />
          </Column>
        </AnimatedVisibility>
      </Box>
    </Host>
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
  const palette = usePalette();
  const enabled = !loading && !disabled;
  const label = loading ? "Working…" : title;
  const shared =
    layout === "inline"
      ? [weight(1), height(56)]
      : [fillMaxWidth(), padding(0, 16, 0, 0), height(56)];

  if (variant === "outlined") {
    return (
      <OutlinedButton
        modifiers={shared}
        enabled={enabled}
        onClick={withHaptic(onPress)}
        shape={Shape.Pill({})}
        colors={{
          contentColor: palette.primary,
          disabledContentColor: palette.onSurfaceVariant,
        }}
      >
        <Text style={typeScale.labelLarge}>{label}</Text>
      </OutlinedButton>
    );
  }

  return (
    <Button
      modifiers={shared}
      enabled={enabled}
      onClick={withHaptic(onPress)}
      shape={Shape.Pill({})}
      colors={
        variant === "error"
          ? {
              containerColor: palette.errorContainer,
              contentColor: palette.onErrorContainer,
              disabledContainerColor: palette.surfaceContainerHigh,
              disabledContentColor: palette.onSurfaceVariant,
            }
          : {
              containerColor: palette.primary,
              contentColor: palette.onPrimary,
              disabledContainerColor: palette.surfaceContainerHigh,
              disabledContentColor: palette.onSurfaceVariant,
            }
      }
    >
      <Text style={typeScale.labelLarge}>{label}</Text>
    </Button>
  );
}

/** A tonal stat tile: small label over a large value. */
export function M3Stat({ label, value }: M3StatProps) {
  const palette = usePalette();
  return (
    <Column
      modifiers={[
        weight(1),
        clip(Shapes.RoundedCorner(corner.extraLarge)),
        background(palette.secondaryContainer),
        paddingAll(16),
      ]}
      verticalArrangement={{ spacedBy: 4 }}
    >
      <Text style={typeScale.labelMedium} color={palette.onSecondaryContainer}>
        {label}
      </Text>
      <Text style={typeScale.titleLarge} color={palette.onSecondaryContainer}>
        {value}
      </Text>
    </Column>
  );
}

/** A labelled progress track. */
export function M3Meter({ label, pct, caption }: M3MeterProps) {
  const palette = usePalette();
  const clamped = Math.min(100, Math.max(0, pct));
  return (
    <Column
      modifiers={[fillMaxWidth(), paddingAll(4)]}
      verticalArrangement={{ spacedBy: 6 }}
    >
      <Row
        modifiers={[fillMaxWidth()]}
        horizontalArrangement="spaceBetween"
        verticalAlignment="center"
      >
        <Text style={typeScale.bodyMedium} color={palette.onSurface}>
          {label}
        </Text>
        <Text style={typeScale.labelMedium} color={palette.onSurfaceVariant}>
          {caption ?? `${clamped.toFixed(0)}%`}
        </Text>
      </Row>
      <Row
        modifiers={[
          fillMaxWidth(),
          clip(Shapes.RoundedCorner(corner.small)),
          background(palette.surfaceContainerHighest),
        ]}
      >
        <Row
          modifiers={[
            fillMaxWidth(clamped / 100),
            clip(Shapes.RoundedCorner(corner.small)),
            background(palette.primary),
            padding(0, 5, 0, 5),
          ]}
        />
      </Row>
    </Column>
  );
}

/** Row container for a run of {@link M3Stat} tiles. */
export function M3StatRow({ children }: { children: React.ReactNode }) {
  return (
    <Row
      modifiers={[fillMaxWidth(), padding(0, 0, 0, 16)]}
      horizontalArrangement={{ spacedBy: 8 }}
    >
      {children}
    </Row>
  );
}

/** Material 3 error container. Errors need to be seen, not whispered. */
export function M3Banner({ message, onRetry, actionLabel = "Retry" }: M3BannerProps) {
  const palette = usePalette();
  return (
    <Row
      modifiers={[
        fillMaxWidth(),
        clip(Shapes.RoundedCorner(corner.large)),
        background(palette.errorContainer),
        paddingAll(16),
      ]}
      verticalAlignment="center"
      horizontalArrangement="spaceBetween"
    >
      <Text
        modifiers={[weight(1)]}
        style={typeScale.bodyMedium}
        color={palette.onErrorContainer}
      >
        {message}
      </Text>
      {onRetry ? (
        <TextButton
          onClick={withHaptic(onRetry)}
          colors={{ contentColor: palette.onErrorContainer }}
        >
          <Text style={typeScale.labelLarge}>{actionLabel}</Text>
        </TextButton>
      ) : null}
    </Row>
  );
}

/**
 * The Material 3 loading indicator, for use inside {@link M3Screen}. It has no
 * `Host` of its own — it is already inside the screen's Compose tree.
 */
export function M3Loading({ label }: M3LoadingProps) {
  const palette = usePalette();
  return (
    <Column
      modifiers={[fillMaxWidth(), padding(0, 48, 0, 8)]}
      horizontalAlignment="center"
      verticalArrangement={{ spacedBy: 16 }}
    >
      <LoadingIndicator color={palette.primary} />
      {label ? (
        <Text style={typeScale.bodyMedium} color={palette.onSurfaceVariant}>
          {label}
        </Text>
      ) : null}
    </Column>
  );
}

/** Screens are 16:9, so previews of them should be too. */
const SCREEN_ASPECT = 16 / 9;
/** Chrome between the window edge and a preview: screen padding + row padding. */
const PREVIEW_INSET = 68;
/** Inset so neighbouring zones read as separate blocks, not one filled area. */
const ZONE_GAP = 3;
/**
 * Alternating tones so overlapping zones (picture-in-picture) stay legible.
 *
 * A Material You palette follows the wallpaper and can change while the
 * app is running, so these are read per render. As a module constant they
 * would hold whatever the colours were at app start.
 */
function zoneTones(palette: typeof import("@/theme/material").palette) {
  return [
    {
      container: palette.primaryContainer,
      content: palette.onPrimaryContainer,
    },
    {
      container: palette.tertiaryContainer,
      content: palette.onTertiaryContainer,
    },
  ];
}

/**
 * Scale drawing of a layout's zones. Zone geometry is in percentages, which
 * Compose has no direct equivalent for, so the box reports its measured width
 * (in dp) and the zones are placed against it.
 */
export function M3ZonePreview({
  zones,
  height: heightOverride,
  selectedId,
  onSelect,
  captionFor,
}: M3ZonePreviewProps) {
  const palette = usePalette();
  const [boxWidth, setBoxWidth] = useState(0);
  const { width: windowWidth } = useWindowDimensions();

  // The box must be given a height before it can report its width, so start
  // from the window estimate and settle on the measured value.
  const contentWidth = boxWidth || windowWidth - PREVIEW_INSET;
  const canvasHeight =
    heightOverride ?? Math.round(contentWidth / SCREEN_ASPECT);
  const zoneColours = zoneTones(palette);

  return (
    <Box
      modifiers={[
        fillMaxWidth(),
        height(canvasHeight),
        clip(Shapes.RoundedCorner(corner.medium)),
        background(palette.surfaceContainerHighest),
        onSizeChanged((next) => setBoxWidth(next.width)),
      ]}
    >
      {boxWidth > 0
        ? zones.map((zone, index) => {
            const isSelected = selectedId === zone.id;
            const tone = zoneColours[index % zoneColours.length];
            return (
              <Column
                key={zone.id}
                modifiers={[
                  offset(
                    (boxWidth * zone.x) / 100 + ZONE_GAP / 2,
                    (canvasHeight * zone.y) / 100 + ZONE_GAP / 2,
                  ),
                  size(
                    Math.max(0, (boxWidth * zone.w) / 100 - ZONE_GAP),
                    Math.max(0, (canvasHeight * zone.h) / 100 - ZONE_GAP),
                  ),
                  clip(Shapes.RoundedCorner(corner.extraSmall)),
                  background(isSelected ? palette.primary : tone.container),
                  ...(onSelect ? [clickable(() => { haptics.select(); onSelect(zone.id); })] : []),
                  ...(zone.name ? [paddingAll(8)] : []),
                ]}
                verticalArrangement={{ spacedBy: 2 }}
              >
                {zone.name ? (
                  <Text
                    style={typeScale.labelMedium}
                    color={isSelected ? palette.onPrimary : tone.content}
                    maxLines={1}
                  >
                    {zone.name}
                  </Text>
                ) : null}
                {zone.name && captionFor?.(zone.id) ? (
                  <Text
                    style={typeScale.labelMedium}
                    color={isSelected ? palette.onPrimary : tone.content}
                    maxLines={1}
                  >
                    {captionFor(zone.id)}
                  </Text>
                ) : null}
              </Column>
            );
          })
        : null}
    </Box>
  );
}

/** A Material 3 filter chip. */
export function M3Chip({ label, selected, onPress, disabled }: M3ChipProps) {
  const palette = usePalette();
  return (
    <FilterChip
      selected={selected}
      enabled={!disabled}
      onClick={() => { if (!selected) haptic("selection"); onPress(); }}
      border={{
        width: 1,
        color: selected ? "#00000000" : palette.outlineVariant,
      }}
      colors={{
        containerColor: palette.surfaceContainerLow,
        labelColor: palette.onSurfaceVariant,
        selectedContainerColor: palette.secondaryContainer,
        selectedLabelColor: palette.onSecondaryContainer,
      }}
    >
      <FilterChip.Label>
        <Text style={typeScale.labelLarge}>{label}</Text>
      </FilterChip.Label>
    </FilterChip>
  );
}

/** Row container for a run of {@link M3Chip}. */
/** An on/off switch at a row's end: Material's Switch, with a tick as it flips. */
export function M3Toggle({ value, onChange, disabled }: M3ToggleProps) {
  return (
    <Switch
      value={value}
      enabled={!disabled}
      onCheckedChange={(next) => {
        haptics.select();
        onChange(next);
      }}
    />
  );
}

export function M3ChipRow({ children }: { children: React.ReactNode }) {
  return (
    <Row
      // Scrolls sideways when there are more chips than fit.
      modifiers={[fillMaxWidth(), horizontalScroll(), padding(0, 0, 0, 12)]}
      horizontalArrangement={{ spacedBy: 8 }}
    >
      {children}
    </Row>
  );
}

/** One full turn, matching the unhurried feel of the Material loading indicator. */
const SPIN_MS = 900;

/** Material's `fastOutSlowIn`: cubic-bezier(0.4, 0, 0.2, 1). */
function fastOutSlowIn(t: number): number {
  // Solve the bezier's x(u) = t by bisection, then return y(u).
  const bez = (u: number, p1: number, p2: number) =>
    3 * (1 - u) * (1 - u) * u * p1 + 3 * (1 - u) * u * u * p2 + u * u * u;
  let lo = 0;
  let hi = 1;
  for (let i = 0; i < 20; i++) {
    const mid = (lo + hi) / 2;
    if (bez(mid, 0.4, 0.2) < t) lo = mid;
    else hi = mid;
  }
  return bez((lo + hi) / 2, 0, 1);
}

/**
 * Eases an angle to `target` over `ms`, updating once a frame, and reports how
 * far through the turn it is (1 at rest).
 */
function useSpin(
  target: number,
  ms: number,
): { angle: number; progress: number; frame: number } {
  const [state, setState] = useState({ angle: target, progress: 1, frame: 0 });
  const current = useRef(target);
  useEffect(() => {
    const from = current.current;
    if (from === target) return;
    const start = Date.now();
    let frame = 0;
    const step = () => {
      const t = Math.min(1, (Date.now() - start) / ms);
      const eased = fastOutSlowIn(t);
      const next = from + (target - from) * eased;
      current.current = next;
      setState((prev) => ({
        angle: next,
        progress: t < 1 ? eased : 1,
        frame: prev.frame + 1,
      }));
      if (t < 1) frame = requestAnimationFrame(step);
    };
    frame = requestAnimationFrame(step);
    return () => cancelAnimationFrame(frame);
  }, [target, ms]);
  return state;
}

const HERO_SHAPES = {
  cookie: Shapes.Material.Cookie9Sided,
  clover: Shapes.Material.Clover4Leaf,
  burst: Shapes.Material.SoftBurst,
} as const;

/**
 * A large Material expressive shape with an icon inside. These shapes are the
 * most recognisable thing Material 3 Expressive added, so onboarding uses them
 * rather than a generic circle.
 */
/** Progress through a short flow: the current step reads as a wide pill. */
export function M3Steps({ count, current, gap = 24 }: M3StepsProps) {
  const palette = usePalette();
  return (
    <Row
      modifiers={[fillMaxWidth(), padding(0, 0, 0, gap)]}
      horizontalArrangement={{ spacedBy: 8 }}
      verticalAlignment="center"
    >
      {/* Spacing comes from the row, not per-dot padding: padding applied
          after size would inset an 8dp dot to nothing. */}
      {Array.from({ length: count }, (_, index) => (
        <Row
          key={index}
          modifiers={[
            size(index === current ? 28 : 8, 8),
            clip(Shapes.RoundedCorner(corner.full)),
            background(
              index === current
                ? palette.primary
                : palette.surfaceContainerHighest,
            ),
          ]}
        />
      ))}
    </Row>
  );
}

const THUMB_SIZE = 56;

/**
 * Leading thumbnail for a media row: the still it is given (a video's comes
 * from the cloud, since Compose cannot decode frames from a URI), else a
 * tonal block rather than a broken image.
 */
export function M3Thumb({ uri, kind }: M3ThumbProps) {
  const palette = usePalette();
  const shape = [
    size(THUMB_SIZE, THUMB_SIZE),
    clip(Shapes.RoundedCorner(corner.medium)),
  ];

  if (uri) {
    return (
      <Image
        modifiers={shape}
        source={{ uri }}
        contentScale="crop"
        contentDescription={null}
      />
    );
  }

  return (
    <Row
      modifiers={[...shape, background(palette.secondaryContainer)]}
      horizontalArrangement="center"
      verticalAlignment="center"
    >
      <Text style={typeScale.labelMedium} color={palette.onSecondaryContainer}>
        {(kind ?? "?").slice(0, 3).toUpperCase()}
      </Text>
    </Row>
  );
}

/** A Material 3 confirmation dialog, themed like the rest of the app. */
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
  const palette = usePalette();
  if (!visible) return null;

  return (
    <AlertDialog
      onDismissRequest={onDismiss}
      colors={{
        containerColor: palette.surfaceContainerHigh,
        titleContentColor: palette.onSurface,
        textContentColor: palette.onSurfaceVariant,
      }}
    >
      <AlertDialog.Title>
        <Text style={typeScale.titleLarge} color={palette.onSurface}>
          {title}
        </Text>
      </AlertDialog.Title>
      {message ? (
        <AlertDialog.Text>
          <Text style={typeScale.bodyMedium} color={palette.onSurfaceVariant}>
            {message}
          </Text>
        </AlertDialog.Text>
      ) : null}
      <AlertDialog.ConfirmButton>
        <TextButton
          onClick={withHaptic(onConfirm)}
          colors={{
            contentColor: destructive ? palette.error : palette.primary,
          }}
        >
          <Text style={typeScale.labelLarge}>{confirmLabel}</Text>
        </TextButton>
      </AlertDialog.ConfirmButton>
      {hideDismiss ? null : (
        <AlertDialog.DismissButton>
          <TextButton
            onClick={withHaptic(onDismiss)}
            colors={{ contentColor: palette.onSurfaceVariant }}
          >
            <Text style={typeScale.labelLarge}>{dismissLabel}</Text>
          </TextButton>
        </AlertDialog.DismissButton>
      )}
    </AlertDialog>
  );
}

/**
 * A Material dialog with one outlined field. Confirm stays disabled until
 * there is something to save, unless the field is `optional`.
 */
export function M3PromptDialog({
  visible,
  title,
  message,
  label = "Name",
  initialValue = "",
  confirmLabel = "Save",
  optional,
  onConfirm,
  onDismiss,
}: M3PromptDialogProps) {
  const palette = usePalette();
  const [value, setValue] = useState(initialValue);
  useEffect(() => {
    if (visible) setValue(initialValue);
  }, [visible, initialValue]);
  if (!visible) return null;
  const trimmed = value.trim();
  const canConfirm = optional || !!trimmed;

  return (
    <AlertDialog
      onDismissRequest={onDismiss}
      colors={{
        containerColor: palette.surfaceContainerHigh,
        titleContentColor: palette.onSurface,
        textContentColor: palette.onSurfaceVariant,
      }}
    >
      <AlertDialog.Title>
        <Text style={typeScale.titleLarge} color={palette.onSurface}>
          {title}
        </Text>
      </AlertDialog.Title>
      <AlertDialog.Text>
        <Column>
          {message ? (
            <Text style={typeScale.bodyMedium} color={palette.onSurfaceVariant}>
              {message}
            </Text>
          ) : null}
          <M3Field
            label={label}
            initialValue={initialValue}
            onChangeText={setValue}
            onSubmit={() => canConfirm && onConfirm(trimmed)}
          />
        </Column>
      </AlertDialog.Text>
      <AlertDialog.ConfirmButton>
        <TextButton
          onClick={() => { if (!canConfirm) return; haptics.tap(); onConfirm(trimmed); }}
          enabled={canConfirm}
          colors={{ contentColor: palette.primary }}
        >
          <Text style={typeScale.labelLarge}>{confirmLabel}</Text>
        </TextButton>
      </AlertDialog.ConfirmButton>
      <AlertDialog.DismissButton>
        <TextButton
          onClick={withHaptic(onDismiss)}
          colors={{ contentColor: palette.onSurfaceVariant }}
        >
          <Text style={typeScale.labelLarge}>Cancel</Text>
        </TextButton>
      </AlertDialog.DismissButton>
    </AlertDialog>
  );
}

/**
 * A stack of shape-clipped photos where only one is visible at a time. Every
 * slide stays mounted so Compose can animate the outgoing and incoming shapes
 * against each other — the shape and the photo change as a single motion.
 */
/**
 * One slide of the carousel. Both kinds counter-rotate their content so only
 * the surrounding shape appears to turn.
 */
function HeroSlide({
  slide,
  edge,
  inner,
  counter,
  showIcon = true,
}: {
  slide: M3HeroSlide;
  edge: number;
  inner: number;
  /** The shape's live angle, negated: keeps the photo or icon upright. */
  counter: number;
  /** False when the carousel draws the icon itself, above the turning shape. */
  showIcon?: boolean;
}) {
  const palette = usePalette();
  const upright = rotate(counter);

  // The logo turns as a whole with the carousel: it *is* the shape.
  if (slide.logo) {
    return (
      <Image
        modifiers={[size(edge, edge)]}
        source={
          resolvedScheme() === "dark"
            ? require("@/assets/images/logo-mark.png")
            : require("@/assets/images/logo-mark-light.png")
        }
        contentScale="fit"
        contentDescription="NEXIQ"
      />
    );
  }

  if (slide.image) {
    return (
      <Box
        modifiers={[size(edge, edge), clip(HERO_SHAPES[slide.shape])]}
        contentAlignment="center"
      >
        {/* Oversized so the turning clip never bites into empty space. */}
        <Image
          modifiers={[size(inner, inner), upright]}
          source={slide.image}
          contentScale="crop"
          contentDescription={null}
        />
      </Box>
    );
  }

  return (
    <Box
      modifiers={[
        size(edge, edge),
        clip(HERO_SHAPES[slide.shape]),
        background(palette.primaryContainer),
      ]}
      contentAlignment="center"
    >
      {slide.icon && showIcon ? (
        <Box modifiers={[upright]} contentAlignment="center">
          <Icon
            source={slide.icon}
            size={Math.round(edge * 0.4)}
            tint={palette.onPrimaryContainer}
          />
        </Box>
      ) : null}
    </Box>
  );
}

export function M3HeroCarousel({
  slides,
  current,
  size: edge = 290,
}: M3HeroCarouselProps) {
  const palette = usePalette();
  // Turns only ever increase, so the shape always spins forwards — deriving the
  // angle from `current` would unwind on the wrap back to the first slide.
  const [turns, setTurns] = useState(0);
  const shown = useRef(current);
  const [previous, setPrevious] = useState(current);

  useEffect(() => {
    if (shown.current === current) return;
    setPrevious(shown.current);
    shown.current = current;
    setTurns((count) => count + 1);
  }, [current]);

  // The turn is the transition: the shape spins a full circle and the next
  // slide takes over halfway round.
  //
  // It's driven from JS and drawn by *remounting* the shape at each angle.
  // In this @expo/ui build a rotation set when a view mounts is applied, but
  // changing it on a mounted view never reaches the screen (and an
  // `animated()` rotation snaps), so a steadily updated angle stayed still.
  const { angle, progress, frame } = useSpin(turns * 360, SPIN_MS);
  const spinning = progress < 1;
  const slideIndex = spinning && progress < 0.5 ? previous : current;
  const slide = slides[slideIndex];
  const hasLogo = slides.some((item) => item.logo);

  // Two layers take turns: each frame remounts one of them at the new angle
  // while the other still shows the last one. A remounted photo is blank until
  // it has loaded, so with a single layer every frame flashed empty; with two,
  // the newer frame covers the older one only once it has drawn.
  const layers = useRef({ a: angle, b: angle });
  if (frame % 2 === 0) layers.current.a = angle;
  else layers.current.b = angle;
  const order: ("a" | "b")[] = frame % 2 === 0 ? ["b", "a"] : ["a", "b"];

  // The photo is oversized so the corners stay covered as the clip turns
  // underneath it; without this the shape would bite into empty space at 45°.
  const inner = Math.round(edge * Math.SQRT2);

  return (
    <Row
      modifiers={[fillMaxWidth(), padding(0, 4, 0, 16)]}
      horizontalArrangement="center"
    >
      <Box modifiers={[size(edge, edge)]} contentAlignment="center">
        {/* The turning layers get a container of their own. Layers mounted
            during a turn are drawn above their siblings whatever their order,
            so anything beside them here (the icon) would be covered. */}
        <Box modifiers={[size(edge, edge)]} contentAlignment="center">
          {slide.logo || slide.image
            ? null
            : order.map((layer) => {
                const turn = layers.current[layer] % 360;
                return (
                  <Box
                    key={`${layer}-${slideIndex}-${Math.round(layers.current[layer] * 10)}`}
                    modifiers={[size(edge, edge), rotate(turn)]}
                    contentAlignment="center"
                  >
                    <HeroSlide
                      slide={slide}
                      edge={edge}
                      inner={inner}
                      counter={-turn}
                      showIcon={false}
                    />
                  </Box>
                );
              })}
        </Box>
        {/* Photos don't turn either. A remounted photo is blank until it has
            loaded, and remounting every frame meant it never did, so the
            whole turn showed empty. Each photo stays mounted in its shape and
            changes with the native enter/exit transition. */}
        {slides.map((item, index) =>
          item.image ? (
            <AnimatedVisibility
              key={`photo-${index}`}
              // With its caption, not at the turn's halfway point: photos don't turn.
              visible={index === current}
              enterTransition={EnterTransition.fadeIn().plus(
                EnterTransition.scaleIn({ initialScale: 0.85 }),
              )}
              exitTransition={ExitTransition.fadeOut().plus(
                ExitTransition.scaleOut({ targetScale: 0.85 }),
              )}
            >
              <HeroSlide slide={item} edge={edge} inner={inner} counter={0} />
            </AnimatedVisibility>
          ) : null,
        )}
        {/* The logo doesn't turn: it's a bitmap, and re-created on every
            frame it flashed. It comes and goes with Compose's own enter/exit
            transition instead, which runs natively, while the shapes turn. */}
        {hasLogo ? (
          <AnimatedVisibility
            visible={!!slide.logo}
            enterTransition={EnterTransition.fadeIn().plus(
              EnterTransition.scaleIn({ initialScale: 0.7 }),
            )}
            exitTransition={ExitTransition.fadeOut().plus(
              ExitTransition.scaleOut({ targetScale: 0.7 }),
            )}
          >
            <Image
              modifiers={[size(edge, edge)]}
              source={
                resolvedScheme() === "dark"
                  ? require("@/assets/images/logo-mark.png")
                  : require("@/assets/images/logo-mark-light.png")
              }
              contentScale="fit"
              contentDescription="NEXIQ"
            />
          </AnimatedVisibility>
        ) : null}
        {/* The icon stays upright anyway, so it sits above the turning shape
            and mounts once per slide instead of once per frame. */}
        {slide.icon ? (
          <Box key={`icon-${slideIndex}`} contentAlignment="center">
            <Icon
              source={slide.icon}
              size={Math.round(edge * 0.4)}
              tint={palette.onPrimaryContainer}
            />
          </Box>
        ) : null}
      </Box>
    </Row>
  );
}

/** At this many options a search field earns its place. */
const PICKER_SEARCH_MIN = 8;

/**
 * Paces how often the filtered list is rebuilt. The field keeps its own text
 * natively, so typing stays smooth whatever this is — it only limits how often
 * the JS mirror re-renders the list, which on a big media library is the
 * expensive half.
 */
const PICKER_SEARCH_DEBOUNCE_MS = 120;

const EXPAND_MORE = require("@/assets/icons/expand_more.xml");
const CHECK = require("@/assets/icons/check.xml");

/**
 * The row that opens an {@link M3Picker}: what is being chosen, what is chosen
 * now, and a chevron saying it opens something.
 */
export function M3PickerRow({
  label,
  value,
  placeholder,
  onPress,
  disabled,
  index = 0,
  count = 1,
}: M3PickerRowProps) {
  const palette = usePalette();
  return (
    <M3Row
      index={index}
      count={count}
      title={label}
      meta={value ?? placeholder}
      onPress={disabled ? undefined : withHaptic(onPress)}
      trailing={
        disabled ? undefined : (
          <Icon
            source={EXPAND_MORE}
            size={24}
            tint={palette.onSurfaceVariant}
          />
        )
      }
    />
  );
}

/**
 * A bottom sheet for choosing one of a list that can grow without limit.
 *
 * Pass it to {@link M3Screen}'s `sheet` slot, never inline beside the row that
 * opens it — see that prop for why.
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
  const palette = usePalette();
  const sheet = useRef<ModalBottomSheetRef>(null);
  const closing = useRef(false);
  const insets = useSafeAreaInsets();
  const [query, setQuery] = useState("");
  const debounce = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const live = useRef(true);

  useEffect(() => {
    live.current = true;
    return () => {
      live.current = false;
      if (debounce.current) clearTimeout(debounce.current);
    };
  }, []);

  // Everything below unmounts while hidden, so the search field comes back
  // empty on its own; this just keeps the filter in step with it.
  useEffect(() => {
    if (!visible) setQuery("");
    else closing.current = false;
  }, [visible]);

  if (!visible) return null;

  const showSearch = searchable ?? options.length >= PICKER_SEARCH_MIN;
  const needle = query.trim().toLowerCase();
  const shown = needle
    ? options.filter((option) =>
        `${option.label} ${option.meta ?? ""}`.toLowerCase().includes(needle),
      )
    : options;

  function dismiss() {
    if (closing.current) return;
    closing.current = true;
    const host = sheet.current;
    if (!host) {
      onDismiss();
      return;
    }
    void host
      .hide()
      .catch(() => {
        // Already gone — the dismissal below is still the right ending.
      })
      .finally(() => {
        if (live.current) onDismiss();
      });
  }

  function choose(id: string | null) {
    // Reported before the sheet animates away: `hide()` resolves a beat later,
    // and a screen that navigates in that window would drop the selection.
    onChange(id);
    dismiss();
  }

  return (
    <ModalBottomSheet
      ref={sheet}
      onDismissRequest={dismiss}
      containerColor={palette.surfaceContainerLow}
      contentColor={palette.onSurface}
      // A plain handle (SheetHandle): Material's ripple came out square.
      showDragHandle={false}
    >
      <SheetHandle />
      <Column
        modifiers={[fillMaxWidth(), padding(16, 0, 16, 24 + insets.bottom), imePadding()]}
        verticalArrangement={{ spacedBy: 8 }}
      >
        <Text style={typeScale.titleLarge} color={palette.onSurface}>
          {title}
        </Text>

        {showSearch ? (
          <M3Field
            label="Search"
            onChangeText={(next) => {
              if (debounce.current) clearTimeout(debounce.current);
              debounce.current = setTimeout(
                () => setQuery(next),
                PICKER_SEARCH_DEBOUNCE_MS,
              );
            }}
          />
        ) : null}

        {shown.length === 0 ? (
          <M3Empty
            title={needle ? "No matches" : emptyTitle}
            body={
              needle ? `Nothing here matches “${query.trim()}”.` : emptyBody
            }
            icon={icon}
          />
        ) : (
          // A plain scrolling Column, not a LazyColumn: filtering changes the
          // child count on every keystroke, and a lazy list rebuilds the
          // composition of everything below the change each time.
          <Column
            modifiers={[fillMaxWidth(), verticalScroll()]}
            verticalArrangement={{ spacedBy: 2 }}
          >
            {shown.map((option, index) => (
              <M3Row
                // Keyed by position: an option's id may be `null`, and a real
                // id could collide with any sentinel we invented.
                key={index}
                index={index}
                count={shown.length}
                title={option.label}
                meta={option.meta}
                leadingIcon={option.icon}
                onPress={() => choose(option.id)}
                trailing={
                  option.id === value ? (
                    <Icon source={CHECK} size={24} tint={palette.primary} />
                  ) : undefined
                }
              />
            ))}
          </Column>
        )}
      </Column>
    </ModalBottomSheet>
  );
}

// Public types, so screens import everything from the kit entry.
export type { M3HeroShape, M3HeroSlide } from "./types";

/** How long the collapsed loader stays up, so the morph is actually seen. */
const SUBMIT_HOLD_MS = 1200;
const SUBMIT_HEIGHT = 56;

/**
 * A submit action that collapses into a circular Material 3 loading indicator
 * while its work runs, then expands back. The button owns the timing so the
 * morph cannot flash past on a fast response, and any failure simply lets it
 * expand again.
 */
export function M3SubmitButton({
  title,
  onPress,
  disabled,
}: M3SubmitButtonProps) {
  const palette = usePalette();
  const [busy, setBusy] = useState(false);

  async function run() {
    if (busy || disabled) return;
    haptic();
    setBusy(true);
    const startedAt = Date.now();
    try {
      await onPress();
      haptics.success();
    } catch (err) {
      haptics.failure();
      throw err;
    } finally {
      const elapsed = Date.now() - startedAt;
      if (elapsed < SUBMIT_HOLD_MS) {
        await new Promise((resolve) =>
          setTimeout(resolve, SUBMIT_HOLD_MS - elapsed),
        );
      }
      setBusy(false);
    }
  }

  return (
    <Row
      modifiers={[fillMaxWidth(), padding(0, 16, 0, 0)]}
      horizontalArrangement="center"
    >
      <Box
        modifiers={[
          // Placed before the size modifiers so it observes them changing:
          // full width collapses to a circle, since the pill clip is already
          // fully rounded.
          animateContentSize(),
          busy ? width(SUBMIT_HEIGHT) : fillMaxWidth(),
          height(SUBMIT_HEIGHT),
          clip(Shapes.RoundedCorner(corner.full)),
          background(disabled ? palette.surfaceContainerHigh : palette.primary),
          ...(busy || disabled ? [] : [clickable(() => { haptics.tap(); void run(); })]),
        ]}
        contentAlignment="center"
      >
        {busy ? (
          <LoadingIndicator color={palette.onPrimary} />
        ) : (
          <Text
            style={typeScale.labelLarge}
            color={disabled ? palette.onSurfaceVariant : palette.onPrimary}
          >
            {title}
          </Text>
        )}
      </Box>
    </Row>
  );
}

/**
 * Material 3 extended floating action button — the screen's primary action,
 * kept in reach instead of parked at the end of the content.
 */
export function M3Fab({
  label,
  icon,
  onPress,
  expanded = true,
  tone = "primary",
}: M3FabProps) {
  const palette = usePalette();
  const container =
    tone === "error" ? palette.errorContainer : palette.primaryContainer;
  const content =
    tone === "error" ? palette.onErrorContainer : palette.onPrimaryContainer;

  return (
    <ExtendedFloatingActionButton
      expanded={expanded}
      onClick={withHaptic(onPress)}
      containerColor={container}
    >
      <ExtendedFloatingActionButton.Icon>
        <Icon source={icon} size={24} tint={content} />
      </ExtendedFloatingActionButton.Icon>
      <ExtendedFloatingActionButton.Text>
        <Text style={typeScale.labelLarge} color={content}>
          {label}
        </Text>
      </ExtendedFloatingActionButton.Text>
    </ExtendedFloatingActionButton>
  );
}

const CLOSE_ICON = require("@/assets/icons/close.xml");

/**
 * A FAB that opens into its related actions. The trigger collapses to an icon
 * and turns into a close affordance while open, so one control covers both
 * states rather than two FABs competing.
 */
export function M3FabMenu({ label, icon, actions }: M3FabMenuProps) {
  const palette = usePalette();
  const [open, setOpen] = useState(false);

  return (
    <Column horizontalAlignment="end" verticalArrangement={{ spacedBy: 12 }}>
      <AnimatedVisibility
        visible={open}
        enterTransition={EnterTransition.fadeIn().plus(
          EnterTransition.scaleIn({ initialScale: 0.8 }),
        )}
        exitTransition={ExitTransition.fadeOut().plus(
          ExitTransition.scaleOut({ targetScale: 0.8 }),
        )}
      >
        <Column
          horizontalAlignment="end"
          verticalArrangement={{ spacedBy: 12 }}
        >
          {actions.map((action) => (
            <Row
              key={action.label}
              modifiers={[
                clip(Shapes.RoundedCorner(corner.full)),
                background(palette.surfaceContainerHigh),
                clickable(() => {
                  haptics.tap();
                  setOpen(false);
                  action.onPress();
                }),
                padding(20, 14, 20, 14),
              ]}
              verticalAlignment="center"
              horizontalArrangement={{ spacedBy: 12 }}
            >
              <Icon source={action.icon} size={22} tint={palette.onSurface} />
              <Text style={typeScale.labelLarge} color={palette.onSurface}>
                {action.label}
              </Text>
            </Row>
          ))}
        </Column>
      </AnimatedVisibility>

      <ExtendedFloatingActionButton
        expanded={!open}
        onClick={() => { haptics.tap(); setOpen((current) => !current); }}
        containerColor={palette.primaryContainer}
      >
        <ExtendedFloatingActionButton.Icon>
          <Icon
            source={open ? CLOSE_ICON : icon}
            size={24}
            tint={palette.onPrimaryContainer}
          />
        </ExtendedFloatingActionButton.Icon>
        <ExtendedFloatingActionButton.Text>
          <Text style={typeScale.labelLarge} color={palette.onPrimaryContainer}>
            {label}
          </Text>
        </ExtendedFloatingActionButton.Text>
      </ExtendedFloatingActionButton>
    </Column>
  );
}

/** How long one drift between waypoints takes. */
const GLOW_DRIFT_MS = 9000;

/**
 * Each blob is a small circle centred in a much larger blurred layer.
 *
 * `Modifier.blur` clamps its result to the layer's rectangular bounds, so a
 * circle that fills its layer gets its halo sliced off at the corners and reads
 * as a hard-edged box. Leaving `blur * 2` of empty space around the circle keeps
 * the falloff inside the bounds, which is what makes it look like light.
 *
 * Offsets are in dp from the top-left; several sit partly off-screen so the
 * colour bleeds in from the edges.
 */
const GLOW_BLOBS = [
  {
    core: 240,
    blur: 80,
    alpha: 0.24,
    role: "primary",
    path: [
      [-140, -130],
      [70, -30],
      [-80, 90],
    ],
  },
  {
    core: 200,
    blur: 70,
    alpha: 0.2,
    role: "tertiary",
    path: [
      [150, 240],
      [0, 110],
      [190, 370],
    ],
  },
  {
    core: 190,
    blur: 65,
    alpha: 0.18,
    role: "secondary",
    path: [
      [-120, 500],
      [100, 630],
      [-40, 460],
    ],
  },
] as const;

/**
 * The launch screen's arrangement: the same three roles gathered around the
 * centre, so the glow sits on the mark and carries on from the one baked into
 * the splash icon. Offsets are from the centre, and the drift is deliberately
 * short — this should breathe, not wander, over the second or so it is up.
 */
/**
 * Sign-in's arrangement: gathered in the lower half, behind the caption and
 * fields, from the bottom-centre of a full-screen area. Fixed per screen, so
 * the blobs never shift when the keyboard resizes what's around them.
 */
const GLOW_LOGIN_BLOBS = [
  { core: 220, blur: 76, alpha: 0.32, role: "primary", path: [[-90, -330], [-60, -360], [-110, -310]] },
  { core: 196, blur: 68, alpha: 0.28, role: "tertiary", path: [[100, -250], [80, -280], [120, -230]] },
  { core: 180, blur: 62, alpha: 0.24, role: "secondary", path: [[-20, -150], [-40, -170], [0, -130]] },
] as const;

const GLOW_CENTRE_BLOBS = [
  {
    core: 210,
    blur: 72,
    alpha: 0.34,
    role: "primary",
    path: [
      [-64, -84],
      [-38, -112],
      [-88, -58],
    ],
  },
  {
    core: 186,
    blur: 64,
    alpha: 0.3,
    role: "tertiary",
    path: [
      [84, 62],
      [56, 92],
      [104, 38],
    ],
  },
  {
    core: 172,
    blur: 58,
    alpha: 0.26,
    role: "secondary",
    path: [
      [-28, 104],
      [-56, 128],
      [-4, 84],
    ],
  },
] as const;

/**
 * Ambient background glow. Pass to {@link M3Screen}'s `backdrop`.
 *
 * Targets are set from JS and animated natively, so the drift costs one state
 * update every {@link GLOW_DRIFT_MS} rather than running on the JS thread.
 */
export function M3Glow({ intensity = 1, placement = "screen" }: M3GlowProps) {
  const palette = usePalette();
  const [step, setStep] = useState(0);
  const centred = placement === "centre";
  const login = placement === "login";
  const blobs = login ? GLOW_LOGIN_BLOBS : centred ? GLOW_CENTRE_BLOBS : GLOW_BLOBS;

  useEffect(() => {
    const timer = setInterval(
      () => setStep((current) => current + 1),
      GLOW_DRIFT_MS,
    );
    return () => clearInterval(timer);
  }, []);

  const tone = {
    primary: palette.primary,
    secondary: palette.secondary,
    tertiary: palette.tertiary,
  } as const;

  return (
    <Box modifiers={[fillMaxSize()]}>
      {blobs.map((blob, index) => {
        const [x0, y0] = blob.path[index % blob.path.length];
        const [x, y] = blob.path[(step + index) % blob.path.length];
        const field = blob.core + blob.blur * 2;
        return (
          <Box
            key={index}
            modifiers={[
              ...(centred ? [align("center")] : login ? [align("bottomCenter")] : []),
              // Placed with `offset` and faded with `alpha`, not through
              // `graphicsLayer`: its alpha and translation don't take effect in
              // this @expo/ui build, which left the blobs opaque and piled in the
              // top-left corner. The layer only adds the drift on top.
              offset(x0, y0),
              size(field, field),
              alpha(blob.alpha * intensity),
              graphicsLayer({
                translationX: animated(
                  x - x0,
                  tween({ durationMillis: GLOW_DRIFT_MS, easing: "ease" }),
                ),
                translationY: animated(
                  y - y0,
                  tween({ durationMillis: GLOW_DRIFT_MS, easing: "ease" }),
                ),
              }),
              blur(blob.blur),
            ]}
            contentAlignment="center"
          >
            <Box
              modifiers={[
                size(blob.core, blob.core),
                clip(Shapes.Circle),
                background(tone[blob.role]),
              ]}
            />
          </Box>
        );
      })}
    </Box>
  );
}

/**
 * The app's own launch screen, shown while the session resolves.
 *
 * Android's system splash is a platform window — icon on a colour, nothing
 * animated. This picks up where it hands over, with the same mark (no glow,
 * as on the splash) on the same ground, in the same appearance.
 */
export function M3Launch() {
  const palette = usePalette();
  const mark =
    resolvedScheme() === "dark"
      ? require("@/assets/images/splash-icon.png")
      : require("@/assets/images/splash-icon-light.png");
  return (
    <Host
      style={{ flex: 1 }}
      colorScheme={palette.scheme}
      useViewportSizeMeasurement
    >
      <Box
        modifiers={[fillMaxSize(), background(palette.background)]}
        contentAlignment="center"
      >
        <Column
          horizontalAlignment="center"
          verticalArrangement={{ spacedBy: 28 }}
        >
          <Image
            modifiers={[size(120, 120)]}
            source={mark}
            contentScale="fit"
            contentDescription={null}
          />
          <LoadingIndicator color={palette.primary} />
        </Column>
      </Box>
    </Host>
  );
}

/** Native single-choice navigation within a collection. */
export function M3Segmented({ options, value, onChange }: import("./types").M3SegmentedProps) {
  const palette = usePalette();
  return <SingleChoiceSegmentedButtonRow modifiers={[fillMaxWidth(), padding(0, 0, 0, 8)]}>
    {options.map(option => <SegmentedButton key={option.id} selected={value === option.id} onClick={() => { if (value !== option.id) { haptic("selection"); onChange(option.id); } }} colors={{ activeContainerColor: palette.secondaryContainer, activeContentColor: palette.onSecondaryContainer, inactiveContainerColor: palette.surfaceContainerLow, inactiveContentColor: palette.onSurfaceVariant }}>
      <SegmentedButton.Label><Text>{option.label}</Text></SegmentedButton.Label>
    </SegmentedButton>)}
  </SingleChoiceSegmentedButtonRow>;
}
