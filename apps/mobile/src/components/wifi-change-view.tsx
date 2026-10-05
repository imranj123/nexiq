import { Redirect } from "expo-router";
import type { WifiChangeViewProps } from "./wifi-change-view-types";

/**
 * Changing Wi-Fi is drawn natively: a bottom sheet on Android
 * (`wifi-change-view.android.tsx`), a card on iOS
 * (`ios/wifi-change-view.tsx`). The web has no Bluetooth; should anything
 * open it there, it goes back to the fleet.
 */
export function WifiChangeView(_props: WifiChangeViewProps) {
  return <Redirect href="/(app)/(tabs)/(fleet)" />;
}
