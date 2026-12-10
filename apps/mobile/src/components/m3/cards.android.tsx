import type { ReactElement, ReactNode } from "react";
import { Box, Column, Icon, RNHostView, Row, Text } from "@expo/ui/jetpack-compose";
import {
  background,
  clickable,
  clip,
  combinedClickable,
  fillMaxWidth,
  height,
  matchParentSize,
  padding,
  paddingAll,
  Shapes,
  size,
  weight,
} from "@expo/ui/jetpack-compose/modifiers";
import { typeScale } from "@/constants/m3";
import { resolvedScheme } from "@/theme/appearance";
import { withHaptic } from "@/lib/haptics";
import { useCountTo } from "@/lib/count-to";
import { palette as fallbackPalette } from "@/theme/material";
import { usePalette } from "@/theme/use-palette";

/**
 * The NEXIQ card language, in Material 3 Expressive. iOS draws the same
 * layouts in Liquid Glass (`ios/surfaces.tsx`); here the headline card is
 * the wallpaper's primary container, icons sit in Expressive shapes rather
 * than circles, and every card takes the extra-large rounded corners.
 *
 * These are Compose nodes, so they go straight into an `M3Screen`'s list.
 * Android only: screens import them from `.android.tsx` views.
 */

/** Material's extra-large-increased corner: the card's own shape. */
export const CARD_CORNER = 32;

/**
 * Semantic state colours. Online keeps a fixed green, never the wallpaper's
 * accent: a screen must never read as fine because someone's accent is green.
 */
export function stateColors(palette: typeof import("@/theme/material").palette = fallbackPalette) {
  const light = resolvedScheme() === "light";
  return {
    online: light ? "#1e8e4a" : "#6fdc9a",
    offline: palette.onSurfaceVariant,
  };
}

/** A palette colour (`#rrggbb` or `#rrggbbaa`) at the given opacity, 0–1. */
export function withAlpha(color: string, alpha: number): string {
  const channel = Math.round(Math.min(1, Math.max(0, alpha)) * 255)
    .toString(16)
    .padStart(2, "0");
  return `${color.slice(0, 7)}${channel}`;
}

export type CardTone = "surface" | "hero" | "tonal";

function toneColors(tone: CardTone, palette: typeof import("@/theme/material").palette) {
  if (tone === "hero") return { fill: palette.primaryContainer, text: palette.onPrimaryContainer };
  if (tone === "tonal") return { fill: palette.secondaryContainer, text: palette.onSecondaryContainer };
  return { fill: palette.surfaceContainer, text: palette.onSurface };
}

/** The inner corners of cards drawn connected. */
const INNER_CORNER = 8;

function cardCorners(group: "top" | "middle" | "bottom" | undefined) {
  const top = group === "middle" || group === "bottom" ? INNER_CORNER : CARD_CORNER;
  const bottom = group === "middle" || group === "top" ? INNER_CORNER : CARD_CORNER;
  return { topStart: top, topEnd: top, bottomStart: bottom, bottomEnd: bottom };
}

/**
 * A card: `hero` for the page's headline (primary container), `tonal` for a
 * callout (secondary container), `surface` for the rest. `half` takes an
 * equal share of a `CardPair`.
 */
