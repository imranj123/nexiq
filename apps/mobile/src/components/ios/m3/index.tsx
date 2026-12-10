import { haptic, withHaptic } from "@/lib/haptics";
import {
  Children,
  Fragment,
  isValidElement,
  useEffect,
  useRef,
  useState,
  type ReactElement,
  type ReactNode,
} from "react";
import {
  ActivityIndicator,
  Alert,
  Dimensions,
  Image as RNImage,
  StyleSheet,
  // `Text` is SwiftUI's in this file; the zone labels are React Native text.
  Text as RNText,
  View,
} from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Stack } from "expo-router";
import {
  BottomSheet,
  Button,
  Circle,
  ContentUnavailableView,
  Form,
  Host,
  HStack,
  Image,
  Label,
  LabeledContent,
  Picker,
  ProgressView,
  RNHostView,
  RoundedRectangle,
  ScrollView,
  Section,
  Spacer,
  Text,
  TextField,
  Toggle,
  VStack,
  ZStack,
} from "@expo/ui/swift-ui";
import {
  buttonStyle,
  controlSize,
  contentShape,
  shapes,
  listStyle,
  // Aliased: the kit's own props are called `disabled`.
  disabled as disabledModifier,
  font,
  foregroundStyle,
  frame,
  opacity,
  offset,
  animation,
  Animation,
  labelsHidden,
  multilineTextAlignment,
  listRowBackground,
  pickerStyle,
  tag,
  padding,
  presentationDetents,
  presentationDragIndicator,
  type PresentationDetent,
  progressViewStyle,
  scrollContentBackground,
  symbolEffect,
  tint,
  useScrollGeometryChange,
} from "@expo/ui/swift-ui/modifiers";
import { usePalette } from "@/theme/use-palette";
import type {
  M3BannerProps,
  M3ButtonProps,
  M3ChipProps,
  M3DialogProps,
  M3PromptDialogProps,
  M3EmptyProps,
  M3OfflineProps,
  M3AppearProps,
  M3SkeletonProps,
  M3ToggleProps,
  M3FabMenuProps,
  M3FabProps,
  M3GlowProps,
  M3HeadlineProps,
  M3HeroCarouselProps,
  M3LoadingProps,
  M3MeterProps,
  M3PickerOption,
  M3PickerProps,
  M3PickerRowProps,
  M3RowProps,
  M3ScreenProps,
  M3SectionProps,
  M3StatProps,
  M3StepsProps,
  M3SubmitButtonProps,
  M3ThumbProps,
  M3ZonePreviewProps,
} from "../../m3/types";
import { ScrollEdgeLink } from "../../../../modules/nexiq-scroll-edge";
import { M3Field } from "./fields";
import { ButtonSpinner, FILL, GlassToast, bare, secondary, tertiary, useHeldBusy } from "../shared";
import { SkeletonBlocks } from "@/components/skeleton";
import { ColorWash, IconBubble } from "../surfaces";
import { symbolFor } from "../symbols";

/**
 * The kit's iOS implementation, drawn with SwiftUI through `@expo/ui`.
 *
 * Screens speak the kit's vocabulary (`M3Screen`, `M3Row`, …) and each platform
 * answers in its own design language. On iOS that means the system's: an
 * inset-grouped `Form` under a native large-title navigation bar, Liquid Glass
 * toolbar items and buttons, SF Symbols, system alerts and sheets. Nothing
 * here imitates Material — where Android has a FAB or a snackbar, iOS gets the
 * control Apple's guidelines put in that role instead.
 */

// ── Sections and rows ──────────────────────────────────────

/** A marker: `M3Screen` opens a `Form` section with this label as its header. */
export function M3Section(_props: M3SectionProps) {
  return null;
}

const BADGE_COLOR = { positive: "green", warning: "orange", neutral: "gray" } as const;

