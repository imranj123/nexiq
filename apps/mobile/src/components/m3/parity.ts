import type * as Android from "./index.android";
import type * as Fallback from "./index";
import type * as Ios from "@/components/ios/m3";
import type * as AndroidFields from "./fields.android";
import type * as FallbackFields from "./fields";
import type * as IosFields from "@/components/ios/m3/fields";

/**
 * Compile-time guard that both kit variants export the same surface.
 *
 * Screens import `@/components/m3`, which TypeScript resolves to the React
 * Native file — it has no idea Metro swaps in `index.android.tsx` on device.
 * So an export present in one file and missing from the other typechecks
 * cleanly and then fails at runtime with "Element type is invalid", on device
 * only, on whichever screen happened to use it.
 *
 * `AssertNever` fails to compile when either difference is non-empty, which
 * turns that into an error here instead.
 */
type AssertNever<T extends never> = T;

type MissingFromAndroid = Exclude<keyof typeof Fallback, keyof typeof Android>;
type MissingFromFallback = Exclude<keyof typeof Android, keyof typeof Fallback>;

export type AndroidKitIsComplete = AssertNever<MissingFromAndroid>;
export type FallbackKitIsComplete = AssertNever<MissingFromFallback>;

// iOS draws the kit with SwiftUI from `components/ios/m3`, which Metro swaps in
// on iOS (see metro.config.js) — so the same guard covers it, and the fields.
type MissingFromIos = Exclude<keyof typeof Fallback, keyof typeof Ios>;
type ExtraInIos = Exclude<keyof typeof Ios, keyof typeof Fallback>;
export type IosKitIsComplete = AssertNever<MissingFromIos>;
export type IosKitHasNoExtras = AssertNever<ExtraInIos>;

type FieldsMissingFromAndroid = Exclude<
  keyof typeof FallbackFields,
  keyof typeof AndroidFields
>;
type FieldsMissingFromIos = Exclude<
  keyof typeof FallbackFields,
  keyof typeof IosFields
>;
export type AndroidFieldsAreComplete = AssertNever<FieldsMissingFromAndroid>;
export type IosFieldsAreComplete = AssertNever<FieldsMissingFromIos>;

// Every other iOS component mirrors a shared path the same way; each pair must
// export the same names, or iOS gets `undefined` where the screen expected one.
type SameExports<A, B> = Exclude<keyof A, keyof B> | Exclude<keyof B, keyof A>;
export type IosNavigationThemeMatches = AssertNever<
  SameExports<
    typeof import("@/components/navigation-theme"),
    typeof import("@/components/ios/navigation-theme")
  >
>;
export type IosRemoteSheetMatches = AssertNever<
  SameExports<
    typeof import("@/components/remote-sheet"),
    typeof import("@/components/ios/remote-sheet")
  >
>;
export type IosFleetListMatches = AssertNever<
  SameExports<
    typeof import("@/components/fleet-list"),
    typeof import("@/components/ios/fleet-list")
  >
>;
export type IosAppTabsMatch = AssertNever<
  SameExports<
    typeof import("@/components/app-tabs"),
    typeof import("@/components/ios/app-tabs")
  >
>;
export type IosLoginViewMatches = AssertNever<
  SameExports<
    typeof import("@/components/login-view"),
    typeof import("@/components/ios/login-view")
  >
>;
export type IosDeviceDetailViewMatches = AssertNever<
  SameExports<
    typeof import("@/components/device-detail-view"),
    typeof import("@/components/ios/device-detail-view")
  >
>;
export type IosVenueButtonMatches = AssertNever<
  SameExports<
    typeof import("@/components/venue-button"),
    typeof import("@/components/ios/venue-button")
  >
>;
export type IosFleetWidgetMatches = AssertNever<
  SameExports<
    typeof import("@/components/fleet-widget"),
    typeof import("@/components/ios/fleet-widget")
  >
>;
export type IosReportsViewMatches = AssertNever<
  SameExports<
    typeof import("@/components/reports-view"),
    typeof import("@/components/ios/reports-view")
  >
>;
export type IosContentViewMatches = AssertNever<
  SameExports<
    typeof import("@/components/content-view"),
    typeof import("@/components/ios/content-view")
  >
>;
export type IosApprovalsViewMatches = AssertNever<
  SameExports<
    typeof import("@/components/approvals-view"),
    typeof import("@/components/ios/approvals-view")
  >
>;
export type IosOnboardingViewMatches = AssertNever<
  SameExports<
    typeof import("@/components/onboarding-view"),
    typeof import("@/components/ios/onboarding-view")
  >
>;
export type IosMoreViewMatches = AssertNever<
  SameExports<
    typeof import("@/components/more-view"),
    typeof import("@/components/ios/more-view")
  >
>;
export type IosBillingViewMatches = AssertNever<
  SameExports<typeof import("@/components/billing-view"), typeof import("@/components/ios/billing-view")>
>;
export type IosBillingHistoryViewMatches = AssertNever<
  SameExports<typeof import("@/components/billing-history-view"), typeof import("@/components/ios/billing-history-view")>
>;
export type IosSetupHubViewMatches = AssertNever<
  SameExports<
    typeof import("@/components/setup-hub-view"),
    typeof import("@/components/ios/setup-hub-view")
  >
>;
export type IosAddScreenViewMatches = AssertNever<
  SameExports<
    typeof import("@/components/add-screen-view"),
    typeof import("@/components/ios/add-screen-view")
  >
>;
export type IosWifiChangeViewMatches = AssertNever<
  SameExports<typeof import("@/components/wifi-change-view"), typeof import("@/components/ios/wifi-change-view")>
>;

export type IosFleetSignalMatches = AssertNever<SameExports<typeof import("@/components/fleet-signal"), typeof import("@/components/ios/fleet-signal")>>;


export type IosDeviceUpdateViewMatches = AssertNever<SameExports<typeof import("@/components/device-update-view"), typeof import("@/components/ios/device-update-view")>>;

export type IosLayoutEditorViewMatches = AssertNever<SameExports<typeof import("@/components/layout-editor-view"), typeof import("@/components/ios/layout-editor-view")>>;

export type IosLayoutsViewMatches = AssertNever<SameExports<typeof import("@/components/layouts-view"), typeof import("@/components/ios/layouts-view")>>;

export type IosMenuDetailViewMatches = AssertNever<SameExports<typeof import("@/components/menu-detail-view"), typeof import("@/components/ios/menu-detail-view")>>;

export type IosMenusViewMatches = AssertNever<SameExports<typeof import("@/components/menus-view"), typeof import("@/components/ios/menus-view")>>;

export type IosPlaylistEditorViewMatches = AssertNever<SameExports<typeof import("@/components/playlist-editor-view"), typeof import("@/components/ios/playlist-editor-view")>>;

export type IosPlaylistsViewMatches = AssertNever<SameExports<typeof import("@/components/playlists-view"), typeof import("@/components/ios/playlists-view")>>;

export type IosSideloadViewMatches = AssertNever<SameExports<typeof import("@/components/sideload-view"), typeof import("@/components/ios/sideload-view")>>;

export type IosUpdateHistoryViewMatches = AssertNever<SameExports<typeof import("@/components/update-history-view"), typeof import("@/components/ios/update-history-view")>>;

export type IosUptimeViewMatches = AssertNever<SameExports<typeof import("@/components/uptime-view"), typeof import("@/components/ios/uptime-view")>>;
