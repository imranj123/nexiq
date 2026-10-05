import { Platform } from "react-native";
import { Stack } from "expo-router";
import { stackScreenOptions } from "@/components/stack-options";

export default function AppStackLayout() {
  return (
    <Stack screenOptions={stackScreenOptions()}>
      <Stack.Screen name="(tabs)" options={{ headerShown: false }} />
      <Stack.Screen name="content/index" options={{ title: "Content" }} />
      <Stack.Screen name="content/[folder]" options={{ title: "Folder" }} />
      <Stack.Screen name="approvals" options={{ title: "Approvals" }} />
      <Stack.Screen name="playlists/index" options={{ title: "Playlists" }} />
      <Stack.Screen name="playlists/[id]" options={{ title: "Playlist" }} />
      <Stack.Screen name="reports" options={{ title: "Reports" }} />
      <Stack.Screen name="menus/index" options={{ title: "Menus" }} />
      <Stack.Screen name="menus/[id]" options={{ title: "Menu" }} />
      <Stack.Screen name="menus/sections" options={{ title: "Sections" }} />
      <Stack.Screen name="menus/go-live" options={{ title: "Show on screens" }} />
      <Stack.Screen name="schedules/index" options={{ title: "Schedules" }} />
      <Stack.Screen name="layouts/index" options={{ title: "Layouts" }} />
      <Stack.Screen name="layouts/[id]" options={{ title: "Layout" }} />
      <Stack.Screen name="device/[id]" options={{ title: "Screen" }} />
      <Stack.Screen name="update/[id]" options={{ title: "Update" }} />
      {/* The update sheet: a page sheet on iOS; on Android a page like any
          other, since sliding up from the bottom read as something else. */}
      <Stack.Screen
        name="device-update/[id]"
        options={Platform.OS === "ios" ? { title: "Software Update", presentation: "modal" } : { title: "Software Update" }}
      />
      <Stack.Screen name="device-updates/[id]" options={{ title: "Update History" }} />
      <Stack.Screen name="organization" options={{ title: "Organizations" }} />
      <Stack.Screen name="billing" options={{ title: "Billing" }} />
      <Stack.Screen name="billing-history" options={{ title: "Bill History" }} />
      <Stack.Screen name="delete-account" options={{ title: "Delete Account" }} />
      {/* iOS: a floating card (a partial-height sheet is inset on iOS 26, with
          Liquid Glass), the way AirPods pairing appears. Android: a
          transparent modal that draws a Material bottom sheet over the app. */}
      <Stack.Screen
        name="add-screen"
        options={
          Platform.OS === "ios"
            ? {
                presentation: "formSheet",
                headerShown: false,
                sheetAllowedDetents: [0.72],
                sheetGrabberVisible: false,
                contentStyle: { backgroundColor: "transparent" },
              }
            : {
                presentation: "transparentModal",
                animation: "none",
                headerShown: false,
                contentStyle: { backgroundColor: "transparent" },
              }
        }
      />
    </Stack>
  );
}
