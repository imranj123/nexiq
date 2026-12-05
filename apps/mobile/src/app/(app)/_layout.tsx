import { usePalette } from "@/theme/use-palette";
import { Platform } from "react-native";
import { Stack } from "expo-router";
import { stackScreenOptions } from "@/components/stack-options";

/**
 * A setup card: floating on iOS, a Material bottom sheet over the app on
 * Android. `detents` lets a card that can grow (Add Screen) open to full height.
 */
function sheetOptions(detents: number[] = [0.72]) {
  return Platform.OS === "ios"
    ? {
        presentation: "formSheet" as const,
        headerShown: false,
        sheetAllowedDetents: detents,
        sheetGrabberVisible: false,
        contentStyle: { backgroundColor: "transparent" },
      }
    : {
        presentation: "transparentModal" as const,
        animation: "none" as const,
        headerShown: false,
        contentStyle: { backgroundColor: "transparent" },
      };
}

export default function AppStackLayout() {
  const palette = usePalette();
  return (
    <Stack screenOptions={stackScreenOptions(palette)}>
      <Stack.Screen name="(tabs)" options={{ headerShown: false }} />
      <Stack.Screen name="content/index" options={{ title: "Content" }} />
      <Stack.Screen name="content/[folder]" options={{ title: "Folder" }} />
      <Stack.Screen
        name="manage-screen"
        options={{ title: "Screen Management" }}
      />
      <Stack.Screen name="approvals" options={{ title: "Approvals" }} />
      <Stack.Screen name="playlists/index" options={{ title: "Playlists" }} />
      <Stack.Screen name="playlists/[id]" options={{ title: "Playlist" }} />
      <Stack.Screen name="reports" options={{ title: "Reports" }} />
      <Stack.Screen
        name="reports/uptime"
        options={{ title: "Screen uptime" }}
      />
      <Stack.Screen name="menus/index" options={{ title: "Menus" }} />
      <Stack.Screen name="menus/[id]" options={{ title: "Menu" }} />
      <Stack.Screen name="menus/sections" options={{ title: "Sections" }} />
      <Stack.Screen name="menus/go-live" options={{ title: "Show on screens" }} />
      <Stack.Screen name="schedules/index" options={{ title: "Schedules" }} />
      <Stack.Screen name="layouts/index" options={{ title: "Layouts" }} />
      <Stack.Screen name="layouts/[id]" options={{ title: "Layout" }} />
      <Stack.Screen name="device-network/[id]" options={{ title: "Screen Wi-Fi" }} />
      <Stack.Screen name="device-home/[id]" options={{ title: "Home Preferences" }} />
      <Stack.Screen name="device/[id]" options={{ title: "Screen" }} />
      <Stack.Screen name="update/[id]" options={{ title: "Update" }} />
      {/* The update sheet: a page sheet on iOS; on Android a page like any
          other, since sliding up from the bottom read as something else. */}
      <Stack.Screen
        name="device-update/[id]"
        options={Platform.OS === "ios" ? { title: "Software Update", presentation: "modal" } : { title: "Software Update" }}
      />
      <Stack.Screen
        name="device-updates/[id]"
        options={{ title: "Update History" }}
      />
      <Stack.Screen name="organization" options={{ title: "Organizations" }} />
      <Stack.Screen name="billing" options={{ title: "Billing" }} />
      <Stack.Screen name="billing-history" options={{ title: "Bill History" }} />
      <Stack.Screen name="delete-account" options={{ title: "Delete Account" }} />
      <Stack.Screen name="device-system" options={{ title: "Display & Recovery" }} />
      {/* Changing a screen's Wi-Fi: the same card as adding one. */}
      <Stack.Screen name="device-wifi/[id]" options={sheetOptions()} />
      {/* iOS: a floating card (a partial-height sheet is inset on iOS 26, with
          Liquid Glass), the way AirPods pairing appears. Android: a
          transparent modal that draws a Material bottom sheet over the app. */}
      <Stack.Screen name="add-screen" options={sheetOptions([0.72, 1.0])} />
    </Stack>
  );
}
