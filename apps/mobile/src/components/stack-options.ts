import { createElement } from "react";
import { Platform } from "react-native";
import type { Stack } from "expo-router";
import type { ComponentProps } from "react";
import { palette } from "@/theme/material";
import { VenueButton } from "@/components/venue-button";

type StackOptions = NonNullable<ComponentProps<typeof Stack>["screenOptions"]>;

/**
 * Screen options every in-app stack shares.
 *
 * Android draws a Material 3 large top app bar inside each screen, so the
 * navigator's header is off there — leaving it on gives two titles.
 *
 * iOS uses the native navigation bar: `M3Screen` gives it the title as a large
 * title, and the back button collapses to the Liquid Glass chevron the way
 * system apps show it.
 *
 * A function so the palette is read at render time — see AGENTS.md.
 */
export function stackScreenOptions(): StackOptions {
  if (Platform.OS === "android") {
    return {
      headerShown: false,
      contentStyle: { backgroundColor: palette.background },
      // A cross-fade in place. Compose draws a screen a frame or two after it's
      // attached, so a slide showed a blank page (and, going back, a blank
      // strip) at the edge, and rising from the bottom read as a sheet; a fade
      // starts clear and goes nowhere.
      animation: "fade",
    };
  }
  return {
    headerShown: true,
    headerBackButtonDisplayMode: "minimal",
    headerShadowVisible: false,
    // No bar background. iOS 26+ draws the large title inside the list, under
    // the bar, so a painted bar covers it; the Liquid Glass scroll-edge effect
    // is what separates the bar from content now.
    headerTransparent: true,
    headerTintColor: palette.primary,
    headerTitleStyle: { color: palette.onSurface },
    // Set on its own: the large title does not inherit the inline title's
    // colour, and left alone it keeps the dark theme's white in light mode.
    headerLargeTitleStyle: { color: palette.onSurface },
    contentStyle: { backgroundColor: palette.background },
  };
}

type ScreenOptions = NonNullable<ComponentProps<typeof Stack.Screen>["options"]>;

/**
 * Options for the root screen of a tab (Fleet, More, Setup): its title, and on
 * iOS the venue's bubble at the leading edge of the bar — a custom item with the
 * shared glass hidden, so the bubble is the orange circle itself.
 */
export function tabRootOptions(title: string): ScreenOptions {
  if (Platform.OS !== "ios") return { title };
  return {
    title,
    unstable_headerLeftItems: () => [
      { type: "custom", element: createElement(VenueButton), hidesSharedBackground: true },
    ],
  };
}
