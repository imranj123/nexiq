import type { MaterialColors } from "@expo/ui/jetpack-compose";

/**
 * The Material 3 roles this app actually draws with. Narrowing the full role
 * set keeps the non-Android fallback palette honest — every role here has a
 * real value on every platform.
 */
export type AppPalette = Pick<
  MaterialColors,
  | "background"
  | "onBackground"
  | "surface"
  | "onSurface"
  | "surfaceVariant"
  | "onSurfaceVariant"
  | "surfaceContainerLowest"
  | "surfaceContainerLow"
  | "surfaceContainer"
  | "surfaceContainerHigh"
  | "surfaceContainerHighest"
  | "primary"
  | "onPrimary"
  | "primaryContainer"
  | "onPrimaryContainer"
  | "secondary"
  | "secondaryContainer"
  | "onSecondaryContainer"
  | "tertiary"
  | "tertiaryContainer"
  | "onTertiaryContainer"
  | "error"
  | "onError"
  | "errorContainer"
  | "onErrorContainer"
  | "outline"
  | "outlineVariant"
  | "inverseSurface"
  | "inverseOnSurface"
  | "inversePrimary"
>;
