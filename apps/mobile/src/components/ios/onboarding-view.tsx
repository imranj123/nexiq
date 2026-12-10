import { useAccessibilityPreferences } from "@/lib/use-accessibility-preferences";
import { useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import Animated, {
  Easing,
  FadeIn,
  FadeInLeft,
  FadeOut,
  FadeOutLeft,
  SlideInRight,
  SlideOutRight,
} from "react-native-reanimated";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import {
  Button,
  Circle,
  HStack,
  Host,
  Image,
  RoundedRectangle,
  ScrollView,
  Spacer,
  Text,
  VStack,
  ZStack,
} from "@expo/ui/swift-ui";
import {
  Animation,
  animation,
  buttonStyle,
  contentTransition,
  controlSize,
  font,
  foregroundStyle,
  frame,
  multilineTextAlignment,
  padding,
  resizable,
  scrollDisabled,
  tint,
  useScrollGeometryChange,
} from "@expo/ui/swift-ui/modifiers";
import type { SFSymbol } from "sf-symbols-typescript";
import { usePalette } from "@/theme/use-palette";
import {
  ONBOARDING_STEPS,
  type OnboardingViewProps,
  type PermissionState,
} from "../onboarding-view-types";
import { ButtonSpinner, FILL } from "./shared";
import { Card, ColorWash } from "./surfaces";

/** Permission state keeps the system green, never the accent. */
const GRANTED = "#34c759";

const TURN = Animation.spring({ duration: 0.35, bounce: 0.1 });

/** The page push, timed like a UINavigationController transition. */
const PUSH_MS = 420;
const EASE = Easing.bezier(0.2, 0.9, 0.3, 1);
const PUSH_IN = SlideInRight.duration(PUSH_MS).easing(EASE);
const PUSH_OUT = FadeOutLeft.duration(PUSH_MS * 0.8).easing(EASE);
const POP_IN = FadeInLeft.duration(PUSH_MS).easing(EASE);
const POP_OUT = SlideOutRight.duration(PUSH_MS).easing(EASE);

/** Top of the page when the back button is showing: clear of its row. */
const BACK_CLEARANCE = 110;

/** The mark's canvas, in points; the mark itself is ~57% of it (~70pt). */
const MARK = 124;

type Feature = { symbol: SFSymbol; title: string; body: string };

const WELCOME: Feature[] = [
  {
    symbol: "tv.fill",
    title: "Every Screen at a Glance",
    body: "See which displays are online and what each one is playing.",
  },
  {
    symbol: "paperplane.fill",
    title: "Publish from Your Phone",
    body: "Send images, video and playlists to any screen in seconds.",
  },
  {
    symbol: "checkmark.seal.fill",
    title: "Review Before It Goes Live",
    body: "Approve your team's changes before a screen shows them.",
  },
];

const PAIRING: Feature[] = [
  {
    symbol: "1.circle.fill",
    title: "Power On the Player",
    body: "It shows a pairing code and starts a NEXIQ-XXXX network.",
  },
  {
    symbol: "2.circle.fill",
    title: "Join It to Your Wi-Fi",
    body: "Connect to that network, then choose your venue's Wi-Fi.",
  },
  {
    symbol: "3.circle.fill",
    title: "Enter the Pairing Code",
    body: "The screen joins your fleet and starts playing.",
  },
];

const PAGES = [
  {
    title: "Welcome to NEXIQ",
    subtitle: "Run every screen in your venue from one place.",
  },
  {
    title: "Photos and Camera",
    subtitle: "Used only when you choose to put something on a screen.",
  },
  {
    title: "Add Your First Screen",
    subtitle: "Three steps, once for each player.",
  },
];

/**
 * First run for iOS, in the welcome-screen idiom of Apple's own apps: the mark
 * or a symbol at the top, a large centred title, a short list of features each
 * led by an accent symbol, and one prominent action at the bottom with a quiet
 * way out beneath it. It follows the app's appearance.
 */
export function OnboardingView({
  step,
  onStepChange,
  photos,
  camera,
  asking,
  onRequestPermissions,
  onOpenSettings,
  onFinish,
}: OnboardingViewProps) {
  const palette = usePalette();
  const { reducedMotion } = useAccessibilityPreferences();
  const insets = useSafeAreaInsets();
  const answered = photos !== "unknown";
  const refused = photos === "denied" || camera === "denied";

  // A page's exit animation is read from its last render, so the direction is
  // set first and the step changes on the next render: the outgoing page has
  // already been told which way to leave.
  const [forward, setForward] = useState(true);
  const [pending, setPending] = useState<number | null>(null);
  useEffect(() => {
    if (pending === null) return;
    onStepChange(pending);
    setPending(null);
  }, [pending, onStepChange]);
  const go = (next: number) => {
    setForward(next > step);
    setPending(next);
  };

  const primary =
    step === 0
      ? { label: "Continue", onPress: () => go(1) }
      : step === 1
        ? answered
          ? { label: "Continue", onPress: () => go(2) }
          : { label: "Allow Access", onPress: onRequestPermissions }
        : { label: "Set Up a Screen", onPress: () => onFinish("setup") };
  const secondary =
    step === 0
      ? { label: "Skip Setup", onPress: () => onFinish("fleet") }
      : step === 1
        ? answered
          ? refused
            ? { label: "Open Settings", onPress: onOpenSettings }
            : undefined
          : { label: "Not Now", onPress: () => go(2) }
        : { label: "Set Up Later", onPress: () => onFinish("fleet") };

  return (
    <View style={[styles.screen, { backgroundColor: palette.background }]}>
      <Host style={styles.wash} colorScheme={palette.scheme} pointerEvents="none">
        <ColorWash />
      </Host>
      {/* A navigation push: forward, the new page slides in from the right
          while the old one drifts left and fades; back reverses it. The
          buttons, dots and back button stay put, so only the page moves. */}
      <View style={styles.pages}>
        <Animated.View
          key={step}
          style={StyleSheet.absoluteFill}
          entering={reducedMotion ? undefined : forward ? PUSH_IN : POP_IN}
          exiting={reducedMotion ? undefined : forward ? PUSH_OUT : POP_OUT}
        >
          {/* SwiftUI keeps this Host's content inside the safe area itself. */}
          <Host style={styles.fill} colorScheme={palette.scheme}>
            <Page step={step} photos={photos} camera={camera} />
          </Host>
        </Animated.View>
      </View>

      <View style={{ paddingBottom: insets.bottom + 8 }}>
        <Host matchContents={{ vertical: true }} colorScheme={palette.scheme}>
          <VStack spacing={14} modifiers={[padding({ horizontal: 24, top: 12 }), tint(palette.primary)]}>
            <PageDots current={step} />
            <Button
              onPress={primary.onPress}
              modifiers={[buttonStyle("borderedProminent"), controlSize("large"), frame({ maxWidth: FILL })]}
            >
              {asking && step === 1 ? (
                <ButtonSpinner />
              ) : (
                <Text
                  modifiers={[
                    font({ weight: "semibold" }),
                    frame({ maxWidth: FILL }),
                    contentTransition("opacity"),
                    ...(!reducedMotion ? [animation(TURN, step)] : []),
                  ]}
                >
                  {primary.label}
                </Text>
              )}
            </Button>
            {secondary ? (
              <Button onPress={secondary.onPress} modifiers={[buttonStyle("plain"), frame({ minHeight: 34 })]}>
                <Text
                  modifiers={[
                    font({ weight: "medium" }),
                    foregroundStyle(palette.primary),
                    contentTransition("opacity"),
                    ...(!reducedMotion ? [animation(TURN, step)] : []),
                  ]}
                >
                  {secondary.label}
                </Text>
              </Button>
            ) : (
              <Spacer modifiers={[frame({ height: 34 })]} />
            )}
          </VStack>
        </Host>
      </View>

      {/* Floats over the page rather than taking a strip of its own, and
          fades rather than sliding: it belongs to the flow, not a page. */}
      {step > 0 ? (
        <Animated.View
          entering={reducedMotion ? undefined : FadeIn.duration(250)}
          exiting={reducedMotion ? undefined : FadeOut.duration(200)}
          style={[styles.back, { top: insets.top + 4 }]}
        >
          <Host matchContents colorScheme={palette.scheme}>
            <Button onPress={() => go(step - 1)} modifiers={[buttonStyle("bordered"), controlSize("large")]}>
              <Image
                systemName="chevron.left"
                modifiers={[
                  font({ textStyle: "body", weight: "semibold" }),
                  foregroundStyle(palette.onSurface),
                  frame({ height: 22 }),
                ]}
              />
            </Button>
          </Host>
        </Animated.View>
      ) : null}
    </View>
  );
}

/** One page: its mark or symbol, title, subtitle and rows. */
function Page({ step, photos, camera }: { step: number; photos: PermissionState; camera: PermissionState }) {
  const palette = usePalette();
  const page = PAGES[step];
  // Scrolls only when the page is taller than the room above the buttons
  // (small phones, large text). Otherwise it stays put, so nothing slides
  // under the edges and gets cut off.
  const [fits, setFits] = useState(true);
  const measure = useScrollGeometryChange((geometry) => {
    const next = geometry.contentHeight <= geometry.containerHeight + 1;
    setFits((current) => (current === next ? current : next));
  });

  return (
    <ScrollView modifiers={[scrollDisabled(fits), tint(palette.primary), ...(measure ? [measure] : [])]}>
      <VStack
        spacing={32}
        modifiers={[frame({ maxWidth: FILL }), padding({ top: step > 0 ? BACK_CLEARANCE : 24, horizontal: 32, bottom: 16 })]}
      >
        <VStack spacing={14}>
          {step === 0 ? (
            <AppMark />
          ) : (
            <PageSymbol systemName={step === 1 ? "photo.on.rectangle.angled" : "tv.badge.wifi"} />
          )}
          <Text
            modifiers={[
              font({ textStyle: "largeTitle", weight: "bold" }),
              multilineTextAlignment("center"),
              frame({ maxWidth: FILL }),
            ]}
          >
            {page.title}
          </Text>
          <Text
            modifiers={[
              font({ textStyle: "body" }),
              multilineTextAlignment("center"),
              foregroundStyle({ type: "hierarchical", style: "secondary" }),
              frame({ maxWidth: FILL }),
            ]}
          >
            {page.subtitle}
          </Text>
        </VStack>

        <Card spacing={18} inset={16}>
          {step === 0 ? WELCOME.map((item) => <FeatureRow key={item.title} feature={item} />) : null}
          {step === 1 ? (
            <>
              <FeatureRow
                feature={{
                  symbol: "photo.on.rectangle",
                  title: "Photos and Video",
                  body: "Choose existing artwork to publish to a screen.",
                }}
                state={photos}
              />
              <FeatureRow
                feature={{ symbol: "camera.fill", title: "Camera", body: "Take a photo on the spot for a screen." }}
                state={camera}
              />
            </>
          ) : null}
          {step === 2 ? PAIRING.map((item) => <FeatureRow key={item.title} feature={item} />) : null}
        </Card>
      </VStack>
    </ScrollView>
  );
}

/**
 * The app mark: the launch screen's own `SplashScreenLogo` asset, so it matches
 * the launch screen exactly (no glow on iOS) and the asset catalog picks the
 * light or dark variant from the Host's colour scheme.
 */
function AppMark() {
  return (
    <Image
      assetName="SplashScreenLogo"
      modifiers={[resizable(), frame({ width: MARK, height: MARK })]}
    />
  );
}

/** A page's symbol on an accent tile, the size of an app icon. */
function PageSymbol({ systemName }: { systemName: SFSymbol }) {
  const palette = usePalette();
  return (
    <ZStack modifiers={[frame({ width: 84, height: 84 })]}>
      <RoundedRectangle
        cornerRadius={22}
        modifiers={[foregroundStyle(palette.primary)]}
      />
      <Image
        systemName={systemName}
        modifiers={[
          font({ size: 38, weight: "semibold" }),
          foregroundStyle(palette.onPrimary),
        ]}
      />
    </ZStack>
  );
}

function FeatureRow({
  feature,
  state,
}: {
  feature: Feature;
  state?: PermissionState;
}) {
  const palette = usePalette();
  return (
    <HStack
      spacing={18}
      alignment="top"
      modifiers={[frame({ maxWidth: FILL, alignment: "leading" })]}
    >
      <Image
        systemName={feature.symbol}
        modifiers={[
          font({ size: 30 }),
          foregroundStyle(palette.primary),
          frame({ width: 40 }),
        ]}
      />
      <VStack alignment="leading" spacing={3}>
        <HStack spacing={8}>
          <Text modifiers={[font({ textStyle: "headline" })]}>
            {feature.title}
          </Text>
          {state === "granted" ? (
            <Image
              systemName="checkmark.circle.fill"
              modifiers={[
                font({ textStyle: "subheadline" }),
                foregroundStyle(GRANTED),
              ]}
            />
          ) : null}
        </HStack>
        <Text
          modifiers={[
            font({ textStyle: "subheadline" }),
            foregroundStyle({ type: "hierarchical", style: "secondary" }),
          ]}
        >
          {state === "denied"
            ? `${feature.body} Not allowed — you can turn it on in Settings.`
            : feature.body}
        </Text>
      </VStack>
      <Spacer />
    </HStack>
  );
}

function PageDots({ current }: { current: number }) {
  const palette = usePalette();
  const { reducedMotion } = useAccessibilityPreferences();
  return (
    <HStack spacing={8}>
      {Array.from({ length: ONBOARDING_STEPS }, (_, index) => (
        <Circle
          key={index}
          modifiers={[
            frame({ width: 7, height: 7 }),
            foregroundStyle(
              index === current
                ? palette.primary
                : { type: "hierarchical", style: "quaternary" },
            ),
            ...(!reducedMotion ? [animation(TURN, current)] : []),
          ]}
        />
      ))}
    </HStack>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1 },
  fill: { flex: 1 },
  pages: { flex: 1, overflow: "hidden" },
  wash: { position: "absolute", top: 0, right: 0, bottom: 0, left: 0 },
  back: { position: "absolute", left: 16 },
});
