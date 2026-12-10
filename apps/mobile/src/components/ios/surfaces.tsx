import { useAccessibilityPreferences } from "@/lib/use-accessibility-preferences";
import { createContext, useContext, useCallback, useEffect, useState, type ReactElement, type ReactNode } from "react";
import { AppState, Image as RNImage, StyleSheet, useWindowDimensions, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Stack, useFocusEffect } from "expo-router";
import {
  Background,
  Button,
  Circle,
  RoundedRectangle,
  HStack,
  Host,
  Image,
  RNHostView,
  ScrollView,
  Spacer,
  Text,
  VStack,
  ZStack,
} from "@expo/ui/swift-ui";
import {
  background,
  buttonStyle,
  clipShape,
  font,
  foregroundStyle,
  frame,
  animation,
  Animation,
  blur,
  contentShape,
  offset,
  contentTransition,
  glassEffect,
  listRowBackground,
  padding,
  shapes,
  tint,
} from "@expo/ui/swift-ui/modifiers";
import type { SFSymbol } from "sf-symbols-typescript";
import { usePalette } from "@/theme/use-palette";
import type { M3SnackbarRequest } from "../m3/types";
import { ScrollEdgeLink } from "../../../modules/nexiq-scroll-edge";
import { FILL, GlassToast } from "./shared";

/**
 * The card language of NEXIQ on iOS: adaptive plates with continuous
 * corners on the branded color wash, Liquid Glass for headline summaries, big
 * figures with small units, and round icon bubbles — laid out in a plain
 * scroll view under the native large-title bar rather than in a grouped list.
 *
 * Everything here is SwiftUI, and the chrome around it stays the system's: the
 * navigation bar, toolbar items and menus, pull-to-refresh, alerts.
 */

/** The corner every card shares; continuous, as system shapes are. */
export const CARD_RADIUS = 24;
const CardTone = createContext<"surface" | "hero">("surface");
const cardShape = shapes.roundedRectangle({ cornerRadius: CARD_RADIUS, roundedCornerStyle: "continuous" });

/**
 * Colours are read when called, never captured at import: the palette changes
 * with the appearance, and a frozen colour leaves a card on the old one.
 */
function ink(tone: "surface" | "hero", palette: ReturnType<typeof usePalette>) {
  return tone === "hero"
    ? { fill: palette.inverseSurface, text: palette.inverseOnSurface }
    : { fill: palette.surfaceContainer, text: palette.onSurface };
}

function pageOptions(title: string, search?: CardPageProps["search"]) {
  return {
    title,
    headerLargeTitleEnabled: true as const,
    ...(search
      ? {
          headerSearchBarOptions: {
            placeholder: search.placeholder,
            hideWhenScrolling: false,
            autoCapitalize: "none" as const,
            onChangeText: (value: string | { nativeEvent?: { text?: string } }) => {
              search.onChangeText(typeof value === "string" ? value : (value.nativeEvent?.text ?? ""));
            },
          },
        }
      : {}),
  };
}

// ── Page ───────────────────────────────────────────────────

export interface CardPageProps {
  /** Large title in the native navigation bar. */
  title: string;
  /** The bar's small line under the title (iOS 26+). */
  subtitle?: string;
  children: ReactNode;
  /** `Stack.Toolbar` items for the bar. */
  toolbar?: ReactNode;
  refreshing?: boolean;
  onRefresh?: () => void;
  snackbar?: M3SnackbarRequest;
  /**
   * Legacy compatibility; pages share the branded ColorWash.
   */
  glow?: boolean;
  /** A sheet (`M3Picker`), which needs a place outside the page's SwiftUI tree. */
  sheet?: ReactNode;
  /** Alerts and prompts. They render nothing until shown. */
  dialog?: ReactNode;
  /** The system search field in the navigation bar. */
  search?: { placeholder: string; onChangeText: (text: string) => void };
}

/**
 * A card screen: native large title, a SwiftUI scroll view of cards with the
 * pull-to-refresh (its spinner stays in the bar while it loads), and the kit's
 * glass toast for transient errors.
 */
