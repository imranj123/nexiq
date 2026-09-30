import { requireOptionalNativeModule } from "expo-modules-core";

type Native = {
  join(ssid: string, passphrase: string): Promise<void>;
  leave(): Promise<void>;
};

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