export function M3Row({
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
  const symbol = symbolFor(leadingIcon);
  const line = (
    <HStack spacing={12} modifiers={[frame({ maxWidth: FILL, minHeight: 44 }), contentShape(shapes.rectangle())]}>
      {leading}
      {symbol ? (
        <IconBubble systemName={symbol} emphasis size={30} />
      ) : null}
      <VStack alignment="leading" spacing={2} modifiers={[frame({ maxWidth: FILL, alignment: "leading" })]}>
        <Text modifiers={[font({ textStyle: "body" })]}>{title}</Text>
        {meta ? (
          <Text modifiers={[font({ textStyle: "subheadline" }), foregroundStyle(palette.onSurfaceVariant)]}>{meta}</Text>
        ) : null}
        {caption ? (
          <Text modifiers={[font({ textStyle: "footnote" }), foregroundStyle(palette.onSurfaceVariant)]}>{caption}</Text>
        ) : null}
      </VStack>
      {badge ? (
        <HStack spacing={6}>
          <Circle
            modifiers={[foregroundStyle(BADGE_COLOR[badge.tone]), frame({ width: 8, height: 8 })]}
          />
          <Text modifiers={[font({ textStyle: "subheadline" }), secondary]}>{badge.label}</Text>
        </HStack>
      ) : null}
      {trailing}
      {onPress ? (
        <Image
          systemName="chevron.right"
          modifiers={[font({ textStyle: "footnote", weight: "semibold" }), tertiary]}
        />
      ) : null}
    </HStack>
  );

  const body =
    media || actions ? (
      <VStack alignment="leading" spacing={12}>
        {media}
        {line}
        {actions ? <HStack spacing={12}>{actions}</HStack> : null}
      </VStack>
    ) : (
      line
    );

  if (!onPress) return body;
  // The row is the button, so the whole cell highlights on touch — which is what
  // a navigation row does on iOS. Its text keeps the label colour, not the tint.
  return (
    <Button onPress={onPress} modifiers={[foregroundStyle(palette.onSurface), frame({ maxWidth: FILL, minHeight: 44 }), contentShape(shapes.rectangle())]}>
      {body}
    </Button>
  );
}

export function M3PickerRow({ label, value, placeholder, onPress, disabled }: M3PickerRowProps) {
  return (
    <Button
      onPress={disabled ? undefined : withHaptic(onPress)}
      modifiers={[foregroundStyle({ type: "hierarchical", style: "primary" })]}
    >
      <HStack spacing={6}>
        <Text>{label}</Text>
        <Spacer />
        <Text modifiers={[secondary]}>{value ?? placeholder ?? ""}</Text>
        {disabled ? null : (
          <Image
            systemName="chevron.up.chevron.down"
            modifiers={[font({ textStyle: "footnote", weight: "medium" }), tertiary]}
          />
        )}
      </HStack>
    </Button>
  );
}

export function M3Headline({ title, meta }: M3HeadlineProps) {
  const palette = usePalette();
  return (
    <VStack alignment="leading" spacing={4} modifiers={bare}>
      <Text modifiers={[font({ textStyle: "largeTitle", weight: "bold" })]}>{title}</Text>
      {meta ? <Text modifiers={[font({ textStyle: "subheadline" }), foregroundStyle(palette.onSurfaceVariant)]}>{meta}</Text> : null}
    </VStack>
  );
}

// ── Buttons ────────────────────────────────────────────────

function buttonLabel(title: string, busy?: boolean, prominent = true) {
  return busy ? (
    <ButtonSpinner prominent={prominent} />
  ) : (
    <Text modifiers={[frame({ maxWidth: FILL }), font({ weight: "semibold" })]}>{title}</Text>
  );
}

/**
 * Liquid Glass buttons: `glassProminent` carries the tint for the primary
 * action, `glass` is secondary, and a destructive one keeps the glass and takes
 * the system red through its role — the same split the system uses.
 */
export function M3Button({
  title,
  onPress,
  variant = "filled",
  loading,
  disabled,
  layout = "block",
}: M3ButtonProps) {
  const enabled = !loading && !disabled;
  return (
    <Button
      onPress={onPress ? withHaptic(onPress) : undefined}
      role={variant === "error" ? "destructive" : undefined}
      modifiers={[
        buttonStyle(variant === "filled" ? "glassProminent" : "glass"),
        controlSize("large"),
        ...(layout === "block" ? bare : []),
        disabledModifier(!enabled),
      ]}
    >
      {buttonLabel(title, loading, variant === "filled")}
    </Button>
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
    <Button
      onPress={() => void run()}
      modifiers={[buttonStyle("glassProminent"), controlSize("extraLarge"), ...bare, disabledModifier(!!disabled || busy)]}
    >
      {buttonLabel(title, busy)}
    </Button>
  );
}

/**
 * iOS has no floating action button. `M3Screen` lifts a screen's `fab` into
 * the navigation bar as a Liquid Glass toolbar item, and a destructive one
 * into a red action at the foot of the list. Rendered anywhere else, this is
 * the toolbar button on its own.
 */
export function M3Fab({ label, icon, onPress, tone }: M3FabProps) {
  const palette = usePalette();
  return (
    <Stack.Toolbar placement="right">
      <Stack.Toolbar.Button
        icon={symbolFor(icon) ?? "plus"}
        accessibilityLabel={label}
        variant={tone === "error" ? "plain" : "prominent"}
        tintColor={tone === "error" ? palette.error : undefined}
        onPress={onPress ? withHaptic(onPress) : undefined}
      />
    </Stack.Toolbar>
  );
}

/** Related actions become a native pull-down menu on the toolbar item. */
export function M3FabMenu({ label, icon, actions }: M3FabMenuProps) {
  return (
    <Stack.Toolbar placement="right">
      <Stack.Toolbar.Menu icon={symbolFor(icon) ?? "plus"} accessibilityLabel={label} variant="prominent">
        {actions.map((action) => (
          <Stack.Toolbar.MenuAction
            key={action.label}
            icon={symbolFor(action.icon)}
            onPress={withHaptic(action.onPress)}
          >
            {action.label}
          </Stack.Toolbar.MenuAction>
        ))}
      </Stack.Toolbar.Menu>
    </Stack.Toolbar>
  );
}

export function M3Chip({ label, selected, onPress, disabled }: M3ChipProps) {
  return (
    <Button
      label={label}
      onPress={disabled ? undefined : () => { if (!selected) haptic("selection"); onPress(); }}
      modifiers={[buttonStyle(selected ? "glassProminent" : "glass"), controlSize("large")]}
    />
  );
}

export function M3ChipRow({ children }: { children: ReactNode }) {
  return (
    <ScrollView axes="horizontal" showsIndicators={false} modifiers={bare}>
      <HStack spacing={8} modifiers={[padding({ vertical: 4 })]}>{children}</HStack>
    </ScrollView>
  );
}

// ── Status and content ─────────────────────────────────────

/** Apple's placeholder for a view with nothing to show. */
export function M3Empty({ title, body, icon }: M3EmptyProps) {
  return (
    <ContentUnavailableView
      title={title}
      description={body}
      systemImage={symbolFor(icon) ?? "tray"}
      modifiers={[listRowBackground("clear")]}
    />
  );
}

export function M3Loading({ label }: M3LoadingProps) {
  return (
    <VStack spacing={12} modifiers={[frame({ maxWidth: FILL }), padding({ vertical: 32 }), listRowBackground("clear")]}>
      <ProgressView />
      {label ? <Text modifiers={[font({ textStyle: "subheadline" }), secondary]}>{label}</Text> : null}
    </VStack>
  );
}

/** A terminal error, read as a warning row with a way to try again. */
export function M3Banner({ message, onRetry, actionLabel = "Retry" }: M3BannerProps) {
  const palette = usePalette();
  return (
    <HStack spacing={12}>
      <Label
        title={message}
        systemImage="exclamationmark.triangle.fill"
        modifiers={[foregroundStyle(palette.error)]}
      />
      <Spacer />
      {onRetry ? (
        <Button label={actionLabel} onPress={onRetry} modifiers={[buttonStyle("glass"), controlSize("small")]} />
      ) : null}
    </HStack>
  );
}

/** A value with its label, the way Settings lists them. */
export function M3Stat({ label, value }: M3StatProps) {
  return (
    <LabeledContent label={label}>
      <Text modifiers={[secondary]}>{value}</Text>
    </LabeledContent>
  );
}

/** Stats are rows of their own on iOS; `M3Screen` unpacks this into them. */
export function M3StatRow({ children }: { children: ReactNode }) {
  return <>{children}</>;
}

export function M3Meter({ label, pct, caption }: M3MeterProps) {
  const clamped = Math.min(100, Math.max(0, pct));
  return (
    <VStack alignment="leading" spacing={8}>
      <HStack>
        <Text>{label}</Text>
        <Spacer />
        <Text modifiers={[secondary]}>{caption ?? `${clamped.toFixed(0)}%`}</Text>
      </HStack>
      <ProgressView value={clamped / 100} modifiers={[progressViewStyle("linear")]} />
    </VStack>
  );
}

/** Page dots, the way `UIPageControl` draws them. */
export function M3Steps({ count, current, gap = 24 }: M3StepsProps) {
  return (
    <HStack spacing={8} modifiers={[frame({ maxWidth: FILL }), padding({ bottom: gap }), ...bare]}>
      {Array.from({ length: count }, (_, index) => (
        <Circle
          key={index}
          modifiers={[
            foregroundStyle(
              index === current ? { type: "hierarchical", style: "primary" } : { type: "hierarchical", style: "quaternary" },
            ),
            frame({ width: 7, height: 7 }),
          ]}
        />
      ))}
    </HStack>
  );
}

// ── Media, drawn in React Native inside the SwiftUI tree ───

/**
 * Photos, thumbnails and the zone drawing stay React Native views hosted in
 * SwiftUI: they are bitmaps and a proportional layout, not controls, so there
 * is no system component to prefer — and `RNHostView` measures them where
 * SwiftUI places them.
 */
function Hosted({ children }: { children: ReactElement }) {
  return <RNHostView matchContents>{children}</RNHostView>;
}

export function M3Thumb({ uri, kind }: M3ThumbProps) {
  const palette = usePalette();
  if (uri) {
    return (
      <Hosted>
        <RNImage source={{ uri }} style={styles.thumb} resizeMode="cover" />
      </Hosted>
    );
  }
  return (
    <ZStack modifiers={[frame({ width: 44, height: 44 })]}>
      <RoundedRectangle cornerRadius={10} modifiers={[foregroundStyle(palette.surfaceContainerHigh)]} />
      <Text modifiers={[font({ textStyle: "caption2", weight: "semibold" }), secondary]}>
        {(kind ?? "?").slice(0, 3).toUpperCase()}
      </Text>
    </ZStack>
  );
}

export function M3HeroCarousel({ slides, current, size: edge = 290 }: M3HeroCarouselProps) {
  const palette = usePalette();
  // Apple's continuous-corner rounded rectangle stands in for the Expressive
  // shapes, which are a Material idea with no place on iOS.
  const slide = slides[current];
  const box = { width: edge, height: edge, borderRadius: edge * 0.22, borderCurve: "continuous" as const };
  return (
    <HStack modifiers={[frame({ maxWidth: FILL }), padding({ vertical: 8 }), ...bare]}>
      <Hosted>
        {slide?.image ? (
          <RNImage source={slide.image} style={box} resizeMode="cover" />
        ) : (
          <View style={[box, { backgroundColor: palette.primaryContainer }]} />
        )}
      </Hosted>
    </HStack>
  );
}

/** Width a zone drawing gets inside an inset-grouped row. */
function previewWidth() {
  return Dimensions.get("window").width - 72;
}

export function M3ZonePreview({ zones, height, selectedId, onSelect, captionFor }: M3ZonePreviewProps) {
  const palette = usePalette();
  const width = previewWidth();
  return (
    <Hosted>
      <View
        style={[
          styles.preview,
          { width, height: height ?? (width * 9) / 16, backgroundColor: palette.surfaceContainerHigh },
        ]}
      >
        {zones.map((zone, index) => {
          const isSelected = selectedId === zone.id;
          const fill = isSelected ? palette.primary : index % 2 === 0 ? palette.primaryContainer : palette.tertiaryContainer;
          const ink = isSelected ? palette.onPrimary : palette.onSurface;
          const caption = captionFor?.(zone.id);
          return (
            <View
              key={zone.id}
              onStartShouldSetResponder={() => !!onSelect}
              onResponderRelease={() => onSelect?.(zone.id)}
              style={[
                styles.zone,
                {
                  left: `${zone.x}%`,
                  top: `${zone.y}%`,
                  width: `${zone.w}%`,
                  height: `${zone.h}%`,
                  backgroundColor: fill,
                  borderColor: palette.surfaceContainer,
                },
              ]}
            >
              {zone.name ? (
                <RNText numberOfLines={1} style={[styles.zoneName, { color: ink }]}>
                  {zone.name}
                </RNText>
              ) : null}
              {zone.name && caption ? (
                <RNText numberOfLines={1} style={[styles.zoneCaption, { color: ink }]}>
                  {caption}
                </RNText>
              ) : null}
            </View>
          );
        })}
      </View>
    </Hosted>
  );
}

// ── Dialogs, sheets, toasts ────────────────────────────────

/** A system alert — already the native control, so it is used as is. */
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
      ...(hideDismiss ? [] : [{ text: dismissLabel, style: "cancel" as const, onPress: onDismiss }]),
      {
        text: confirmLabel,
        style: destructive ? ("destructive" as const) : ("default" as const),
        onPress: onConfirm,
      },
    ]);
  }, [visible, title, message, confirmLabel, dismissLabel, destructive, hideDismiss, onConfirm, onDismiss]);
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