export function Card({
  children,
  backdrop,
  tone = "surface",
  onPress,
  onLongPress,
  spacing = 12,
  half,
  hostedBackdrop,
  group,
}: {
  children: ReactNode;
  /** Compose content filling the card behind its content (the fleet's signal). */
  backdrop?: ReactNode;
  tone?: CardTone;
  onPress?: () => void;
  /** The card's actions, the way Material lists offer them on a long press. */
  onLongPress?: () => void;
  spacing?: number;
  half?: boolean;
  /** A React Native layer filling the card behind its content (the fleet's starlight), hosted in Compose. */
  hostedBackdrop?: ReactElement;
  /**
   * Its place in a run of cards that belong together, which Material 3
   * Expressive draws connected: large outer corners, tight inner ones, a
   * hairline apart (the fleet's headline and what needs attention).
   */
  group?: "top" | "middle" | "bottom";
}) {
  const palette = usePalette();
  const colors = toneColors(tone, palette);
  const shape = Shapes.RoundedCorner(cardCorners(group));
  // Compose's combinedClickable plays the long-press cue itself; a JS one
  // would double it. A plain press gets the kit's tap.
  const press = onLongPress
    ? [combinedClickable({ onClick: withHaptic(onPress), onLongClick: onLongPress })]
    : onPress
      ? [clickable(withHaptic(onPress))]
      : [];
  const shell = [...(half ? [weight(1)] : [fillMaxWidth()]), clip(shape), background(colors.fill)];
  if (backdrop || hostedBackdrop) {
    return (
      <Box modifiers={shell}>
        {hostedBackdrop ? <RNHostView modifiers={[matchParentSize()]}>{hostedBackdrop}</RNHostView> : null}
        {backdrop ? <Box modifiers={[matchParentSize()]}>{backdrop}</Box> : null}
        <Column modifiers={[fillMaxWidth(), ...press, paddingAll(20)]} verticalArrangement={{ spacedBy: spacing }}>
          {children}
        </Column>
      </Box>
    );
  }
  return (
    <Column modifiers={[...shell, ...press, paddingAll(20)]} verticalArrangement={{ spacedBy: spacing }}>
      {children}
    </Column>
  );
}

/** Two cards side by side, each passed `half`. */
export function CardPair({ children }: { children: ReactNode }) {
  return (
    <Row modifiers={[fillMaxWidth(), padding(0, 6, 0, 6)]} horizontalArrangement={{ spacedBy: 12 }}>
      {children}
    </Row>
  );
}

/** Holds the second half of a pair when a row has one card. */
export function HalfFiller() {
  return <Box modifiers={[weight(1)]} />;
}

/** Vertical space between cards in a list whose items are spaced tightly. */
export function Gap({ size: gap = 12 }: { size?: number }) {
  return <Box modifiers={[fillMaxWidth(), height(gap)]} />;
}

export type BlobShape = "cookie" | "clover" | "burst" | "sunny" | "puffy" | "pill" | "circle";

function blobClip(shape: BlobShape) {
  switch (shape) {
    case "cookie":
      return Shapes.Material.Cookie9Sided;
    case "clover":
      return Shapes.Material.Clover4Leaf;
    case "burst":
      return Shapes.Material.SoftBurst;
    case "sunny":
      return Shapes.Material.Sunny;
    case "puffy":
      return Shapes.Material.Puffy;
    case "pill":
      return Shapes.Material.Pill;
    default:
      return Shapes.Material.Cookie4Sided;
  }
}

/**
 * An icon in an Expressive shape: filled with the primary colour to call
 * attention, quiet otherwise. The shape is the Material 3 Expressive
 * signature, standing in for iOS's plain circle.
 */
export function IconBlob({
  icon,
  shape = "cookie",
  emphasis = false,
  size: edge = 48,
  tone = "surface",
}: {
  icon: number;
  shape?: BlobShape;
  emphasis?: boolean;
  size?: number;
  tone?: CardTone;
}) {
  const palette = usePalette();
  const fill = emphasis
    ? palette.primary
    : tone === "hero"
      ? palette.onPrimaryContainer
      : palette.surfaceContainerHighest;
  const tint = emphasis ? palette.onPrimary : tone === "hero" ? palette.primaryContainer : palette.onSurfaceVariant;
  return (
    <Box modifiers={[size(edge, edge), clip(blobClip(shape)), background(fill)]} contentAlignment="center">
      <Icon source={icon} size={Math.round(edge * 0.46)} tint={tint} />
    </Box>
  );
}

/** A figure set large, with its unit small beside it: `4 of 5`. */
export function BigValue({
  value,
  unit,
  size: fontSize = 52,
  tone = "surface",
}: {
  value: string;
  unit?: string;
  size?: number;
  tone?: CardTone;
}) {
  const palette = usePalette();
  const colors = toneColors(tone, palette);
  return (
    <Row verticalAlignment="bottom" horizontalArrangement={{ spacedBy: 6 }}>
      <Text style={{ fontSize, fontWeight: "400" }} color={colors.text}>
        {value}
      </Text>
      {unit ? (
        <Text modifiers={[padding(0, 0, 0, Math.round(fontSize * 0.14))]} style={typeScale.titleMedium} color={colors.text}>
          {unit}
        </Text>
      ) : null}
    </Row>
  );
}

