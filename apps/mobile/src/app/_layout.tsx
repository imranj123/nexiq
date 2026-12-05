import { useCallback, useEffect, useState, type ReactNode } from "react";
import * as SplashScreen from "expo-splash-screen";
import * as SystemUI from "expo-system-ui";
import { AppState, LogBox } from "react-native";
import { M3Launch, M3Offline } from "@/components/m3";
import { NavigationTheme } from "@/components/navigation-theme";
import { Stack, useRouter, useSegments } from "expo-router";
import { StatusBar } from "expo-status-bar";
import { managementPath, takeManagementLink } from "@/lib/management-link";
import { AuthProvider, useAuth } from "@/lib/auth";
import { isCached } from "@/lib/screen-cache";
import { startCrashReporting } from "@/lib/crash-reporting";
import { useVersionGate } from "@/lib/version-gate";
import { loadAppearanceChoice } from "@/theme/appearance";
import { usePalette } from "@/theme/use-palette";
import { useSystemPalette } from "@/theme/use-system-palette";
import { PaletteRevisionContext } from "@/theme/palette-revision";

/**
 * Dev-only noise from Expo's own "Bundling…" banner (`expo/.../DevLoadingView`):
 * it animates on the native driver, and React Native 0.88 rc reports value
 * updates for that animation with no JS listener attached. Nothing in the app
 * uses it and release builds don't include the banner. Remove once the SDK 58
 * preview is final.
 */
LogBox.ignoreLogs([
  "Sending `onAnimatedValueUpdate` with no listeners registered.",
]);

startCrashReporting();

/**
 * Android's system splash is a platform window — a static icon on a colour,
 * with no way to animate it. Holding it open until JS is ready and then handing
 * over to our own launch screen is what lets the glow appear to fade up during
 * the splash instead of after it.
 */
SplashScreen.preventAutoHideAsync().catch(() => {
  // Already hidden, or the module is unavailable; nothing to recover from.
});

/** While the cloud can't be reached, how often the app tries again by itself. */
const OFFLINE_RETRY_MS = 5000;

/**
 * Signed in but unreachable at launch: the offline screen, which tries again
 * every few seconds and whenever the app comes back to the front. Without it
 * the fleet opened empty ("0 of 0", "No screens yet"), which reads as if every
 * screen had been removed.
 */
function useReconnect(offline: boolean, reconnect: () => Promise<void>) {
  const [checking, setChecking] = useState(false);
  const check = useCallback(async () => {
    setChecking(true);
    try {
      await reconnect();
    } finally {
      setChecking(false);
    }
  }, [reconnect]);
  useEffect(() => {
    if (!offline) return;
    const timer = setInterval(() => void check(), OFFLINE_RETRY_MS);
    const foreground = AppState.addEventListener("change", (state) => {
      if (state === "active") void check();
    });
    return () => {
      clearInterval(timer);
      foreground.remove();
    };
  }, [offline, check]);
  return { checking, check };
}

function AuthGate({ children }: { children: ReactNode }) {
  const { ready, stage, onboarded, offline, reconnect } = useAuth();
  const { checking, check } = useReconnect(offline, reconnect);
  const segments = useSegments();
  const router = useRouter();
  const { outdated, storeUrl } = useVersionGate();

  useEffect(() => {
    // Our launch screen is mounted now, so the native splash can step aside.
    void SplashScreen.hideAsync().catch(() => {});
  }, []);

  useEffect(() => {
    // An app the cloud no longer supports goes no further than asking to be
    // updated.
    if (outdated) {
      if ((segments as string[])[0] !== "update-required") {
        router.replace({
          pathname: "/update-required",
          params: storeUrl ? { store: storeUrl } : {},
        } as never);
      }
      return;
    }
    if (!ready) return;
    const inAuth = segments[0] === "(auth)";
    const inOnboarding = segments[0] === "(onboarding)";

    // The gate decides when someone must ENTER auth or onboarding. Leaving
    // onboarding belongs to the flow itself, which knows whether the operator
    // asked to go straight to Setup — a redirect here would race that.
    const authScreen = (segments as string[])[1];
    if (stage === "signed-out") {
      if (!inAuth || authScreen !== "login") router.replace("/(auth)/login");
    } else if (stage === "second-factor") {
      if (authScreen !== "second-factor")
        router.replace("/(auth)/second-factor");
    } else if (stage === "choose-org") {
      if (authScreen !== "organization") router.replace("/(auth)/organization");
    } else if (!onboarded) {
      if (!inOnboarding) router.replace("/(onboarding)");
    } else if (inAuth) {
      const management = takeManagementLink();
      if (management) router.replace(managementPath(management) as never);
      else router.replace("/(app)/(tabs)/(fleet)");
    }
  }, [ready, stage, onboarded, segments, router, outdated, storeUrl]);

  if (!ready) {
    return <M3Launch />;
  }

  // Only with nothing to show: a fleet seen before opens, offline or not, and
  // its screens say they couldn't refresh.
  if (offline && !isCached("fleet:devices")) {
    return <M3Offline checking={checking} onRetry={() => void check()} />;
  }

  return <>{children}</>;
}

export default function RootLayout() {
  // Routes subscribe to the revision, preserving navigation and drafts when colours change.
  const paletteRevision = useSystemPalette();
  const palette = usePalette(paletteRevision);

  // The stored light/dark choice is read before anything draws. The native
  // splash is still up at this point (`preventAutoHideAsync` above), so the
  // read happens behind it rather than as a flash from dark to light on the
  // launch screen of anyone who chose light.
  const [appearanceReady, setAppearanceReady] = useState(false);
  useEffect(() => {
    loadAppearanceChoice().finally(() => setAppearanceReady(true));
  }, []);

  // The window behind every screen takes the theme's background: during a
  // transition or a back swipe the window shows for a frame, and left white it
  // flashed between screens.
  useEffect(() => {
    if (!appearanceReady) return;
    void SystemUI.setBackgroundColorAsync(palette.background).catch(() => undefined);
  }, [appearanceReady, paletteRevision]);

  if (!appearanceReady) return null;

  return (
    <AuthProvider>
      {/* Chrome follows the app appearance; context updates mounted routes. */}
      <StatusBar style={palette.scheme === "dark" ? "light" : "dark"} />
      <PaletteRevisionContext.Provider value={paletteRevision}>
        <NavigationTheme>
          <AuthGate>
            <Stack
              screenOptions={{
                headerStyle: { backgroundColor: palette.background },
                headerTintColor: palette.onSurface,
                headerTitleStyle: {
                  fontWeight: "600",
                },
                headerShadowVisible: false,
                contentStyle: { backgroundColor: palette.background },
              }}
            >
              <Stack.Screen name="index" options={{ headerShown: false }} />
              <Stack.Screen name="(auth)" options={{ headerShown: false }} />
              <Stack.Screen
                name="(onboarding)"
                options={{ headerShown: false }}
              />
              <Stack.Screen name="(app)" options={{ headerShown: false }} />
              <Stack.Screen
                name="update-required"
                options={{ headerShown: false, gestureEnabled: false }}
              />
            </Stack>
          </AuthGate>
        </NavigationTheme>
      </PaletteRevisionContext.Provider>
    </AuthProvider>
  );
}