/**
 * The sheet's height, from what it holds. A short list (Theme: three rows) gets
 * a sheet just tall enough for it; a `medium` detent would leave half a screen
 * of empty sheet under it. A list too long to fit half the screen also offers
 * `large`, so it can be pulled up to scroll the rest.
 *
 * `measured` is the list's real content height, reported by the Form once it
 * has laid out. Row heights vary with Dynamic Type and section chrome, so the
 * estimate is only for the first frame before that arrives.
 */
function pickerDetents(
  options: M3PickerOption[],
  searchable: boolean,
  measured: number,
  bottomInset: number,
): PresentationDetent[] {
  const HEADER = 92;
  const SEARCH = 52;
  const ROW = 46;
  const ROW_WITH_META = 62;
  const estimate =
    HEADER +
    (searchable ? SEARCH : 0) +
    options.reduce((sum, option) => sum + (option.meta ? ROW_WITH_META : ROW), 0) +
    (options.length ? 0 : ROW * 3);
  const content = (measured > 0 ? measured : estimate) + bottomInset;
  const half = Dimensions.get("window").height * 0.5;
  return content <= half ? [{ height: Math.round(content) }] : [{ height: Math.round(half) }, "large"];
}

/** Matches the Compose kit: a search field earns its place at this length. */
const PICKER_SEARCH_MIN = 8;