export function CardPage({
  title,
  subtitle,
  children,
  toolbar,
  refreshing,
  onRefresh,
  snackbar,
  sheet,
  dialog,
  search,
}: CardPageProps) {
  const palette = usePalette();
  const insets = useSafeAreaInsets();
  return (
    <View style={[styles.fill, { backgroundColor: palette.background }]}>
      <Stack.Screen options={pageOptions(title, search)} />
      {toolbar}
      {/* Pull-to-refresh comes from the module; SwiftUI's can't show here. */}
      <ScrollEdgeLink subtitle={subtitle} refreshing={refreshing} onRefresh={onRefresh} />
      <Host style={styles.wash} colorScheme={palette.scheme} pointerEvents="none">
        <ColorWash />
      </Host>
      <Host style={styles.fill} colorScheme={palette.scheme}>
        <ZStack alignment="top">
          <ScrollView modifiers={[tint(palette.primary)]}>
            <VStack spacing={14} alignment="leading" modifiers={[padding({ horizontal: 16, top: 4, bottom: 32 })]}>
              {children}
            </VStack>
          </ScrollView>
        </ZStack>
      </Host>
      {sheet}
      {dialog}
      <GlassToast request={snackbar} bottom={insets.bottom + 12} />
    </View>
  );
}

/** The NEXIQ mark beside “NEXIQ OS”. Dark mode uses the light tile, and the reverse. */
export function OsMark({ size = 48 }: { size?: number }) {
  const palette = usePalette();
  return (
    <RNHostView matchContents>
      <RNImage
        accessibilityLabel="NEXIQ"
        source={palette.scheme === "dark" ? require("@/assets/images/logo-mark.png") : require("@/assets/images/logo-mark-light.png")}
        style={{ width: size, height: size }}
        resizeMode="contain"
      />
    </RNHostView>
  );
}

/** A restrained brand tint for Liquid Glass summaries. */
export function headlineTint(primary: string): string {
  return withAlpha(primary, 0.07);
}

/** A palette colour (`#rrggbb` or `#rrggbbaa`) at the given opacity, 0–1. */
export function withAlpha(color: string, alpha: number): string {
  const channel = Math.round(Math.min(1, Math.max(0, alpha)) * 255)
    .toString(16)
    .padStart(2, "0");
  return `${color.slice(0, 7)}${channel}`;
}

/**
 * One fill for every row in a grouped section, so the section stays a single
 * plate. A glass effect on each row draws a separate slab and breaks the group.
 */
export function useGroupedSurface() {
  const palette = usePalette();
  const { reducedTransparency } = useAccessibilityPreferences();
  return reducedTransparency ? palette.surfaceContainer : withAlpha(palette.surfaceContainer, 0.62);
}

export function glassListRow(fill: string) {
  return [listRowBackground(fill)];
}

/**
 * Wide, faint fields. They are blurred hard enough that the disc never
 * reads as a shape, and they drift far enough apart to cover the page.
 */
const WASH = [
  { color: "#ff9f0a73", size: 520, x: [-30, 70], y: [-60, 40] },
  { color: "#5e5ce66b", size: 560, x: [90, -70], y: [160, 300] },
  { color: "#ff375f61", size: 500, x: [-80, 40], y: [380, 520] },
  { color: "#64d2ff66", size: 540, x: [20, -90], y: [620, 460] },
] as const;

const WASH_TURN = Animation.easeInOut({ duration: 18 });

/**
 * A blurred wash of colour behind a page. Reduce Motion holds it still.
 * Reduce Transparency drops it for the solid page colour.
 */
export function ColorWash() {
  const palette = usePalette();
  const { width, height } = useWindowDimensions();
  const { reducedMotion, reducedTransparency } = useAccessibilityPreferences();
  const [focused, setFocused] = useState(false);
  useFocusEffect(useCallback(() => {
    setFocused(true);
    return () => setFocused(false);
  }, []));
  const [active, setActive] = useState(AppState.currentState === "active");
  useEffect(() => {
    const subscription = AppState.addEventListener("change", state => setActive(state === "active"));
    return () => subscription.remove();
  }, []);
  const moving = focused && active && !reducedMotion && !reducedTransparency;
  const [phase, setPhase] = useState<0 | 1>(0);
  useEffect(() => {
    if (!moving) return;
    const id = setInterval(() => setPhase((n) => (n === 0 ? 1 : 0)), 20000);
    return () => clearInterval(id);
  }, [moving]);
  const ground = (
    <RoundedRectangle cornerRadius={0} modifiers={[foregroundStyle(palette.background), frame({ width, height })]} />
  );
  if (reducedTransparency) return ground;
  return (
    <ZStack>
      {ground}
      {WASH.map((spot) => (
        <Circle
          key={spot.color}
          modifiers={[
            foregroundStyle(spot.color),
            frame({ width: spot.size, height: spot.size }),
            blur(70),
            offset({ x: spot.x[phase], y: spot.y[phase] }),
            animation(moving ? WASH_TURN : Animation.easeInOut({ duration: 0 }), phase),
          ]}
        />
      ))}
      <RoundedRectangle
        cornerRadius={0}
        modifiers={[
          frame({ width, height }),
          foregroundStyle("#ffffff01"),
          background({ type: "material", material: "thin" }),
        ]}
      />
    </ZStack>
  );
}

