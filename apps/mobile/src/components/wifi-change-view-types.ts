import type { WifiChange } from "@/lib/use-wifi-change";

/**
 * The Change Wi-Fi sheet's view (P14). The route owns the device and the
 * flow (`useWifiChange`); each platform draws it: a Material bottom sheet on
 * Android (`wifi-change-view.android.tsx`), a floating card on iOS
 * (`ios/wifi-change-view.tsx`).
 */
export interface WifiChangeViewProps {
  wifi: WifiChange;
  /** The screen's name, once loaded. */
  screenName: string;
  /** The screen couldn't be loaded. */
  loadError: string;
  onClose: () => void;
}

/** Where the person can change it themselves, at the TV. */
export const AT_THE_TV = "Or, at the TV, open Settings › Network › Set Up Wi-Fi Again.";
