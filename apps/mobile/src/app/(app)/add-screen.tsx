import { usePaletteRevision } from "@/theme/palette-revision";
import { useLocalSearchParams, useRouter } from "expo-router";
import { useRef, useState } from "react";
import { AddScreenView } from "@/components/add-screen-view";
import type { SetupMode } from "@/components/add-screen-view-types";
import { useBleSetup } from "@/lib/use-ble-setup";
import { parseSetupLink, usePairing } from "@/lib/use-pairing";

/**
 * Adding a screen, in one sheet. Opened from the + bubble (iOS) or the Setup
 * tab (Android):
 *
 * - over Bluetooth by default: bring the phone close, compare a code (or
 *   none, for a screen the organization is expecting), then Wi-Fi;
 * - from the "screen nearby" notification (`/add-screen?ble=<radio id>`),
 *   straight to that screen;
 * - from the TV's setup QR code (nexiq://setup?ssid=…&psk=…&pin=…,
 *   redirected here by `+native-intent.tsx`), over its setup network, which
 *   is also "Set Up Another Way".
 */
export default function AddScreenSheet() {
  usePaletteRevision();
  const router = useRouter();
  const params = useLocalSearchParams();
  // Read once: the link starts the flow, and later renders don't restart it.
  const [link] = useState(() => parseSetupLink(params));
  const [nearby] = useState(() => {
    const v = params.ble;
    return (Array.isArray(v) ? v[0] : v)?.trim() || null;
  });
  const pairing = usePairing(link);
  const ble = useBleSetup(nearby, { scan: !link });
  const [mode, setMode] = useState<SetupMode>(() =>
    link || !ble.available ? "wifi" : "ble",
  );
  const changeMode = (next: SetupMode) => {
    if (next === mode) return;
    if (next === "wifi") ble.cancel();
    else void ble.find();
    setMode(next);
  };
  // A sheet is dismissed, not popped: `back()` from it doesn't close it.
  // Once only: Android's sheet also reports its own dismissal after closing,
  // and a second pop has nothing to pop ("POP … not handled").
  const closed = useRef(false);
  const close = () => {
    if (closed.current) return;
    closed.current = true;
    if (router.canDismiss()) router.dismiss();
    else router.back();
  };
  // Each platform draws its own; on iOS Metro resolves this to
  // `components/ios/add-screen-view.tsx`.
  return (
    <AddScreenView
      pairing={pairing}
      ble={ble}
      mode={mode}
      onModeChange={changeMode}
      onClose={close}
      onViewScreen={(id) => {
        close();
        router.push({ pathname: "/(app)/device/[id]", params: { id } });
      }}
    />
  );
}
