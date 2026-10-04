import { PermissionsAndroid, Platform } from "react-native";
import { requireOptionalNativeModule } from "expo-modules-core";

type Native = {
  join(ssid: string, passphrase: string): Promise<void>;
  leave(): Promise<void>;
  /** Android only: the setup networks in range. */
  scan?(): Promise<SetupNetwork[]>;
};

/** A screen's setup network in range, and how strong it is (0 to 4 bars). */
export interface SetupNetwork {
  ssid: string;
  level: number;
}

const native = requireOptionalNativeModule<Native>("NexiqWifi");

/**
 * Whether this build can join a network itself. Without it (web, Expo Go, a
 * build before this module) the person joins the setup network in Settings.
 */
export const canJoin = native != null;

/**
 * Joins a screen's WPA2 setup network for this app only, and routes the
 * app's traffic over it (it has no internet). Resolves once connected;
 * rejects if the person declines or the network can't be reached.
 */
export async function joinSetupNetwork(ssid: string, passphrase: string): Promise<void> {
  if (!native) throw new Error("Join the network in Settings, then come back.");
  await native.join(ssid, passphrase);
}

/** Leaves the setup network, so the app is back on the phone's own. */
export async function leaveSetupNetwork(): Promise<void> {
  if (!native) return;
  await native.leave();
}

/**
 * Whether this build can list the setup networks in range, so the person picks
 * the screen's instead of typing its name. Android only: iOS has no public way
 * to scan for Wi-Fi.
 */
export const canScan = Platform.OS === "android" && typeof native?.scan === "function";

/**
 * Asks to find nearby devices, once: NEARBY_WIFI_DEVICES on Android 13+ (never
 * used for location), location on 12 and older, where a Wi-Fi scan needs it.
 */
export async function allowScanning(): Promise<boolean> {
  if (!canScan) return false;
  const permission =
    typeof Platform.Version === "number" && Platform.Version >= 33
      ? PermissionsAndroid.PERMISSIONS.NEARBY_WIFI_DEVICES
      : PermissionsAndroid.PERMISSIONS.ACCESS_FINE_LOCATION;
  if (await PermissionsAndroid.check(permission)) return true;
  return (await PermissionsAndroid.request(permission)) === PermissionsAndroid.RESULTS.GRANTED;
}

/** The screens' setup networks (NEXIQ-XXXX) in range, strongest first. */
export async function scanSetupNetworks(): Promise<SetupNetwork[]> {
  if (!native?.scan) return [];
  return native.scan();
}