/** A small status capsule: `● Online`, `1 offline`. */
export function StatusPill({
  label,
  color,
  tone = "surface",
}: {
  label: string;
  color?: string;
  tone?: CardTone;
}) {
  const palette = usePalette();
  const fill = tone === "hero" ? palette.surfaceContainerLowest : palette.surfaceContainerHighest;
  return (
    <Row
      modifiers={[clip(Shapes.RoundedCorner(100)), background(fill), padding(12, 6, 12, 6)]}
      verticalAlignment="center"
      horizontalArrangement={{ spacedBy: 6 }}
    >
      {color ? <Box modifiers={[size(8, 8), clip(Shapes.RoundedCorner(4)), background(color)]} /> : null}
      <Text style={typeScale.labelMedium} color={palette.onSurface}>
        {label}
      </Text>
    </Row>
  );
}

/** Secondary text inside a card. */
export function CardCaption({ children, tone = "surface", lines }: { children: string; tone?: CardTone; lines?: number }) {
  const palette = usePalette();
  const color = tone === "hero" ? palette.onPrimaryContainer : tone === "tonal" ? palette.onSecondaryContainer : palette.onSurfaceVariant;
  return (
    <Text style={typeScale.bodyMedium} color={color} maxLines={lines} overflow={lines ? "ellipsis" : undefined}>
      {children}
    </Text>
  );
}

/** A card's title. */
export function CardTitle({ children, tone = "surface" }: { children: string; tone?: CardTone }) {
  const palette = usePalette();
  return (
    <Text style={typeScale.titleMedium} color={toneColors(tone, palette).text} maxLines={1} overflow="ellipsis">
      {children}
    </Text>
  );
}

/** A row inside a card; `grow` goes on the part that takes the free width. */
export function CardRow({ children, spacing = 14 }: { children: ReactNode; spacing?: number }) {
  return (
    <Row modifiers={[fillMaxWidth()]} verticalAlignment="center" horizontalArrangement={{ spacedBy: spacing }}>
      {children}
    </Row>
  );
}

/**
 * Takes the free width in a `CardRow`, pushing what follows to the end. Only
 * inside a row: in a column, `weight` takes a share of the height instead, and
 * the contents collapse to nothing.
 */
export function Grow({ children }: { children?: ReactNode }) {
  return (
    <Column modifiers={[weight(1)]} verticalArrangement={{ spacedBy: 2 }}>
      {children}
    </Column>
  );
}

/** A heading between cards, with a count in a lighter tone. */
export function CardHeading({ title, count }: { title: string; count?: number }) {
  const palette = usePalette();
  return (
    <Row modifiers={[fillMaxWidth(), padding(6, 22, 6, 8)]} verticalAlignment="bottom" horizontalArrangement={{ spacedBy: 8 }}>
      <Text style={typeScale.titleLarge} color={palette.onSurface}>
        {title}
      </Text>
      {count != null ? (
        <Text style={typeScale.titleMedium} color={palette.onSurfaceVariant}>
          {String(count)}
        </Text>
      ) : null}
    </Row>
  );
}

/**
 * A tick per item on the headline card, lit for the ones that are up — the
 * fleet at a glance.
 */
export function Ticks({ total, lit, tone = "hero" }: { total: number; lit: number; tone?: CardTone }) {
  const palette = usePalette();
  const on = tone === "hero" ? palette.primary : palette.primary;
  const off = tone === "hero" ? palette.surfaceContainerLowest : palette.surfaceContainerHighest;
  // They light one by one, on opening and as screens come and go.
  const shown = useCountTo(lit, 70);
  return (
    <Row modifiers={[fillMaxWidth(), height(14)]} horizontalArrangement={{ spacedBy: 5 }}>
      {Array.from({ length: Math.max(total, 1) }, (_, index) => (
        <Box
          // Keyed by state: a mounted view keeps its first background here.
          key={`${index}:${index < shown}`}
          modifiers={[weight(1), height(14), clip(Shapes.RoundedCorner(7)), background(index < shown ? on : off)]}
        />
      ))}
    </Row>
  );
}
