import type { WifiNetwork } from "@/lib/api";
import type { BleSetup } from "@/lib/use-ble-setup";
import type { Pairing } from "@/lib/use-pairing";

/**
 * How the sheet reaches the screen: over Bluetooth (the default wherever the
 * build has the radio), or over its setup network ("Set Up Another Way").
 */
export type SetupMode = "ble" | "wifi";

/**
 * The Add Screen sheet's view: either flow in one card. Bluetooth finds the
 * screen and compares a code; the setup network takes its PIN. Both then
 * share Wi-Fi, joining, Pair and done. iOS presents it as a floating sheet
 * from the tab bar's + bubble (`ios/add-screen-view.tsx`); Android as a
 * bottom sheet (`add-screen-view.android.tsx`).
 */
export interface AddScreenViewProps {
  pairing: Pairing;
  ble: BleSetup;
  mode: SetupMode;
  onModeChange: (mode: SetupMode) => void;
  onClose: () => void;
  /** Opens the newly paired screen's detail. */
  onViewScreen: (deviceId: string) => void;
}

/** What the shared steps (Wi-Fi, joining, Pair, done) need, from either flow. */
export interface SetupFlow {
  mode: SetupMode;
  step: string;
  screenName: string;
  networks: WifiNetwork[];
  scanning: boolean;
  busy: boolean;
  error: string;
  scan: () => Promise<void>;
  join: (ssid: string, password?: string) => Promise<void>;
  pair: (code: string, name?: string) => Promise<void>;
  backToWifi: () => void;
  /** For a screen already online: straight to its code. */
  skipToPair: () => void;
  paired: { id: string; name: string } | null;
}

/** The flow the sheet is showing, as the shared steps see it. */
export function setupFlow({
  pairing,
  ble,
  mode,
  onModeChange,
}: Pick<AddScreenViewProps, "pairing" | "ble" | "mode" | "onModeChange">): SetupFlow {
  if (mode === "ble") {
    return {
      mode,
      step: ble.step,
      screenName: ble.screen?.name || "The screen",
      networks: ble.networks,
      scanning: ble.scanning,
      busy: ble.busy,
      error: ble.error,
      scan: ble.scan,
      join: ble.join,
      pair: ble.pair,
      backToWifi: ble.backToWifi,
      skipToPair: () => {
        ble.cancel();
        pairing.skipToPair();
        onModeChange("wifi");
      },
      paired: ble.paired,
    };
  }
  return {
    mode,
    step: pairing.step,
    screenName: pairing.status?.name || "The screen",
    networks: pairing.networks,
    scanning: pairing.scanning,
    busy: pairing.busy,
    error: pairing.error,
    scan: pairing.scan,
    join: pairing.join,
    pair: pairing.pair,
    backToWifi: pairing.backToWifi,
    skipToPair: pairing.skipToPair,
    paired: pairing.paired,
  };
}
