import type { ReactElement, ReactNode } from "react";
import { StyleSheet, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Stack } from "expo-router";
import {
  Button,
  Circle,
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
  blur,
  buttonStyle,
  font,
  foregroundStyle,
  frame,
  glassEffect,
  ignoreSafeArea,
  offset,
  opacity,
  padding,
  shapes,
  tint,
} from "@expo/ui/swift-ui/modifiers";
import type { SFSymbol } from "sf-symbols-typescript";
import { resolvedScheme } from "@/theme/appearance";
import { palette } from "@/theme/material";
import type { M3SnackbarRequest } from "../m3/types";
import { ScrollEdgeLink } from "../../../modules/nexiq-scroll-edge";
import { FILL, GlassToast } from "./shared";

/**
 * The card language of NEXIQ on iOS: soft warm cards with large continuous
 * corners on a warm ground, a dark hero card for the headline numbers, big
 * figures with small units, and round icon bubbles — laid out in a plain
 * scroll view under the native large-title bar rather than in a grouped list.
 *
 * Everything here is SwiftUI, and the chrome around it stays the system's: the
 * navigation bar, toolbar items and menus, pull-to-refresh, alerts.
 */

/** The corner every card shares; continuous, as system shapes are. */
export const CARD_RADIUS = 28;
const cardShape = shapes.roundedRectangle({ cornerRadius: CARD_RADIUS, roundedCornerStyle: "continuous" });

/**
 * Colours are read when called, never captured at import: the palette changes
 * with the appearance, and a frozen colour leaves a card on the old one.
 */
function ink(tone: "surface" | "hero") {
  return tone === "hero"
    ? { fill: palette.inverseSurface, text: palette.inverseOnSurface }
    : { fill: palette.surfaceContainer, text: palette.onSurface };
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
   * A soft accent glow behind the page, for pages of `glass` cards: Liquid
   * Glass refracts what's behind it, and over a flat ground it reads as grey.
   */
  glow?: boolean;
  /** A sheet (`M3Picker`), which needs a place outside the page's SwiftUI tree. */
  sheet?: ReactNode;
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
  glow,
  sheet,
}: CardPageProps) {
  const insets = useSafeAreaInsets();
  return (
    <View style={[styles.fill, { backgroundColor: palette.background }]}>
      <Stack.Screen options={{ title, headerLargeTitleEnabled: true }} />
      {toolbar}
      {/* Pull-to-refresh comes from the module; SwiftUI's can't show here. */}
      <ScrollEdgeLink subtitle={subtitle} refreshing={refreshing} onRefresh={onRefresh} />
      <Host style={styles.fill} colorScheme={resolvedScheme()}>
        <ZStack alignment="top">
          {glow ? <PageGlow /> : null}
          <ScrollView modifiers={[tint(palette.primary)]}>
            <VStack spacing={14} alignment="leading" modifiers={[padding({ horizontal: 16, top: 4, bottom: 32 })]}>
              {children}
            </VStack>
          </ScrollView>
        </ZStack>
      </Host>
      {sheet}
      <GlassToast request={snackbar} bottom={insets.bottom + 12} />
    </View>
  );
}

/**
 * Two blurred accent blooms at the top of the page, fixed while the cards
 * scroll over them, so the glass has colour to bend.
 */
function PageGlow() {
  // Tuned for the dark ground; on the light one the same blooms wash the whole
  // page peach, so they're kept to a hint.
  const light = resolvedScheme() === "light";
  return (
    <ZStack modifiers={[frame({ maxWidth: FILL, maxHeight: FILL, alignment: "top" }), ignoreSafeArea({ edges: "top" })]}>
      <Circle
        modifiers={[
          foregroundStyle(palette.primary),
          frame({ width: 300, height: 300 }),
          offset({ x: -110, y: -40 }),
          blur(90),
          opacity(light ? 0.2 : 0.45),
        ]}
      />
      <Circle
        modifiers={[
          foregroundStyle(palette.tertiary),
          frame({ width: 260, height: 260 }),
          offset({ x: 140, y: 180 }),
          blur(100),
          opacity(light ? 0.12 : 0.3),
        ]}
      />
    </ZStack>
  );
}

