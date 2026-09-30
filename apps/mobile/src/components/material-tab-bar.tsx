import type { TabBarProps } from "./material-tab-bar-types";

/**
 * The Material 3 navigation bar is Jetpack Compose, so it only exists on
 * Android. Other platforms keep React Navigation's default tab bar; the layout
 * never renders this stub, it just keeps the Compose import off iOS and web.
 */
export function MaterialTabBar(_props: TabBarProps) {
  return null;
}
