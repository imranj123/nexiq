import type { ReactNode } from "react";

export interface M3ScreenProps {
  /** Filter headers retain the normal navigation, refresh and progress chrome. */
  headerMode?: "flow" | "filters";
  children: ReactNode;
  /** Large top app bar headline. Omit for a screen with no app bar. */
  title?: string;
  subtitle?: string;
  /** Shows the app bar's back affordance when provided. */
  onBack?: () => void;
  /**
   * The app bar's leading item on a tab's root screen: the venue bubble.
   * Android draws it in the bar; iOS puts it in the navigation bar itself
   * (`tabRootOptions`), so its kit ignores this.
   */
  leading?: ReactNode;
  /**
   * Content pinned under the app bar. Providing it also pins the title, so the
   * whole head stays put and only `children` scroll.
   */
  header?: ReactNode;
  /** Actions pinned to the bottom of the screen, clear of the scroll area. */
  footer?: ReactNode;
  /**
   * Dialogs for this screen. Rendered inside the screen's Compose tree so they
   * need no host of their own; a dialog draws in its own window and takes no
   * layout space.
   */
  dialog?: ReactNode;
  /**
   * Bottom sheets for this screen, e.g. {@link M3Picker}.
   *
   * Rendered here rather than beside the control that opens them, for a reason
   * that bites hard: the scrolling list keys its items by position and has no
   * stable keys, so adding or removing any sibling rebuilds the composition of
   * every item below it — taking an open sheet down with it. Screens toggle
   * rows all the time. Up here the sheet lives as long as the screen does.
   */
  sheet?: ReactNode;
  /** Transient message shown over the bottom of the screen. */
  snackbar?: M3SnackbarRequest;
  /**
   * Screen-level background work — uploading, saving, assigning. Draws an
   * indeterminate wavy indicator under the app bar.
   *
   * Indeterminate on purpose: uploads go through `fetch`, which reports no
   * progress, so a percentage would be invented.
   *
   * Mutually exclusive with a per-control loading state for the same action —
   * pick the bar or the button's spinner, never both.
   */
  busy?: boolean;
  /**
   * Primary action, floated over the content at the bottom end so it stays
   * reachable without scrolling.
   */
  fab?: ReactNode;
  /** Ambient layer painted behind everything, e.g. {@link M3Glow}. */
  backdrop?: ReactNode;
  /** Omit to render a screen without pull-to-refresh. */
  refreshing?: boolean;
  onRefresh?: () => void;
}

export interface M3RowProps {
  /** Position within its group, so the group's corners connect. */
  index: number;
  count: number;
  title: string;
  meta?: string;
  caption?: string;
  onPress?: () => void;
  /** Right-hand state badge. */
  badge?: { label: string; tone: "positive" | "neutral" | "warning" };
  /** Controls rendered beneath the row's text, inside the same container. */
  actions?: ReactNode;
  /** Visual rendered above the row's text, inside the same container. */
  media?: ReactNode;
  /** Visual rendered to the left of the row's text — a list item thumbnail. */
  leading?: ReactNode;
  /**
   * `require()`d vector drawable shown before the text. Screens cannot build a
   * platform icon node themselves, so they pass the drawable and the kit draws
   * it — the same shape as {@link M3EmptyProps.icon}.
   */
  leadingIcon?: number;
  /** Visual rendered at the row's end — a chevron, a tick. */
  trailing?: ReactNode;
}

/** One choice in an {@link M3Picker}. */
export interface M3PickerOption {
  /** `null` is a real choice here: "None" clears the assignment. */
  id: string | null;
  label: string;
  /** Second line — "2 zones", "image", "-58 dBm · WPA2". */
  meta?: string;
  /** `require()`d vector drawable shown before the label. */
  icon?: number;
}

export interface M3PickerRowProps {
  /** What is being chosen, e.g. "Layout". */
  label: string;
  /** The selected option's label. */
  value?: string;
  /**
   * Shown when `value` is absent. A screen's current id can legitimately match
   * no option — the layout editor's widget list has no "None" entry while the
   * zone's widget_id can still be null — so the row needs something to say.
   */
  placeholder?: string;
  onPress: () => void;
  disabled?: boolean;
  /** Position within a connected run, as {@link M3RowProps}. */
  index?: number;
  count?: number;
}

export interface M3PickerProps {
  visible: boolean;
  title: string;
  options: M3PickerOption[];
  /**
   * Required on purpose: optional would make "prop omitted" and "None is
   * selected" indistinguishable, and `null` is a real choice here.
   */
  value: string | null;
  onChange: (id: string | null) => void;
  onDismiss: () => void;
  /** Defaults to on once the list is long enough to be worth filtering. */
  searchable?: boolean;
  emptyTitle?: string;
  emptyBody?: string;
  /** `require()`d vector drawable for the empty state. */
  icon?: number;
}

export interface M3HeadlineProps {
  title: string;
  meta?: string;
}

export interface M3SectionProps {
  label: string;
}

export interface M3EmptyProps {
  title: string;
  body: string;
  /** `require()`d vector drawable naming what is missing. */
  icon?: number;
}

export interface M3AppearProps {
  children: ReactNode;
  /** Animate it in when it mounts; false draws it at once. */
  animate?: boolean;
}

export interface M3SkeletonProps {
  /** The shape of what's coming: list rows, a card page, or a headline and rows. */
  variant?: "rows" | "cards" | "detail";
  /** How many rows, or pairs of cards. */
  count?: number;
}

export interface M3OfflineProps {
  /** A check is running: the screen shows it, and Try again waits. */
  checking: boolean;
  onRetry: () => void;
}