/**
 * A sheet with a checkmarked list — how iOS offers a long choice. It carries
 * its own zero-size `Host`, so it works from `M3Screen`'s `sheet` slot, which
 * sits outside the screen's SwiftUI tree.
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
  const [query, setQuery] = useState("");
  useEffect(() => {
    if (!visible) setQuery("");
  }, [visible]);
  const insets = useSafeAreaInsets();
  const [measured, setMeasured] = useState(0);
  const measure = useScrollGeometryChange((geometry) => {
    const height = Math.ceil(geometry.contentHeight);
    setMeasured((current) => (Math.abs(current - height) > 1 ? height : current));
  });

  const showSearch = searchable ?? options.length >= PICKER_SEARCH_MIN;
  const needle = query.trim().toLowerCase();
  const shown = needle
    ? options.filter((option) => `${option.label} ${option.meta ?? ""}`.toLowerCase().includes(needle))
    : options;

  return (
    <Host colorScheme={palette.scheme} style={styles.detached}>
      <BottomSheet
        isPresented={visible}
        onIsPresentedChange={(presented) => {
          if (!presented) onDismiss();
        }}
      >
        <Form
          modifiers={[
            presentationDetents(pickerDetents(shown, showSearch, measured, insets.bottom)),
            presentationDragIndicator("visible"),
            tint(palette.primary),
            ...(measure ? [measure] : []),
          ]}
        >
          <Section title={title}>
            {showSearch ? <TextField placeholder="Search" onTextChange={setQuery} /> : null}
            {shown.length === 0 ? (
              <ContentUnavailableView
                title={needle ? "No Results" : emptyTitle}
                description={needle ? `Nothing matches “${query.trim()}”.` : emptyBody}
                systemImage={needle ? "magnifyingglass" : (symbolFor(icon) ?? "tray")}
              />
            ) : (
              shown.map((option, index) => {
                const symbol = symbolFor(option.icon);
                return (
                  <Button
                    key={`${option.id ?? "none"}-${index}`}
                    onPress={() => {
                      onChange(option.id);
                      onDismiss();
                    }}
                    modifiers={[foregroundStyle({ type: "hierarchical", style: "primary" })]}
                  >
                    <HStack spacing={12}>
                      {symbol ? <Image systemName={symbol} modifiers={[foregroundStyle(palette.primary)]} /> : null}
                      <VStack alignment="leading" spacing={2}>
                        <Text>{option.label}</Text>
                        {option.meta ? (
                          <Text modifiers={[font({ textStyle: "subheadline" }), secondary]}>{option.meta}</Text>
                        ) : null}
                      </VStack>
                      <Spacer />
                      {option.id === value ? (
                        <Image
                          systemName="checkmark"
                          modifiers={[font({ weight: "semibold" }), foregroundStyle(palette.primary)]}
                        />
                      ) : null}
                    </HStack>
                  </Button>
                );
              })
            )}
          </Section>
        </Form>
      </BottomSheet>
    </Host>
  );
}

// ── The screen ─────────────────────────────────────────────

type Item = { key: string; node: ReactElement };
type Group = { label?: string; floating: boolean; items: Item[] };

/**
 * Kit parts that sit in a card — a cell of the inset-grouped list. Everything
 * else floats on the grouped background: buttons, page dots, empty states, and
 * any SwiftUI control a screen places itself (the Fleet filter). iOS never mixes
 * the two in one section: a button inside a card's section would take the
 * card's rounded corners with it.
 */
