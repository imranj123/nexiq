import { Tabs, useRouter } from "expo-router";
import { MaterialTabBar } from "@/components/material-tab-bar";
import { haptics } from "@/lib/haptics";
import { palette } from "@/theme/material";

/**
 * Android and web. Android draws the tab bar with Jetpack Compose's Material 3
 * `NavigationBar`; iOS has native tabs (`components/ios/app-tabs.tsx`).
 * Every tab is a stack that owns its header, so the tabs navigator shows none.
 */
export function AppTabs() {
  const router = useRouter();
  return (
    <Tabs
      tabBar={(props) => <MaterialTabBar {...props} />}
      screenOptions={{
        headerShown: false,
        sceneStyle: { backgroundColor: palette.background },
        // Material's tab change: the new tab fades in with a short shift.
        animation: "shift",
      }}
      // A tick as the tab changes, as Android's own navigation bar gives.
      screenListeners={{ tabPress: () => haptics.select() }}
    >
      <Tabs.Screen name="(fleet)" options={{ title: "Fleet" }} />
      {/* Setup is an action, not a place: it opens the Add Screen sheet over
          whatever tab is showing, as iOS's + bubble does. */}
      <Tabs.Screen
        name="setup"
        options={{ title: "Setup" }}
        listeners={{
          tabPress: (event) => {
            event.preventDefault();
            router.push("/(app)/add-screen");
          },
        }}
      />
      <Tabs.Screen name="more" options={{ title: "More" }} />
    </Tabs>
  );
}