/**
 * The accent tint for a page's headline glass card: lighter on the light
 * ground, where glass is already bright.
 */
export function headlineTint(): string {
  return withAlpha(palette.primary, resolvedScheme() === "light" ? 0.07 : 0.14);
}

/** A palette colour (`#rrggbb` or `#rrggbbaa`) at the given opacity, 0–1. */
export function withAlpha(color: string, alpha: number): string {
  const channel = Math.round(Math.min(1, Math.max(0, alpha)) * 255)
    .toString(16)
    .padStart(2, "0");
  return `${color.slice(0, 7)}${channel}`;
}

// ── Cards ──────────────────────────────────────────────────

export interface CardProps {
  children: ReactNode;
  /**
   * `hero` is the dark headline card; `surface` the everyday one; `glass` is
   * Liquid Glass (pair it with `CardPage`'s `glow`).
   */
  tone?: "surface" | "hero" | "glass";
  /** A glass card's tint, e.g. the accent for the headline card. */
  glassTint?: string;
  onPress?: () => void;
  spacing?: number;
  /** A React Native layer behind the card, seen through its glass (the fleet's starlight). */
  backdrop?: ReactElement;
}

export function Card({ children, tone = "surface", glassTint, onPress, spacing = 10, backdrop }: CardProps) {
  const colors = ink(tone === "glass" ? "surface" : tone);
  const body = (
    <VStack
      alignment="leading"
      spacing={spacing}
      modifiers={[
        frame({ maxWidth: FILL, alignment: "leading" }),
        padding({ all: 18 }),
        foregroundStyle(colors.text),
        tone === "glass"
          ? glassEffect({
              glass: { variant: "regular", interactive: !!onPress, tint: glassTint },
              shape: "roundedRectangle",
              cornerRadius: CARD_RADIUS,
            })
          : background(colors.fill, cardShape),
      ]}
    >
      {children}
    </VStack>
  );
  if (backdrop) {
    return (
      <ZStack modifiers={[frame({ maxWidth: FILL })]}>
        <RNHostView>{backdrop}</RNHostView>
        {body}
      </ZStack>
    );
  }
  if (!onPress) return body;
  // Plain, so the card keeps its own look and the system press dimming shows.
  return (
    <Button onPress={onPress} modifiers={[buttonStyle("plain")]}>
      {body}
    </Button>
  );
}

/** Two cards side by side, each taking half the width. */
export function CardPair({ children }: { children: ReactNode }) {
  return (
    <HStack spacing={12} alignment="top" modifiers={[frame({ maxWidth: FILL })]}>
      {children}
    </HStack>
  );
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
  return (
    <HStack spacing={4} alignment="firstTextBaseline">
      <Text modifiers={[font({ size, weight: "light", design: "rounded" })]}>{value}</Text>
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
  const quiet = tone === "hero" ? HERO_VEIL : palette.surfaceContainerHigh;
  return (
    <ZStack modifiers={[frame({ width: size, height: size })]}>
      <Circle modifiers={[foregroundStyle(emphasis ? palette.primary : quiet)]} />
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
  return (
    <Text modifiers={[font({ textStyle: "footnote" }), foregroundStyle({ type: "hierarchical", style: "secondary" })]}>
      {children}
    </Text>
  );
}

/** Title inside a card. */
export function CardTitle({ children }: { children: string }) {
  return <Text modifiers={[font({ textStyle: "headline" })]}>{children}</Text>;
}

/** Pushes what follows to the card's trailing edge. */
export function CardRow({ children }: { children: ReactNode }) {
  return (
    <HStack spacing={10} modifiers={[frame({ maxWidth: FILL })]}>
      {children}
    </HStack>
  );
}

export { Spacer };

const styles = StyleSheet.create({
  fill: { flex: 1 },
});