const CARD = new Set<unknown>([
  M3Row,
  M3PickerRow,
  M3Stat,
  M3Meter,
  M3Banner,
  M3ZonePreview,
  M3Field,
]);

function floats(child: ReactElement): boolean {
  return !CARD.has(child.type);
}

function flatten(children: ReactNode): ReactElement[] {
  const out: ReactElement[] = [];
  Children.forEach(children, (child) => {
    if (!isValidElement(child)) return;
    const props = child.props as { children?: ReactNode };
    if (child.type === Fragment || child.type === M3StatRow) {
      out.push(...flatten(props.children));
    } else {
      out.push(child);
    }
  });
  return out;
}

/**
 * Screens hand the kit a flat run — a section label, its rows, a button.
 * SwiftUI wants that run as `Section`s, so it is split at every `M3Section`,
 * and consecutive inline buttons are gathered into one row the way the
 * Compose kit lays them side by side.
 */
function toGroups(children: ReactNode): Group[] {
  const groups: Group[] = [{ floating: false, items: [] }];
  let inline: ReactElement[] = [];
  let n = 0;

  // A section holds one kind; a change of kind opens an unlabelled one. The
  // label stays with whatever comes first under it.
  const push = (item: Item, floating: boolean) => {
    const current = groups[groups.length - 1];
    if (current.items.length === 0) current.floating = floating;
    else if (current.floating !== floating) groups.push({ floating, items: [] });
    groups[groups.length - 1].items.push(item);
  };

  const flushInline = () => {
    if (!inline.length) return;
    push(
      {
        key: `inline-${n++}`,
        node: (
          <HStack spacing={12} modifiers={bare}>
            {inline.map((button, i) => (
              <Fragment key={i}>{button}</Fragment>
            ))}
          </HStack>
        ),
      },
      true,
    );
    inline = [];
  };

  for (const child of flatten(children)) {
    if (child.type === M3Section) {
      flushInline();
      groups.push({ label: (child.props as M3SectionProps).label, floating: false, items: [] });
    } else if (child.type === M3Button && (child.props as M3ButtonProps).layout === "inline") {
      inline.push(child);
    } else {
      flushInline();
      push({ key: String(child.key ?? `item-${n++}`), node: child }, floats(child));
    }
  }
  flushInline();
  return groups.filter((group) => group.items.length > 0);
}