// ── Cards ──────────────────────────────────────────────────

export interface CardProps {
  children: ReactNode;
  /** SwiftUI content behind the card, inside its glass (the fleet's signal). */
  backdrop?: ReactNode;
  /** A React Native layer behind the card, seen through its glass (the fleet's starlight). */
  hostedBackdrop?: ReactElement;
  /**
   * Everyday cards are a frosted plate of the theme colour.
   * `glass` is Liquid Glass, used only for the Fleet and device headline cards.
   * `hero` is the dark headline. Reduce Transparency makes a frosted card opaque.
   */
  tone?: "surface" | "hero" | "glass";
  /** A glass card's tint, e.g. the accent for the headline card. */
  glassTint?: string;
  onPress?: () => void;
  spacing?: number;
  /** The card's padding. */
  inset?: number;
}

export function Card({ children, backdrop, hostedBackdrop, tone = "surface", glassTint, onPress, spacing = 10, inset = 18 }: CardProps) {
  const palette = usePalette();
  const colors = ink(tone === "glass" ? "surface" : tone, palette);
  const { reducedTransparency } = useAccessibilityPreferences();
  const fill = tone === "surface" && !reducedTransparency ? withAlpha(colors.fill, 0.62) : colors.fill;
  const surface = tone === "glass" && !reducedTransparency
    ? glassEffect({ glass: { variant: "regular", interactive: !!onPress, ...(glassTint ? { tint: glassTint } : {}) }, shape: "roundedRectangle", cornerRadius: CARD_RADIUS })
    : background(fill, cardShape);
  const content = (
    <VStack
      alignment="leading"
      spacing={spacing}
      modifiers={[
        frame({ maxWidth: FILL, alignment: "leading" }),
        padding({ all: inset }),
        foregroundStyle(colors.text),
        ...(backdrop ? [] : [surface]),
        ...(onPress ? [frame({ minHeight: 44 }), contentShape(cardShape)] : []),
      ]}
    >
      {children}
    </VStack>
  );
  const layered = backdrop ? <Background modifiers={[surface, clipShape("roundedRectangle", CARD_RADIUS)]}>{content}<Background.Content><VStack modifiers={[foregroundStyle(colors.text)]}>{backdrop}</VStack></Background.Content></Background> : content;
  const body = hostedBackdrop ? (
    <ZStack modifiers={[frame({ maxWidth: FILL })]}>
      <RNHostView>{hostedBackdrop}</RNHostView>
      {layered}
    </ZStack>
  ) : layered;
  if (!onPress) return <CardTone.Provider value={tone === "hero" ? "hero" : "surface"}>{body}</CardTone.Provider>;
  // Plain, so the card keeps its own look and the system press dimming shows.
  return (
    <CardTone.Provider value={tone === "hero" ? "hero" : "surface"}><Button onPress={onPress} modifiers={[buttonStyle("plain"), contentShape(shapes.rectangle()), frame({ maxWidth: FILL, minHeight: 44 })]}>
      {body}
    </Button></CardTone.Provider>
  );
}

/** Two cards side by side, each taking half the width. */
export function CardPair({ children }: { children: ReactNode }) {
  const { width, fontScale } = useWindowDimensions();
  if (width < 360 || fontScale > 1.3) return <VStack spacing={12} modifiers={[frame({ maxWidth: FILL })]}>{children}</VStack>;
  return <HStack spacing={12} alignment="top" modifiers={[frame({ maxWidth: FILL })]}>{children}</HStack>;
}

// ── Pieces inside cards ────────────────────────────────────

