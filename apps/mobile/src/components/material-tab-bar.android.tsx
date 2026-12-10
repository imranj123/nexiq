import { haptic } from "@/lib/haptics";
import {
  Host,
  Icon,
  NavigationBar,
  NavigationBarItem,
  Text,
} from "@expo/ui/jetpack-compose";
import { StyleSheet, type ViewStyle } from "react-native";
import { usePalette } from "@/theme/use-palette";
import type { TabBarProps } from "./material-tab-bar-types";

/**
 * Material 3 surface roles, expressed in the app's near-black palette rather
 * than a generated tonal scheme, so the bar sits with the rest of the UI. The
 * container lifts the bar off the page; the indicator is the pill that tracks
 * the selected item.
 *
 * A Material You palette follows the wallpaper and can change while the
 * app is running, so these are read per render. As a module constant they
 * would hold whatever the colours were at app start.
 */
function itemColors(palette: typeof import("@/theme/material").palette) {
  return {
    selectedIconColor: palette.onSecondaryContainer,
    selectedTextColor: palette.onSurface,
    selectedIndicatorColor: palette.secondaryContainer,
    unselectedIconColor: palette.onSurfaceVariant,
    unselectedTextColor: palette.onSurfaceVariant,
  } as const;
}

const TAB_ICONS: Record<string, { idle: number; active: number }> = {
  "(fleet)": {
    idle: require("@/assets/icons/monitor.xml"),
    active: require("@/assets/icons/monitor_fill.xml"),
  },
  setup: {
    idle: require("@/assets/icons/add_circle.xml"),
    active: require("@/assets/icons/add_circle_fill.xml"),
  },
  more: {
    idle: require("@/assets/icons/more_horiz.xml"),
    active: require("@/assets/icons/more_horiz_fill.xml"),
  },
};

/**
 * Draws the tab bar with Jetpack Compose's Material 3 `NavigationBar`, so the
 * selection pill, ripple, and icon/label transitions come from the platform
 * rather than being re-implemented in JavaScript.
 */
export function MaterialTabBar({ state, descriptors, emitter, navigateToTab }: TabBarProps) {
  const palette = usePalette();
  const container = palette.surfaceContainer;
  const colors = itemColors(palette);

  return (
    <Host
      matchContents={{ vertical: true }}
      colorScheme={palette.scheme}
      style={{ backgroundColor: container }}
    >
      <NavigationBar containerColor={container}>
        {state.routes.map((route, index) => {
          const { options } = descriptors[route.key];

          // `href: null` in a Tabs.Screen becomes a hidden tab bar item.
          if ((StyleSheet.flatten(options.tabBarItemStyle as never) as ViewStyle | undefined)?.display === "none") {
            return null;
          }

          const icons = TAB_ICONS[route.name];
          const selected = state.index === index;

          return (
            <NavigationBarItem
              key={route.key}
              selected={selected}
              colors={colors}
              onClick={() => {
                const event = emitter.emit({
                  type: "tabPress",
                  target: route.key,
                  canPreventDefault: true,
                });

                if (!selected && !event.defaultPrevented) {
                  haptic("selection");
                  navigateToTab(route.key);
                }
              }}
            >
              {icons ? (
                <NavigationBarItem.Icon>
                  <Icon source={icons.idle} size={24} />
                </NavigationBarItem.Icon>
              ) : null}
              {icons ? (
                <NavigationBarItem.SelectedIcon>
                  <Icon source={icons.active} size={24} />
                </NavigationBarItem.SelectedIcon>
              ) : null}
              <NavigationBarItem.Label>
                {/* Material 3 label medium. Colour is inherited so Compose can
                    animate it between the selected and unselected states. */}
                <Text style={{ fontSize: 12, fontWeight: "500" }}>
                  {options.title ?? route.name}
                </Text>
              </NavigationBarItem.Label>
            </NavigationBarItem>
          );
        })}
      </NavigationBar>
    </Host>
  );
}