/** A destructive primary action; see {@link M3Fab}. */
function destructiveFab(fab: ReactNode): M3FabProps | undefined {
  for (const child of flatten(fab)) {
    if (child.type === M3Fab && (child.props as M3FabProps).tone === "error") {
      return child.props as M3FabProps;
    }
  }
  return undefined;
}

export function M3Screen({
  children,
  title,
  subtitle,
  onBack,
  header,
  headerMode = "flow",
  footer,
  dialog,
  sheet,
  snackbar,
  busy,
  fab,
  refreshing,
  onRefresh,
}: M3ScreenProps) {
  const palette = usePalette();
  const insets = useSafeAreaInsets();
  // A refresh's spinner comes from the module (bar centre); other work in
  // flight spins at the bar's trailing edge.
  const showBusy = useHeldBusy(!!busy);
  const [footerHeight, setFooterHeight] = useState(0);

  // A flow (`header` given — sign-in, onboarding) has no navigation bar, so it
  // carries its own title. Everything else puts the title in the native bar.
  const flow = !!header && headerMode === "flow";
  const danger = destructiveFab(fab);
  const groups = toGroups(children);

  const lead: ReactElement[] = [];
  if (flow) {
    if (onBack) {
      lead.push(
        <HStack key="back" modifiers={bare}>
          <Button
            systemImage="chevron.left"
            onPress={onBack}
            modifiers={[buttonStyle("glass"), controlSize("large")]}
          />
          <Spacer />
        </HStack>,
      );
    }
    if (title) lead.push(<M3Headline key="headline" title={title} meta={subtitle} />);
    lead.push(...flatten(header).map((node, i) => <Fragment key={`header-${i}`}>{node}</Fragment>));
  }

  if (!flow && header) lead.push(...flatten(header).map((node, i) => <Fragment key={`filters-${i}`}>{node}</Fragment>));

  // The lead (subtitle, or a flow's headline) floats. It joins an unlabelled
  // floating first section rather than taking one of its own, since every
  // Section adds the grouped inset spacing, which reads as a gap under the
  // title. It can't join a card section without landing inside the card.
  const leadJoinsFirst = !!groups[0] && groups[0].label === undefined && groups[0].floating;

  return (
    <View style={[styles.screen, { backgroundColor: palette.background }]}>
      {flow ? null : (
        <Stack.Screen
          options={{
            title,
            headerLargeTitleEnabled: true,
            // The list runs under the transparent bar (see stack-options):
            // the Form takes the bar's height as safe area and its scroll
            // offset drives the collapse.
          }}
        />
      )}
      {showBusy && !flow ? (
        <Stack.Toolbar placement="right">
          <Stack.Toolbar.View hidesSharedBackground>
            <ActivityIndicator />
          </Stack.Toolbar.View>
        </Stack.Toolbar>
      ) : null}
      {danger ? null : fab}

      {/* The large title's collapse and pull-to-refresh both come from here: see the module. */}
      {flow ? null : <ScrollEdgeLink subtitle={subtitle} refreshing={refreshing} onRefresh={onRefresh} />}
      {flow ? null : (
        <Host style={styles.wash} colorScheme={palette.scheme} pointerEvents="none">
          <ColorWash />
        </Host>
      )}
      <Host style={styles.fill} colorScheme={palette.scheme}>
        <Form
          modifiers={[
            tint(palette.primary),
            listStyle("insetGrouped"),
            // SwiftUI paints the list's background inside the scroll view, and
            // on iOS 26 that is also where UIKit hangs the large title — so the
            // painted background covers it. The screen's own background shows
            // through instead, in the same grouped colour.
            scrollContentBackground("hidden"),
          ]}
        >
          {lead.length && !leadJoinsFirst ? <Section>{lead}</Section> : null}
          {groups.map((group, index) => (
            <Section key={`${group.label ?? "section"}-${index}`} title={group.label}>
              {index === 0 && leadJoinsFirst ? lead : null}
              {group.items.map((item) => (
                <Fragment key={item.key}>{item.node}</Fragment>
              ))}
            </Section>
          ))}
          {danger ? (
            <Section>
              <Button
                label={danger.label}
                systemImage={symbolFor(danger.icon)}
                role="destructive"
                onPress={danger.onPress}
              />
            </Section>
          ) : null}
        </Form>
      </Host>

      {footer ? (
        <View
          style={[styles.footer, { paddingBottom: insets.bottom + 8 }]}
          onLayout={(event) => setFooterHeight(event.nativeEvent.layout.height)}
        >
          <Host matchContents={{ vertical: true }} colorScheme={palette.scheme}>
            <VStack spacing={12}>{footer}</VStack>
          </Host>
        </View>
      ) : null}

      {dialog}
      {sheet}
      <GlassToast request={snackbar} bottom={(footer ? footerHeight : insets.bottom) + 12} />
    </View>
  );
}