/** A section heading between cards, with an optional count in a lighter weight. */
export function CardHeading({ title, count }: { title: string; count?: number }) {
  return (
    <HStack spacing={6} modifiers={[padding({ top: 10, leading: 4 })]}>
      <Text modifiers={[font({ textStyle: "title3", weight: "semibold" })]}>{title}</Text>
      {count != null ? (
        <Text modifiers={[font({ textStyle: "title3" }), foregroundStyle({ type: "hierarchical", style: "secondary" })]}>
          ({count})
        </Text>
      ) : null}
    </HStack>
  );
}

/** A figure set large, with its unit small beside it: `932 kWh`, `4 of 5`. */
export function BigValue({ value, unit, size = 44 }: { value: string; unit?: string; size?: number }) {
  const { reducedMotion } = useAccessibilityPreferences();
  const numeric = Number(value);
  return (
    <HStack spacing={4} alignment="firstTextBaseline">
      <Text modifiers={[font({ textStyle: size >= 44 ? "largeTitle" : "title", weight: "semibold", design: "rounded" }), contentTransition(reducedMotion ? "identity" : "numericText"), ...(!reducedMotion && Number.isFinite(numeric) ? [animation(Animation.spring({ duration: 0.35, bounce: 0 }), numeric)] : [])]}>{value}</Text>
      {unit ? (
        <Text modifiers={[font({ textStyle: "subheadline", weight: "medium" }), foregroundStyle({ type: "hierarchical", style: "secondary" })]}>
          {unit}
        </Text>
      ) : null}
    </HStack>
  );
}

/**
 * Quiet fills on the dark hero card are a veil of white rather than a palette
 * grey, which reads as light-on-light in the light appearance.
 */
const HERO_VEIL = "#ffffff1f";

/** A round icon: filled with the accent to call attention, quiet otherwise. */
export function IconBubble({
  systemName,
  emphasis = false,
  size = 44,
  tone = "surface",
}: {
  systemName: SFSymbol;
  emphasis?: boolean;
  size?: number;
  tone?: "surface" | "hero";
}) {
  const palette = usePalette();
  const quiet = tone === "hero" ? HERO_VEIL : palette.surfaceContainerHigh;
  return (
    <ZStack modifiers={[frame({ width: size, height: size })]}>
      <RoundedRectangle cornerRadius={size * 0.25} modifiers={[foregroundStyle(emphasis ? palette.primary : quiet)]} />
      <Image
        systemName={systemName}
        modifiers={[
          font({ size: size * 0.42, weight: "semibold" }),
          foregroundStyle(emphasis ? palette.onPrimary : tone === "hero" ? palette.inverseOnSurface : palette.onSurface),
        ]}
      />
    </ZStack>
  );
}

/** A small status capsule: `● Online`, `3%`. */
export function StatusPill({ label, color, tone = "surface" }: { label: string; color?: string; tone?: "surface" | "hero" }) {
  const palette = usePalette();
  const fill = tone === "hero" ? HERO_VEIL : palette.surfaceContainerHigh;
  return (
    <HStack
      spacing={6}
      modifiers={[
        padding({ horizontal: 10, vertical: 5 }),
        background(fill, shapes.capsule()),
      ]}
    >
      {color ? <Circle modifiers={[foregroundStyle(color), frame({ width: 7, height: 7 })]} /> : null}
      <Text modifiers={[font({ textStyle: "caption", weight: "semibold" })]}>{label}</Text>
    </HStack>
  );
}

/** Secondary text inside a card. */
export function CardCaption({ children }: { children: string }) {
  const palette = usePalette();
  const tone = useContext(CardTone);
  return (
    <Text modifiers={[font({ textStyle: "subheadline" }), foregroundStyle(tone === "hero" ? "#d1d1d6" : palette.onSurfaceVariant)]}>
      {children}
    </Text>
  );
}

/** Title inside a card. */
export function CardTitle({ children }: { children: string }) {
  return <Text modifiers={[font({ textStyle: "headline" })]}>{children}</Text>;
}

/** Pushes what follows to the card's trailing edge. */
export function CardRow({ children, interactive = false }: { children: ReactNode; interactive?: boolean }) {
  return (
    <HStack spacing={10} modifiers={[frame({ maxWidth: FILL, ...(interactive ? { minHeight: 44 } : {}) }), ...(interactive ? [contentShape(shapes.rectangle())] : [])]}>
      {children}
    </HStack>
  );
}

export { Spacer };

const styles = StyleSheet.create({
  fill: { flex: 1 },
  wash: { position: "absolute", top: 0, right: 0, bottom: 0, left: 0 },
});