export interface M3ButtonProps {
  title: string;
  onPress: () => void;
  /** `filled` is the primary action; `outlined` is secondary; `error` is destructive. */
  variant?: "filled" | "outlined" | "error";
  loading?: boolean;
  disabled?: boolean;
  /**
   * `block` fills the width on its own line. `inline` shares a row with its
   * siblings, each taking an equal share.
   */
  layout?: "block" | "inline";
}

export interface M3StatProps {
  label: string;
  value: string;
}

export interface M3MeterProps {
  label: string;
  /** 0-100. */
  pct: number;
  caption?: string;
}

export interface M3BannerProps {
  message: string;
  onRetry?: () => void;
  /** The action's label, when it isn't a retry ("Billing"). */
  actionLabel?: string;
}

export interface M3FieldProps {
  label: string;
  /** Captured once on mount; edits are reported through `onChangeText`. */
  initialValue?: string;
  onChangeText: (value: string) => void;
  keyboard?: "text" | "email" | "password" | "number";
  secure?: boolean;
  isError?: boolean;
  onSubmit?: () => void;
}

export interface M3CodeFieldProps {
  /** Number of character cells. */
  length?: number;
  onChangeText: (value: string) => void;
  onComplete?: () => void;
}

export interface M3LoadingProps {
  /** Optional caption under the indicator. */
  label?: string;
}

export interface M3ZonePreviewProps {
  zones: { id: string; name?: string; x: number; y: number; w: number; h: number }[];
  /** Height override in dp. Defaults to a 16:9 screen shape. */
  height?: number;
  /** Makes zones tappable and draws the selected one with an emphasis tone. */
  selectedId?: string | null;
  onSelect?: (zoneId: string) => void;
  /** Secondary line inside each zone. */
  captionFor?: (zoneId: string) => string | undefined;
}

export interface M3ToggleProps {
  value: boolean;
  onChange: (value: boolean) => void;
  disabled?: boolean;
  /** What it turns on, for screen readers. */
  label: string;
}

export interface M3ChipProps {
  label: string;
  selected: boolean;
  onPress: () => void;
  disabled?: boolean;
}

export interface M3StepsProps {
  count: number;
  /** Zero-based. */
  current: number;
  /** Space below the indicator, in dp. */
  gap?: number;
}

export type M3HeroShape = "cookie" | "clover" | "burst";

/** A slide carries either a photo or an icon, clipped to / framed by a shape. */
export type M3HeroSlide = {
  /** `require()`d bitmap, cropped to fill the shape. */
  image?: number;
  /** `require()`d vector drawable, centred on a tonal shape. */
  icon?: number;
  /**
   * The NEXIQ logo itself. It's already a cookie with the N cut out, so it's
   * drawn whole in place of a shape, in the ink that suits the appearance.
   */
  logo?: boolean;
  shape: M3HeroShape;
};

export interface M3HeroCarouselProps {
  slides: readonly M3HeroSlide[];
  /** Zero-based index of the visible slide. */
  current: number;
  /** Edge length in dp. */
  size?: number;
}

export interface M3ThumbProps {
  /** A still of the item: an image, or a video's thumbnail. */
  uri?: string;
  /** Without a still, a tonal placeholder names the kind. */
  kind?: string;
}

export interface M3DialogProps {
  visible: boolean;
  title: string;
  message?: string;
  /** Defaults to "Confirm". */
  confirmLabel?: string;
  /** Defaults to "Cancel". */
  dismissLabel?: string;
  /** Tints the confirm action as destructive. */
  destructive?: boolean;
  /** Drops the dismiss action, for a dialog that only acknowledges something. */
  hideDismiss?: boolean;
  onConfirm: () => void;
  onDismiss: () => void;
}

/** A dialog that asks for one line of text: a folder's or a playlist's name. */
export interface M3PromptDialogProps {
  visible: boolean;
  title: string;
  message?: string;
  /** The field's label (Android; the system prompt has none). */
  label?: string;
  initialValue?: string;
  /** Defaults to "Save". */
  confirmLabel?: string;
  /** Allows confirming with the field empty (a note, say). */
  optional?: boolean;
  /** Called with the trimmed text; with an empty one only when `optional`. */
  onConfirm: (value: string) => void;
  onDismiss: () => void;
}

export interface M3SubmitButtonProps {
  title: string;
  /** Awaited while the button is collapsed; it expands again when this settles. */
  onPress: () => Promise<unknown>;
  disabled?: boolean;
}

export interface M3SnackbarRequest {
  /** Empty or omitted shows nothing. A new message shows a new snackbar. */
  message?: string;
  /** Adds an action button, e.g. "Retry". */
  actionLabel?: string;
  onAction?: () => void;
  /** Fires when the snackbar goes away, so the screen can clear its state. */
  onDismiss?: () => void;
}

export interface M3FabProps {
  label: string;
  /** `require()`d vector drawable. */
  icon: number;
  onPress: () => void;
  /** Collapses to an icon-only FAB when false. */
  expanded?: boolean;
  /** `error` marks a destructive primary action. */
  tone?: "primary" | "error";
}

export interface M3FabAction {
  label: string;
  icon: number;
  onPress: () => void;
}

export interface M3FabMenuProps {
  label: string;
  icon: number;
  /** Related actions revealed above the FAB when it is opened. */
  actions: M3FabAction[];
}

export interface M3GlowProps {
  /** Overall strength, 0-1. Defaults to a deliberately faint 1. */
  intensity?: number;
  /**
   * `"screen"` spreads the blobs across the page from the top-left, to sit
   * behind a screen's content. `"centre"` gathers them around the middle, which
   * is what the launch screen needs so the glow lands on the mark and continues
   * the one baked into the splash icon.
   */
  placement?: "screen" | "centre" | "login";
}

export interface M3SegmentedProps {
  options: { id: string; label: string }[];
  value: string;
  onChange: (id: string) => void;
}
