import { useCallback, useState } from "react";
import { useFocusEffect, useRouter } from "expo-router";
import * as Application from "expo-application";
import Constants from "expo-constants";
import { useAuth } from "@/lib/auth";
import { getCloudApiUrl } from "@/lib/api";
import { M3Picker } from "@/components/m3";
import { MoreView } from "@/components/more-view";
import {
  appearanceChoice,
  setAppearanceChoice,
  type AppearanceChoice,
} from "@/theme/appearance";
import { useRefresh } from "@/components/m3/use-refresh";
import { canNotifyNearby, nearbyNotifications, setNearbyNotifications } from "@/lib/nearby";
import { billingCaption } from "@/lib/billing";
import { atLeast } from "@/lib/playlist";

const APPEARANCE_OPTIONS = [
  { id: "system" as const, label: "Follow the phone", icon: require("@/assets/icons/brightness_auto.xml") },
  { id: "light" as const, label: "Light", icon: require("@/assets/icons/light_mode.xml") },
  { id: "dark" as const, label: "Dark", icon: require("@/assets/icons/dark_mode.xml") },
];

export default function MoreScreen() {
  const router = useRouter();
  const { session, me, signOut, refreshMe } = useAuth();
  const [error, setError] = useState("");
  const [signingOut, setSigningOut] = useState(false);
  const [pickingAppearance, setPickingAppearance] = useState(false);
  // Read at render time like every colour: the choice lives outside React, so
  // this state exists only to re-render the row once it changes.
  const [, setAppearanceRevision] = useState(0);
  const appearance = appearanceChoice();
  const [nearby, setNearby] = useState(nearbyNotifications);

  async function changeNearby(on: boolean) {
    setNearby(on);
    const now = await setNearbyNotifications(on).catch(() => false);
    setNearby(now);
    if (on && !now) setError("Allow Bluetooth and notifications for NEXIQ in Settings to hear about screens nearby.");
  }

  const load = useCallback(async () => {
    setError("");
    try {
      await refreshMe();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load account");
    }
  }, [refreshMe]);

  const { refreshing, onRefresh } = useRefresh(load);

  useFocusEffect(
    useCallback(() => {
      void load();
    }, [load]),
  );

  async function handleSignOut() {
    setSigningOut(true);
    try {
      await signOut();
    } finally {
      setSigningOut(false);
    }
  }

  // Each platform draws its own; on iOS Metro resolves this to
  // `components/ios/more-view.tsx`.
  return (
    <MoreView
      account={{
        email: me?.email || session?.user.email || "—",
        name: me?.name || session?.user.name,
        role: me?.role,
      }}
      org={{ name: me?.org?.name || me?.org?.id || "—", workspaces: me?.workspaces ?? [] }}
      about={aboutLine()}
      onDeleteAccount={() => router.push("/(app)/delete-account" as never)}
      appearance={APPEARANCE_OPTIONS.find((o) => o.id === appearance)?.label ?? "Follow the phone"}
      onPickAppearance={() => setPickingAppearance(true)}
      nearby={canNotifyNearby(me?.role) ? { on: nearby, onChange: (on) => void changeNearby(on) } : undefined}
      billing={
        atLeast(me?.role, "admin")
          ? { caption: billingCaption(me?.org?.billing), onOpen: () => router.push("/(app)/billing" as never) }
          : undefined
      }
      sheet={
        <M3Picker
          visible={pickingAppearance}
          title="Appearance"
          options={APPEARANCE_OPTIONS}
          value={appearance}
          onChange={(id) => {
            void setAppearanceChoice((id ?? "system") as AppearanceChoice);
            setAppearanceRevision((n) => n + 1);
          }}
          onDismiss={() => setPickingAppearance(false)}
        />
      }
      onOpen={(href) => router.push(href as never)}
      signingOut={signingOut}
      onSignOut={() => void handleSignOut()}
      error={error}
      onRetry={load}
      onDismissError={() => setError("")}
      refreshing={refreshing}
      onRefresh={onRefresh}
    />
  );
}

/** The installed version, and in development which cloud it talks to. */
function aboutLine(): string {
  const version = Application.nativeApplicationVersion;
  const build = Application.nativeBuildVersion;
  const line = version ? `Version ${version}${build ? ` (${build})` : ""}` : "Version unknown";
  return Constants.expoConfig?.extra?.appEnv === "development" ? `${line} · ${getCloudApiUrl()}` : line;
}