// ── Chrome outside a screen ────────────────────────────────

export function M3Glow(_props: M3GlowProps) {
  // The glow is a Material You flourish. iOS screens sit on the system
  // background and let the glass carry the depth.
  return null;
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
 * Something new arriving in a list: it springs into place, rising and
 * fading in, the way SwiftUI inserts a row.
 */
export function M3Appear({ children, animate = true }: M3AppearProps) {
  const shown = useShownAfterMount(animate);
  return (
    <VStack
      modifiers={[
        opacity(shown ? 1 : 0),
        offset({ y: shown ? 0 : 10 }),
        animation(Animation.spring({ duration: 0.4, bounce: 0.15 }), shown),
      ]}
    >
      {children}
    </VStack>
  );
}

/** An on/off switch at a row's end: the system toggle, without a label of its own. */
export function M3Toggle({ value, onChange, disabled, label }: M3ToggleProps) {
  return (
    <Toggle
      isOn={value}
      label={label}
      onIsOnChange={onChange}
      modifiers={[labelsHidden(), disabledModifier(!!disabled)]}
    />
  );
}

/** The shape of what's coming while a screen loads for the first time. */
export function M3Skeleton(props: M3SkeletonProps) {
  return (
    <RNHostView matchContents>
      <SkeletonBlocks {...props} />
    </RNHostView>
  );
}

/**
 * The whole screen, when the app opened signed in but couldn't reach the
 * cloud. The symbol breathes while it waits, and its bars sweep while a
 * check runs, as Settings does when it looks for networks.
 */
export function M3Offline({ checking, onRetry }: M3OfflineProps) {
  const palette = usePalette();
  return (
    <Host style={[styles.screen, { backgroundColor: palette.background }]} colorScheme={palette.scheme}>
      <VStack spacing={16} modifiers={[padding({ horizontal: 32 })]}>
        <Image
          key={checking ? "checking" : "offline"}
          systemName={checking ? "wifi" : "wifi.slash"}
          modifiers={[
            font({ size: 56, weight: "semibold" }),
            foregroundStyle(palette.primary),
            symbolEffect(
              checking
                ? { effect: "variableColor", fillStyle: "iterative", playbackStyle: "reversing" }
                : { effect: "breathe", style: "pulse" },
            ),
          ]}
        />
        <Text modifiers={[font({ textStyle: "title2", weight: "bold" }), multilineTextAlignment("center")]}>
          Can’t Reach NEXIQ
        </Text>
        <Text
          modifiers={[
            font({ textStyle: "body" }),
            foregroundStyle({ type: "hierarchical", style: "secondary" }),
            multilineTextAlignment("center"),
          ]}
        >
          Your phone is offline, or NEXIQ isn’t answering. Your screens keep playing what they have. This tries again on its own.
        </Text>
        <Button
          onPress={onRetry}
          modifiers={[buttonStyle("glassProminent"), controlSize("large"), disabledModifier(checking)]}
        >
          {buttonLabel(checking ? "Checking…" : "Try Again", false, true)}
        </Button>
      </VStack>
    </Host>
  );
}

export function M3Launch() {
  const palette = usePalette();
  return (
    <View style={[styles.launch, { backgroundColor: palette.background }]}>
      <RNImage
        // The launch storyboard's mark, so the hand-off from it is seamless:
        // no glow on iOS.
        source={
          palette.scheme === "dark"
            ? require("@/assets/images/splash-icon.png")
            : require("@/assets/images/splash-icon-light.png")
        }
        style={styles.launchMark}
        resizeMode="contain"
      />
      <ActivityIndicator />
    </View>
  );
}

export type { M3HeroShape, M3HeroSlide } from "../../m3/types";

const styles = StyleSheet.create({
  screen: { flex: 1 },
  fill: { flex: 1 },
  wash: { position: "absolute", top: 0, right: 0, bottom: 0, left: 0 },
  footer: { paddingHorizontal: 20, paddingTop: 8 },
  detached: { position: "absolute", width: 0, height: 0 },
  thumb: { width: 44, height: 44, borderRadius: 10, borderCurve: "continuous" },
  preview: { borderRadius: 12, borderCurve: "continuous", overflow: "hidden" },
  zone: { position: "absolute", borderRadius: 6, borderWidth: 1.5, padding: 6, gap: 2 },
  zoneName: { fontSize: 13, fontWeight: "600" },
  zoneCaption: { fontSize: 11, opacity: 0.8 },
  launch: { flex: 1, alignItems: "center", justifyContent: "center", gap: 28 },
  launchMark: { width: 120, height: 120 },
});

export function M3Segmented({ options, value, onChange }: import("../../m3/types").M3SegmentedProps) {
  return <Picker selection={value} onSelectionChange={next => { if (value !== String(next)) { haptic("selection"); onChange(String(next)); } }} modifiers={[pickerStyle("segmented"), frame({ maxWidth: FILL })]}>
    {options.map(option => <Text key={option.id} modifiers={[tag(option.id)]}>{option.label}</Text>)}
  </Picker>;
}
