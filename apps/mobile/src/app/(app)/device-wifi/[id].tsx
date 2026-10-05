import { useEffect, useRef, useState } from "react";
import { useLocalSearchParams, useRouter } from "expo-router";
import { getDevice, type Device } from "@/lib/api";
import { useWifiChange } from "@/lib/use-wifi-change";
import { WifiChangeView } from "@/components/wifi-change-view";

/**
 * Changing a screen's Wi-Fi, in one sheet (P14), opened from the Wi-Fi row on
 * the screen's page. Over Bluetooth when the phone is close; through the
 * cloud, sealed to the screen, when it's online but not close. The view —
 * `@/components/wifi-change-view`, which Metro resolves per platform — owns
 * how it looks.
 */
export default function DeviceWifiSheet() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const router = useRouter();
  const [device, setDevice] = useState<Device | null>(null);
  const [loadError, setLoadError] = useState("");
  const wifi = useWifiChange(device);

  useEffect(() => {
    if (!id) return;
    getDevice(id)
      .then(setDevice)
      .catch((err: unknown) => setLoadError(err instanceof Error ? err.message : "Couldn't load the screen."));
  }, [id]);

  // Starts looking once the screen is known, once.
  const { start } = wifi;
  const started = useRef(false);
  useEffect(() => {
    if (!device || started.current) return;
    started.current = true;
    void start();
  }, [device, start]);

  // A sheet is dismissed, not popped; once only, as Android's sheet also
  // reports its own dismissal.
  const closed = useRef(false);
  const close = () => {
    if (closed.current) return;
    closed.current = true;
    wifi.cancel();
    if (router.canDismiss()) router.dismiss();
    else router.back();
  };

  return (
    <WifiChangeView
      wifi={wifi}
      screenName={device?.name || device?.id || "The screen"}
      loadError={loadError}
      onClose={close}
    />
  );
}
