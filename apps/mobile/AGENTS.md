# NEXIQ mobile — agent guide

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

## Expo HAS CHANGED

Read the exact versioned docs at https://docs.expo.dev/versions/v58.0.0/ before
writing any code. The app is on the SDK 58 preview (React Native 0.88 rc), so
`.npmrc` sets `legacy-peer-deps`: peer ranges like `"0.86 - 0.88"` exclude
prereleases. Remove it once react-native 0.88 is final.

---

## The one thing to understand first

**Each platform draws the kit natively.** Screens are built from one kit,
`@/components/m3`, and each platform answers in its own design language:

- **Android** — Jetpack Compose, Material 3 Expressive (`src/components/m3/*.android.tsx`).
- **iOS** — SwiftUI, Apple's HIG and Liquid Glass (`src/components/ios/`).

**Strict rule: every iOS component lives in `src/components/ios/`.** Never an
`.ios.tsx` beside a shared or Android file, and nothing iOS in `m3/`. The iOS
folder mirrors the paths it replaces (`ios/m3/index.tsx` for `m3/index.tsx`,
`ios/login-view.tsx` for `login-view.tsx`), and `metro.config.js` resolves
`@/components/<path>` to `ios/<path>` on iOS when that file exists. Screens
import the shared path and never branch on platform. `parity.ts` checks that
each iOS mirror exports the same names as the file it replaces, so add every
new mirror there.
- **Web** — React Native layout, the fallback (`src/components/m3/index.tsx`).

iOS must never imitate Material, and Android never imitates iOS. See **iOS**
below for how the kit's Material-shaped vocabulary maps onto Apple controls.

This is deliberate, and it was arrived at the hard way: styling RN views to look
like Material 3 was rejected twice. The tell was pull-to-refresh — the Material
Expressive indicator only exists if the scroll container is Compose
(`PullToRefreshBox` + `LazyColumn`), so an RN `ScrollView` can never produce it
no matter how it is styled.

Do not reintroduce RN layout into a screen. Build from the kit.

---

## Building a screen

Every screen is an `M3Screen`. It owns the app bar, scrolling, pull-to-refresh,
and the bottom layers.

```tsx
<M3Screen
  title="Approvals"                    // large top app bar headline
  subtitle="Review publish requests"
  onBack={router.back}                 // shows the back affordance
  refreshing={refreshing}
  onRefresh={onRefresh}
  busy={saving || uploading}          // wavy indicator under the app bar
  snackbar={{ message: error, actionLabel: "Retry", onAction: load,
              onDismiss: () => setError("") }}
  sheet={<M3Picker … />}               // bottom sheets live here, not inline
  fab={<M3Fab label="New" icon={require("@/assets/icons/add.xml")} onPress={create} />}
  dialog={<M3Dialog … />}
  header={<>…</>}                      // pinned under the app bar
  footer={<>…</>}                      // pinned to the bottom
>
  {/* scrolling content */}
</M3Screen>
```

What pins and what scrolls:

- The **nav row** (back button) is always pinned.
- The **headline** scrolls with content, and the app bar picks the title up as
  it goes: once the headline is ~70% gone the bar fades a `titleLarge` copy in
  beside the back button, and hands it back at the top. That is a Material
  large top app bar collapsing, and `M3Screen` does it for every screen — there
  is nothing to opt into.
- Passing `header` pins the whole head instead, and only `children` scroll. The
  title never leaves, so the collapse is skipped. Use that for flows (login,
  onboarding), not for lists.
- `footer`, `fab` and `snackbar` are all pinned, and they stack in Material's
  order: **snackbar above FAB above footer**. Each measures the layer below it
  with `onSizeChanged`, so nothing is hardcoded — a taller footer just works.

### Kit components

From `@/components/m3`:

| | |
|---|---|
| `M3Screen` | the scaffold above |
| `M3Row` | one row of a connected group — `index`/`count` drive the shape |
| `M3Section` | group label, primary-coloured |
| `M3Button` | filled / outlined / error, 56dp pill |
| `M3SubmitButton` | collapses into a circular loader while its promise runs |
| `M3Fab` / `M3FabMenu` | primary action; the menu opens into related actions |
| `M3Banner` | **terminal** error — the screen has no content without it |
| `M3Loading` | Material loading indicator, for use *inside* a screen |
| `M3Empty` | placeholder with icon, centred |
| `M3Stat` / `M3StatRow` / `M3Meter` | numbers and progress |
| `M3Chip` / `M3ChipRow` | filter chips |
| `M3Dialog` | Material dialog; pass via the `dialog` slot |
| `M3PickerRow` / `M3Picker` | a value and the searchable sheet that changes it |
| `M3Thumb` | 56dp leading thumbnail for list rows |
| `M3HeroCarousel` / `M3Steps` | shape-clipped hero + step indicator |
| `M3ZonePreview` | scale drawing of a layout's zones |

From `@/components/m3/fields`: `M3Field`, `M3CodeField` (OTP-style).
From `@/components/m3/use-refresh`: `useRefresh(load)`.

### Connected list groups

The signature Expressive list shape. Rows in a run share one object: large outer
corners, tight inner ones. `M3Row` does it from its position:

```tsx
{items.map((item, index) => (
  <M3Row key={item.id} index={index} count={items.length} title={item.name} />
))}
```

---

## Rules that are easy to get wrong

### 1. Every kit component needs all three variants

`index.android.tsx` (Compose), `index.tsx` (React Native fallback) **and** the
iOS kit in `src/components/ios/m3/`.

Screens import `@/components/m3`, which TypeScript resolves to `index.tsx` — it
has no idea Metro substitutes `index.android.tsx` on device. An export present
in one file and missing from the other typechecks cleanly and then crashes at
runtime with *"Element type is invalid … got: undefined"*, on device only.

`src/components/m3/parity.ts` turns that into a compile error, for all three
variants and for `fields`. It is types only
and imported by nothing — do not delete it, and do not silence it by editing the
assertion. If it fails, the export really is missing.

### 2. Colours come from the palette, never the old constants

```ts
import { palette } from "@/theme/material";   // ✅ Material You, wallpaper-derived
import { colors } from "@/constants/colors";  // ❌ legacy, being retired
```

The palette is real Material You: `getMaterialColors({ scheme: "dark" })`, so on
Android 12+ it follows the device wallpaper. Always pair a container role with
its matching `on` role (`primaryContainer` → `onPrimaryContainer`); that pairing
is what keeps contrast passing.

The one deliberate exception is **online/offline**, which keeps a fixed green
outside the palette — an offline screen must never read as fine because someone's
wallpaper is green.

**Read every role at render time.** The wallpaper can change while the app is
running, so a colour captured in a module body keeps whatever it was at app
start:

```ts
const CONTAINER = palette.surfaceContainer;              // ❌ frozen at import
const styles = StyleSheet.create({ bar: { backgroundColor: palette.background } });  // ❌ same

function itemColors() { return { container: palette.surfaceContainer }; }  // ✅
<View style={[styles.bar, { backgroundColor: palette.background }]} />      // ✅
```

The symptom is a screen that half-changes — the bar stays on the old accent
while the content follows the new one — and `tsc` cannot see it, so it has its
own check:

```bash
node scripts/check-palette-scope.mjs
```

`src/theme/material.android.ts` keeps `palette`'s object identity stable and
writes new roles *into* it (`refreshPalette`), which is what lets 200-odd
existing reads pick up a change without being touched.

**Following a theme change.** `MainActivity` declares `assetsPaths` in `configChanges` — the resource-overlay
change a Material You colour change arrives as — so Android hands it over
*without recreating the activity*. The JS context survives, and nothing would
re-read the palette on its own.

`useSystemPalette()` re-reads on foreground (changing the colour means leaving
for Settings). `PaletteRevisionContext` and `usePaletteRevision()` subscribe
mounted route layouts and native kit views to those changes. Navigation keeps
its identity so routes, scroll position and entered drafts survive. Never key
or remount a navigator to propagate colours.

**SwiftUI colours must subscribe through `usePalette()`.** In every iOS React
component that reads colours or a Host scheme, use a local `const palette =
usePalette()` and `colorScheme={palette.scheme}`. React Compiler can cache reads
from the mutable global palette even when a parent follows its revision; that
leaves content on the old scheme while the native header changes. Pass the local
palette into colour helpers. The mounted-card regression test also checks that
appearance updates preserve drafts without remounting.

**Navigation motion belongs to the native stack.** Push/pop uses platform
defaults in the app, auth and onboarding stacks. Do not add whole-page scale,
fade or delayed `beforeRemove` handlers to `M3Screen`. Android transparent modal
routes that host a Compose `ModalBottomSheet` disable only the outer route's
animation, leaving the native sheet responsible for its own motion.

### 3. Errors: snackbar vs banner

- **Transient** (a load failed, an action failed) → `snackbar` slot.
- **Terminal** (the screen has nothing to show — "Screen not found") →
  `M3Banner`. A snackbar would fade out and leave a blank page.

Never use a raw `Alert.alert`. Use the `dialog` slot with `M3Dialog`. The only
survivor is `Alert.prompt` on iOS in Approvals, which collects a rejection note —
Compose dialogs have no text input.

### 4. Primary actions go in a FAB, not at the end of the scroll

If a screen's main action is "add / create / save", it belongs in `fab`. Two
related actions use `M3FabMenu`. A destructive primary action (Reboot) uses
`tone="error"` and keeps its confirmation dialog.

### 5. Loading indicators

`M3Loading` is for use *inside* a screen. The `Loading` export in
`@/components/ui` wraps itself in its own `Host` and can only be used outside a
Compose tree (the root splash). Nesting it inside `M3Screen` silently degrades.

`useRefresh(load)` holds the refresh indicator for a minimum duration. Without
it a local API responds in ~60ms and the indicator vanishes before it registers,
which reads as "refresh is broken".

The Expressive pull-to-refresh look — content easing down to make room for the
indicator — is **not** what `PullToRefreshBox` does on its own. Material3 draws
the indicator *over* the content and translates only itself, and exposes no pull
progress through `@expo/ui`. So `M3Screen` translates the list itself
(`REFRESH_SHIFT`) and lifts the indicator into the gap
(`REFRESH_INDICATOR_LIFT`); the step is driven by `refreshing`, so it happens
when the pull triggers rather than tracking the finger. The two constants are a
pair — shrink one and the indicator lands on the headline.

### 6. Long choices are a picker, and the sheet goes in the `sheet` slot

Any list of options that comes from the server grows without limit, so it is an
`M3PickerRow` in the content and an `M3Picker` in `M3Screen`'s **`sheet`** slot:

```tsx
<M3PickerRow label="Layout" value={current?.label} placeholder="Not set"
             onPress={() => setPicking("layout")} />
…
sheet={<M3Picker visible={picking === "layout"} title="Assign a layout"
                 options={layoutOptions} value={device.layout_id ?? null}
                 onChange={(id) => void assign({ layout_id: id })}
                 onDismiss={() => setPicking(null)} />}
```

**Never render the sheet inline beside its row.** `LazyColumn` keys its items by
position and has no stable keys, so adding or removing *any* sibling rebuilds
the composition of everything below it — and that takes an open sheet with it.
Screens toggle rows constantly (`{hasTelemetry ? … : null}` on the device screen
adds four), and the keyboard does it too, since `adjustResize` shrinks the
viewport when the search field focuses. The `sheet` slot sits in an eager
`Column`, so it lives as long as the screen — the same reason `dialog` is there.

`value` is required, and `null` is a real choice ("None" clears an assignment) —
which is why a sheet that picks what to *create* rather than what *is* needs a
sentinel id, or its "Blank" row shows a tick. Search appears on its own once the
list is long enough to need it.

### 7. `busy` is the screen's only progress signal

`busy` draws an indeterminate wavy indicator under the app bar. It is
indeterminate because `fetch` reports no upload progress. Media uploads are
the exception: they go in parts, so the library's snackbar counts the parts
that have arrived ("Uploading 2 files · 45%"). It is held for a beat after the
work finishes, for the same reason `useRefresh` holds the refresh indicator:
against the local cloud an assignment resolves in ~60ms and the bar would come
and go unseen.

Adopting it means **removing** what it replaces — an inline `M3Loading`, a FAB
relabelled to "Saving…", a button's `loading`. Two signals for one action is
worse than either alone.

### 8. The app bar reads scroll from layout, not from a scroll event

`LazyColumn` exposes no scroll offset, so the collapse is driven by
`onGloballyPositioned`: the nav row reports its bottom edge, the headline
reports its top, and the gap between them is how far the list has travelled.

Measure the *gap*, never the headline alone — pull-to-refresh pushes the
headline down, and a headline-only measurement reads that as a phantom scroll
and collapses the bar while the user is pulling. The handler runs every frame,
so it must stay a comparison that feeds `setCollapsed` with the same value
(React bails out) rather than anything that allocates or re-renders.

The reference line is the **top of the scroll viewport**, not the bottom of the
app bar. They coincide today, but measuring the viewport is what makes the
collapse immune to anything inserted between the bar and the list — the busy
indicator, or a banner added later.

The bar's **height comes from its content**, never a fixed value: a tab screen
with no back button and an expanded headline is just the status-bar inset, so
nothing empty sits above the title. The back button and the collapsed title each
carry `BAR_HEIGHT` themselves, and `animateContentSize()` on the row turns the
title's arrival into a grow rather than a jump. Giving the row a fixed height
instead puts a dead 48dp band above every tab screen's headline.

---

## Android card screens

Fleet, Device, Reports, Approvals, Content and More follow the same layouts
as iOS, drawn in Material 3 Expressive from `m3/cards.android.tsx`:

- `Card`: `tone="hero"` is the primary container, `tonal` the secondary one.
  Corners are extra-large (32dp). It takes `onPress` and `onLongPress`.
- `CardPair`: two `half` cards side by side.
- `IconBlob`: an icon in an Expressive shape (cookie, clover, burst, sunny,
  puffy), where iOS uses a plain circle.
- `BigValue`, `StatusPill`, `Ticks`, `CardHeading`.

The large top app bar, Expressive pull-to-refresh, FABs, dialogs, picker
sheets and wallpaper colours all stay. Each screen is a `<name>.android.tsx`
beside its shared view, so iOS and web are untouched.

- `Grow` (`weight(1)`) only works inside a `CardRow`. In a card's column,
  `weight` takes a share of the height, and the text collapses to nothing.
- **Setup is an action on Android too.** Its tab press is cancelled
  (`listeners.tabPress` in `app-tabs.tsx`) and pushes `add-screen`. On
  Android that route is a `transparentModal` whose view draws a Compose
  `ModalBottomSheet` with the same Wi-Fi, then Pair, then done flow
  (`add-screen-view.android.tsx`, `usePairing`).
- A new `.android.tsx` isn't picked up by a running Metro. Edit the
  importing route once, or restart with `--clear`.

### SDK 58 native animation and haptic patches

`@expo/ui` 58.0.7 passes Android bridge `Dynamic` values into its animation resolver,
which expects Kotlin numbers/maps. Consequently `graphicsLayer` resolves to defaults:
translation/rotation stay at zero and alpha stays at one. The earlier device finding
looked like modifiers applying only once.

`patches/@expo+ui+58.0.7.patch` unwraps those values before resolving native animation.
It also seeds icons from the memory cache on their first composition, preventing
cached icons from flashing blank when revisiting screens. Android autolinking must
keep `buildFromSource: ["expo-ui"]` (the native project name); the precompiled AAR
ignores source patches. Verify the build actually executes Expo UI compilation.

Fleet uses native interpolation with a target change every 6.4 seconds. Wait for
nonzero card measurements before mounting stars: animating existing zero positions
to measured ones creates an unwanted stream from the top-left corner. Respect reduced
motion and stop target updates while unfocused or in the background. Existing carousel
spin still uses its tested JS/remount implementation; changing it needs device testing.

`expo-haptics` needs no patch: since 58.0.3 the published package runs
`performHapticsAsync` on the main queue, which Android's `View.performHapticFeedback`
needs (check this again before pinning an older version). The shared helper uses semantic platform effects,
suppresses duplicates/background feedback and respects native haptic settings.


## Icons

Material Symbols, converted to Android vector drawables:

```bash
node scripts/add-icon.mjs wifi_off inbox      # -> assets/icons/wifi_off.xml, inbox.xml
node scripts/add-icon.mjs monitor --fill      # -> assets/icons/monitor_fill.xml
```

Then `require("@/assets/icons/wifi_off.xml")`. `metro.config.js` adds `xml` to
`assetExts`; without that the require fails.

Do not hand-write these or paste raw SVG. `@expo/ui`'s XML parser:

- ignores `<group>` transforms, so the `0 -960 960 960` viewBox has to be baked
  into the path data (the script does this);
- treats an **initial lowercase `m`** as absolute per the SVG spec — miss that
  and the icon draws off-canvas, invisible;
- requires an explicit `android:fillColor`, or the path renders as nothing.

Compose's image loader handles `file`, `content`, `http(s)` and `res` — **not
`data:`**. Uploads no longer make `data:` URIs (they go to storage in parts,
`src/lib/media-upload.ts`), but media from older builds still has them, so
route them through `toPreviewUri()` in `src/lib/media-preview.ts`, which caches
them to disk first. Videos show the thumbnail the cloud makes
(`thumbnail_url`).

---

## Launch

Two screens run back to back, and they're meant to look like one: the
system splash, then the app's own `M3Launch` while the session resolves. Both
show the **plain mark, with no glow**, on every platform. The glow that used
to be painted into the splash icon came out as a halo under Android's round
mask, and iOS never wanted it.

1. **The system splash:** a platform window. The background is a single
   colour and the icon is masked to a 192dp circle on Android, so nothing
   animates. It follows the *phone's* light/dark setting, not the app's theme
   choice, because it's drawn before the app runs.
2. **`M3Launch`:** ours. The same mark on the same ground, in the app's
   appearance (`splash-icon.png` in dark, `splash-icon-light.png` in light).

`splash-icon.png` / `splash-icon-light.png` come from
`scripts/make-app-icon.mjs`, with the mark at `radiusRatio 0.286` of the 1024
canvas and `imageWidth: 176` in `app.json`, which keeps it inside the mask.
Regenerate with `node scripts/make-app-icon.mjs --only splash-icon.png` (and
`splash-icon-light.png`), then `npx expo prebuild` for each platform. Never
write `android/app/src/main/res/**` directly; prebuild owns it.

**The iOS icon is an Icon Composer bundle**, `assets/nexiq.icon` (`ios.icon` in
`app.json`). Open it in Icon Composer to change the fill, glass, opacity or
appearance variants; iOS renders its layer as Liquid Glass and derives the
dark, clear and tinted icons from it. Its one layer, `Assets/mark.png`, is the
ink cookie with the mark cut out, drawn by the same script from the same
geometry as the Android icon:

```bash
node scripts/make-app-icon.mjs --only ../nexiq.icon/Assets/mark.png   # ~20s
```

The icon is compiled into the app at build time, so a change needs a native
rebuild (`npx expo run:ios`), not a reload.

---

## Environments and builds

`app.config.ts` builds on `app.json` for one of three installs, picked by
`APP_ENV`:

| `APP_ENV` | Name | Bundle id | Cloud |
|---|---|---|---|
| `development` (default) | NEXIQ Dev | `app.nexiq.mobile.dev` | `http://127.0.0.1:8787`, or `NEXIQ_CLOUD_URL` |
| `preview` | NEXIQ Preview | `app.nexiq.mobile.preview` | staging |
| `production` | NEXIQ | `app.nexiq.mobile` | production |

- **Builds and updates.** `eas.json` has a profile per environment. Over-the-air updates use
  `runtimeVersion: fingerprint`, so an update only reaches binaries with the same native code. They
  are on when `EAS_PROJECT_ID` is set. Releasing is in `docs/runbooks/mobile-release.md`.
- **Several installs on one phone.** Development builds also answer `nexiq-dev://`, and `expo run`
  opens the longest scheme, so it launches the Dev install and not another NEXIQ app that claims
  `nexiq://`. A debug build from before the split (package `app.nexiq.mobile`, lacking
  `expo-updates` and `expo-application`) opened instead and failed with "Cannot find native module
  'ExpoUpdates'": `adb uninstall app.nexiq.mobile`. iOS picks the scheme both native projects share,
  so it follows once `ios/` is prebuilt again.
- **Plain HTTP.** Only the setup network's `192.168.4.1` is allowed. On Android this comes from a
  network security config written by `modules/nexiq-wifi/app.plugin.js`. Development builds allow
  plain HTTP everywhere, because they load from Metro.
- **Prereleases.** `npm run check:prerelease` fails while any direct dependency is a prerelease
  (today: the SDK 58 preview). Production releases run it; development and preview builds don't.

## Navigation

```
src/app/(app)/_layout.tsx          Stack — pushed screens, including layouts/*
src/app/(app)/(tabs)/_layout.tsx   renders AppTabs — components/app-tabs.tsx
                                   (Compose NavigationBar) or, on iOS,
                                   components/ios/app-tabs.tsx (native tabs)
src/app/(app)/(tabs)/(fleet)/      Fleet — its own Stack
src/app/(app)/(tabs)/setup/        Setup — its own Stack
src/app/(app)/(tabs)/more/         More — its own Stack
```

Every tab is a stack because iOS native tabs carry no navigation bar; the
stack is what gives the tab its large title. Stacks share
`stackScreenOptions()` from `src/components/stack-options.ts`, and each tab's
root screen uses `tabRootOptions(title)`, which on iOS puts the venue's bubble
(`ios/venue-button.tsx`) at the leading edge of the bar. A new tab needs it too.

Don't nest a stack just to hold header options. The root of a nested stack gets
no back button on iOS (that is why `layouts/` lives directly in `(app)`).

A screen reached from More must be a **Stack** screen. Declaring it as a hidden
tab (`href: null`) means navigating to it only switches tabs — there is no stack
to pop, so Back silently falls through to the first tab.

The gate in `src/app/_layout.tsx` decides only when someone must **enter** auth
or onboarding. Leaving onboarding belongs to the onboarding flow, which knows
whether the operator asked to land on Setup. A redirect in the gate races that.

React Navigation headers are disabled on Android because each screen draws its
own app bar; leaving one on gives two titles. On iOS the header is the native
navigation bar and `M3Screen` gives it the title — see **iOS**.

---

## iOS

The iOS kit is SwiftUI through `@expo/ui/swift-ui`. Every screen is still an
`M3Screen`; the kit translates.

### How the kit maps onto iOS

| Kit | iOS |
|---|---|
| `M3Screen` | `Form` (inset grouped) under the native **large-title** nav bar |
| `M3Section` | a `Form` `Section` header |
| `M3Row` / `M3PickerRow` | list rows; tappable rows get a chevron |
| `M3Button` | Liquid Glass button — `glassProminent` primary, `glass` secondary |
| `fab` (`M3Fab` / `M3FabMenu`) | toolbar item / pull-down menu (`Stack.Toolbar`) |
| `fab` with `tone="error"` | a red destructive row at the foot of the list |
| `snackbar` | a floating Liquid Glass capsule above the bottom edge |
| `M3Picker` | a sheet with a checkmarked list, sized to its rows (`pickerDetents`) |
| `M3Empty` | `ContentUnavailableView` |
| `M3Stat` | `LabeledContent` — label and value, the Settings way |
| `M3Chip*` / Fleet filter | glass buttons / a segmented `Picker` |
| `M3Dialog` | system alert |
| `busy` | a spinner at the nav bar's trailing edge |
| `refreshing` / `onRefresh` | the module's pull-to-refresh (below), spinner in the bar's centre |

Screens hand the kit a flat run of children. `M3Screen` splits it into
`Section`s at each `M3Section`, and also wherever it changes between **card**
rows and **floating** parts (buttons, page dots, empty states). A section never
holds both, or a floating button takes the card's rounded corners with it.

Children of an iOS `M3Screen` must be kit components or SwiftUI views. A raw
React Native view has to be wrapped in `RNHostView` (the kit does this for
photos, thumbnails and the zone drawing). That is why `fleet-list` has an
iOS mirror.

When a screen needs a layout of its own on iOS (sign-in does), split the route
into state and a view: the route keeps the logic and renders
`@/components/<name>-view`, and the two views share a props type
(`login-view-types.ts`).

### Card screens

Fleet, Device details and Reports don't use the grouped-list kit on iOS. They're drawn
in the NEXIQ card language from `ios/surfaces.tsx`: `CardPage` (native large
title, a SwiftUI scroll view, pull-to-refresh, the glass toast), `Card` /
`CardPair` (warm cards with continuous 28pt corners; `tone="hero"` is the dark
headline card), `BigValue` (a large figure with a small unit), `IconBubble`,
`StatusPill`. New iOS screens that follow the design reference build from
these, and keep system chrome for actions: toolbar menus (`Stack.Toolbar.Menu`),
native pull-downs for choices, and system alerts for confirmations and renames.
Pieces shared by the kit and these screens live in `ios/shared.tsx`, because
`ios/m3` may export only the kit's own names.

Reports reads `/v1/reports/uptime`, which the Go cloud computes from each
screen's latest session in the last 24 hours (telemetry `uptime_sec`, online
state, `last_seen`). There is no stored history yet, so it isn't an
accumulation of every session. `/v1/reports/plays` reports zero until players
send proof-of-play events. The screen says so rather than drawing made-up
numbers.

On the dark hero card, quiet fills are a white veil (`#ffffff1f`), not a
palette grey, which reads light-on-light in the light appearance. A pill that
sits on a card is built from the text colours (`onSurface` fill,
`surfaceContainer` text), so it inverts its card in both appearances.

### The Setup bubble

Setup sits in the separate Liquid Glass bubble at the trailing end of the tab
bar, like Search in News. react-native-screens builds its tab bar with the
legacy `viewControllers` API, which can't produce that bubble, so
`modules/nexiq-tab-bubble` rebuilds the bar with UIKit's `UITab` API around the
same view controllers once it exists. It also forwards UIKit's tab-based
delegate callbacks to react-native-screens' own, so selection and JS state are
unchanged. Two things it depends on:

- The bubble needs a `UISearchTab` **with `automaticallyActivatesSearch = true`**.
  A plain `UISearchTab`, or the legacy search system item (`role="search"`),
  stays inside the bar.
- The module finds the tab by its **title** ("Setup"), so keep the trigger's
  label and the `promoteTabToBubble` call in `ios/app-tabs.tsx` in step. UIKit
  always places the bubble on the trailing side.

### The large title needs three things

It took a while to find these, so keep them together:

1. **A transparent bar** (`headerTransparent` in `stackScreenOptions`). iOS 26+
   hangs the large title *inside the list's scroll view*, under the bar. Any
   bar background paints over it and the title silently disappears.
2. **`ScrollEdgeLink`** (`modules/nexiq-scroll-edge`) beside the `Host`.
   UIKit collapses the title from the view controller's *content scroll
   view*, and react-native-screens only registers React Native scroll views.
   The module finds the scroll view SwiftUI created and registers it, for
   every edge, on every container up to the tab bar controller. It also sets
   the bar's native **subtitle** (iOS 26+), which react-native-screens has no
   option for: `CardPage`'s `subtitle` prop, e.g. Fleet's
   "Main Venue · Updated just now".
3. **`scrollContentBackground("hidden")`** on the `Form`, for the same reason
   as 1: SwiftUI paints the list background inside the scroll view.

`headerLargeTitleStyle` needs its own colour; it doesn't inherit the inline
title's.

**The tab bar re-expanding at the end of a short list is not a bug.** On a list
only a little taller than the screen (More), the minimised Liquid Glass tab bar
expands again when the list bounces at its end. UIKit only keeps the bar
minimised when content "significantly exceeds the screen height" (Apple DTS,
developer.apple.com/forums/thread/809945), and there is no public API to change
it. It was chased once, and the owner chose to keep the system behavior. Long
lists minimise and stay minimised.

Nor is **the bar staying minimised on a slow scroll back up**: it re-expands
only on a quick upward flick. That is UIKit's `onScrollDown` minimise
behaviour, identical with the Setup bubble module switched off. The only levers
are `minimizeBehavior` (`never` / `automatic`), not the sensitivity.

### Pull-to-refresh is the module's, not SwiftUI's

SwiftUI's `refreshable` shows nothing and never fires here. With a large title,
UIKit moves the scroll view's `UIRefreshControl` into the navigation bar (the
legacy placement), while iOS 26 draws the large title inside the scroll view;
the control ends up in a part of the bar that never shows and is never pulled.
Re-parenting or reassigning the control doesn't work either (zero width, or a
crash).

So `ScrollEdgeLink` owns it: pass `onRefresh` and `refreshing`. It watches the
linked scroll view's offset, fades a system `UIActivityIndicatorView` in at the
**centre of the nav bar** (empty while the large title shows) as the list is
pulled, and at 90pt — while the finger is still down, as the system does —
fires `onRefresh` once with a light haptic. The spinner keeps going while
`refreshing` is true. `CardPage` and the iOS `M3Screen` wire both props; do not
add `refreshable` back.

Two dead ends:

- **Holding the list open** (bumping `contentInset.top`, as `UIRefreshControl`
  does) fights SwiftUI, which owns that inset and resets it: the list ends up
  shifted.
- **A `Stack.Toolbar` spinner on the right** is dropped when the screen already
  has a right toolbar item (Fleet's filter).

When testing with AXe, pull with `axe drag` (a real move sequence). Hand-rolled
`axe touch --down` sequences don't produce a proper pan and give misleading
results.

### Content, Approvals and Onboarding views

These follow the Reports pattern: a thin route, a shared view that uses the
Material kit (`content-view.tsx`, `approvals-view.tsx`, `onboarding-view.tsx`),
and an iOS mirror under `components/ios/`, each with a `parity.ts` guard.

- **Content** is two routes, `content/index` (the top level) and
  `content/[folder]`, over one hook, `useMediaLibrary(folderId)`: folders,
  uploads into the current folder, move, delete, and playlist creation. The
  cloud keeps folders at `/v1/folders`. An asset names its folder in
  `folder_id`. Deleting a folder moves its contents to the top level, never
  deletes them. On iOS, a long press on a card is its context menu, and
  **New Playlist…** switches the grid to picking in play order.
- **Approvals** separates Pending from History (a segmented control on iOS,
  chips on Android). Approve/reject records `reviewer`, `decided_at` and an
  optional `review_note` on the server. The requester's `note` is separate.
- **`M3PromptDialog`** asks for one line of text: `Alert.prompt` on iOS, a
  Compose dialog with a field on Android. Pass `optional` when an empty answer
  is allowed.
- **Onboarding on iOS** is Apple's welcome-screen layout. The mark is the
  launch screen's own `SplashScreenLogo` asset (`Image assetName`): a hosted RN
  image was measured wrong and clipped. The page only scrolls when it doesn't
  fit (`useScrollGeometryChange` → `scrollDisabled`).

### + is an action: the Add Screen card

On iOS the tab bar's + bubble never selects its tab. It presents
`app/(app)/add-screen.tsx`, a partial-height form sheet (iOS 26 floats it inset,
with Liquid Glass, like the AirPods setup card). The card runs the whole flow
from `usePairing`:

1. **Connect.** A claim intent is minted while the phone is online. The app
   then joins the screen's NEXIQ-XXXX setup network itself (`modules/nexiq-wifi`)
   and opens a session with the PIN on the TV.
2. **Wi-Fi.** The screen is provisioned with the chosen network and the intent.
3. **Joining.** The phone leaves the setup network and follows the intent on
   the cloud until the screen is claimed.
4. **Done.**

The Pair step (the code in `CodeBoxes`) is only the fallback, for a screen
already online or a claim that didn't go through.

The TV's setup QR code (`nexiq://setup?ssid&psk&pin&device`) opens the same
sheet with everything filled in: `app/+native-intent.tsx` redirects it to
`/add-screen`.

`modules/nexiq-wifi` joins for this app only:
- Android: `WifiNetworkSpecifier` plus `bindProcessToNetwork`.
- iOS: `NEHotspotConfiguration` with `joinOnce`, using the entitlement its
  config plugin adds.

Without the module (web, or an old build), the person joins in Settings. The
Kotlin and Swift code is first compiled by an EAS build, so check it on a
device.

Making the bubble an action took three things in `nexiq-tab-bubble`. Each
alone still switched tabs:

- **Wrap `tabBarController:shouldSelectTab:`** so it answers no for the bubble
  and fires `onBubblePress`.
- **Drop `tabBar:didSelectItem:` for it.** react-native-screens switches tabs
  from the tab bar's own callback, whatever the delegate answered.
- **Don't use `NativeTabs.Trigger disabled`.** It doesn't reach the rebuilt
  bubble.

Card details that cost time:

- Close uses `router.dismiss()`: `back()` doesn't close a sheet.
- Buttons along the card's top edge get no taps, because that strip belongs
  to the sheet's drag gesture. The corner buttons live inside the scroll view.
- A text-only SwiftUI button takes taps only on its glyphs. Give it a
  full-width, 44pt frame with a rectangular `contentShape`.
- A glass button given only `systemImage` draws the circle without the glyph.
  Pass the symbol as an `Image` child.
- Local player requests time out (6s reads, 20s writes). Off the player's
  network, the address otherwise hangs for over a minute.

### Native themed surfaces

Keep NEXIQ's custom dashboard hierarchy in SwiftUI. Fleet, Device and Reports
use continuous rounded cards, SF typography and NEXIQ orange. Use real Liquid
Glass for their summary surfaces and controls, with opaque adaptive content
cards on a neutral background. Do not add page-wide peach glows or turn Fleet
into a generic Settings list. More and forms use native inset-grouped sections.

Read accessibility preferences through `useAccessibilityPreferences`: normal
motion keeps native springs and stack transitions; Reduce Motion follows the
system preference. Reduced Transparency uses an opaque summary/toast fallback.
Decorative timers stop while backgrounded or unfocused. Native scroll owns iOS
refresh feedback; the shared hook must not duplicate its haptic.

`M3Screen` passes its subtitle to `ScrollEdgeLink`, like `CardPage`. Do not add
an extra Form section for it: that creates a large gap under the native title.

### Splash

No glow on either platform (see **Launch**). The simulator caches launch
screens; to see a change, reboot it.
`expo prebuild -p ios` regenerates the whole `ios/` folder, `Pods/` included,
so run `pod install` after it.

### Sheets fit their content

`M3Picker`'s sheet uses `pickerDetents`: one detent at the height of its rows
when they fit in half the screen (the theme picker's three rows), otherwise
half and large. A fixed `medium`/`large` pair left a short list floating over a
large empty sheet.

### Icons are SF Symbols

Screens still pass Android drawables (`require("@/assets/icons/x.xml")`).
`src/components/ios/symbols.ts` maps each file name to an SF Symbol. **Adding
an icon with `add-icon.mjs` means adding its symbol there too**; an unmapped
drawable falls back to a generic glyph.

### Appearance

`appearance.ts` also sets the window's interface style on iOS
(`Appearance.setColorScheme`). Sheets, alerts and bars are UIKit chrome that
follows the window, not our palette, so without it a Light app on a dark phone
presents dark sheets. `src/theme/material.ios.ts` fills the palette roles with
Apple's system colours, with NEXIQ orange as the tint (iOS only).

### Metro and new platform files

**Metro does not pick up a new platform file** (an iOS mirror, or an
`.android.tsx`) for an import it has already resolved. The app keeps loading
the old file, with no error. Restart Metro with `--clear`, or edit the
importing file once. A change to `metro.config.js` always needs a restart.

### Driving the simulator

Xcode 27 has no Simulator.app (Device Hub replaces it). Use AXe
(`brew install cameroncooke/axe/axe`). Taps need `--tap-style physical`, or the
floating tab bar and toolbar ignore them; coordinates are points (402×874 on an
iPhone 18 Pro), not screenshot pixels. Capture with `axe screenshot`:
`simctl io screenshot` can return a stale frame. `axe describe-ui` shows what is
really on screen.

---

## Lessons from device testing

- **Don't run `prettier --write` on this app's files.** It isn't Prettier-formatted (the admin web
  is): the formatter rewraps whole files and buries the change. Keep the house style of long lines.
- **Screens that show live state stay live** with `useLiveRefresh(load, ms)` (`src/lib/live-refresh.ts`):
  it reloads while the screen is on top and the app is in the foreground, never two loads at once.
  Fleet uses 15 s, a screen's page 10 s. A screen that only loads on mount goes stale.
- **A screen's telemetry** is read through `deviceHealth()` (`device-format.ts`), never its raw keys:
  nexiqd sends status and metrics messages, the simulator flat keys.
- **Updates** read through `describeUpdate()` and `src/lib/update-steps.ts` (the steps, the outcome,
  a sentence per error code). The Software Update page is `device-update/[id]`, the history `device-updates/[id]`.
  Device details keeps a compact entry; downloads, live progress, results and last successful
  check time belong on that page. Phone delivery can be available without cloud OTA capability.
- **A route that closes a sheet closes it once.** Android's `ModalBottomSheet` also reports its own
  dismissal, and a second pop fails ("POP … not handled by any navigator").
- **Driving the person's phone over adb:** read the screen first
  (`adb shell uiautomator dump`), and don't tap while they're using it. Screenshots are fine.

## Bluetooth to a screen you own (P14)

The remote and Change Wi-Fi reach a claimed screen over its owner service (`protocol/ble-setup.md`,
"Owner operations"): `src/lib/ble/owner.ts` finds it, `use-screen-link.ts` drives the remote, and
`use-wifi-change.ts` drives Change Wi-Fi.

- **Never make a person wait on Bluetooth.** The remote sends through the cloud until the screen is
  found. A press over Bluetooth waits 3 s, then the cloud carries it.
- **A screen serves one phone at a time.** Let the session go when the sheet closes, and after a
  minute idle.
- **Ask for the Bluetooth permission only on an explicit action** (setting a screen up, or Change
  Wi-Fi). The remote never asks; it uses Bluetooth only if the app already may.
- **Older screens.** No `ops` in Info means a P13 screen: no remote over Bluetooth, and a `wifi`
  that answers only once it has joined.
- **Sealing.** Wi-Fi through the cloud is sealed with `ble/seal.ts`, which must reproduce
  `protocol/wifi-seal/vectors.json` byte for byte (`hidden` only when true).

## Before saying it works

```bash
npx tsc --noEmit                    # must be 0 errors — parity.ts lives here
node scripts/check-palette-scope.mjs   # no colour frozen at import
npx expo start --dev-client         # then run it
```

TypeScript passing is **not** sufficient for anything Compose or SwiftUI. The two-file split,
Compose modifier ordering, and native icon/image loading all fail at runtime with
a clean typecheck. Run it on a device and look at the screen.

```bash
adb reverse tcp:8081 tcp:8081       # Metro
adb reverse tcp:8787 tcp:8788       # cloud API, if running on 8788
adb logcat -d -t 300 | grep -iE "ReactNativeJS|FATAL"
```

Note: `127.0.0.1:8787` may already be taken on this machine, which is why the
cloud server often runs on 8788 with the forward remapped:

```bash
NEXIQ_API_ADDR=:8788 task dev:cloud   # PowerShell: $env:NEXIQ_API_ADDR=":8788"
adb reverse tcp:8787 tcp:8788
```

A squatter bound to `127.0.0.1:8787` beats the cloud's `0.0.0.0:8787` for
loopback, so `adb reverse tcp:8787 tcp:8787` reaches *it* and the app reports
whatever that process says — the server looks down while it is running fine.
Compare `curl 127.0.0.1:8787` against `curl <lan-ip>:8787` to tell them apart.

**`npx expo run:android` re-adds `tcp:8787 → tcp:8787`**, so re-apply the remap
after every run, or the proxy quietly takes over again.

The local cloud is the Go control plane (`task dev:deps && task dev:seed &&
task dev:cloud` from the repo root; the Node dev shim is gone). The demo org is
`acme`: `owner@acme.test` / `nexiq-demo-password`, whose second factor is the
TOTP secret `JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP` (`oathtool --totp -b …` prints
the code). `seed-demo` also creates `admin@`, `publisher@`, `editor@` and
`viewer@acme.test` with the same password and no second factor. It enforces
real rules — you cannot approve your own submission, and each role is checked
— so sign in as `editor@acme.test` to submit test approvals.

---

## The iOS widget

iOS has its own widget, built with **`expo-widgets`** (SDK 58): Home Screen
small/medium/large and Lock Screen circular/rectangular/inline. The layout is
`src/components/ios/widgets/fleet-widget.tsx`, and the config plugin entry in
`app.json` points at it. It follows the Android widget's rules: the header
counts the whole fleet, the list follows the widget's status filter (an iOS 17
configuration, "Show: All / Online / Offline"), and the footer says how old the
snapshot is. The widget can't fetch on its own.

The Fleet screen feeds both widgets with one call, `publishFleetSnapshot` from
`@/components/fleet-widget`: Android's Glance widget there, and the iOS mirror
(`ios/fleet-widget.ts`) calls `FleetWidget.updateSnapshot` on iOS.

Rules for the layout function: it runs in the extension's own JavaScript
runtime (`'widget'` directive), so only `@expo/ui/swift-ui`, no hooks, no
async work, and **no module-level constants**. Declare everything inside the
function. It's shipped as source, and the runtime provides every
`@expo/ui/swift-ui` component and modifier under its **real name**, so never
alias an import: `background as bg` compiles, then fails in the widget with
"Can't find variable: bg".

**Every size has a fixed row budget:** medium shows 3 screen tiles, large a
2 × 3 grid of cards (offline screens first), then "+n more". A widget doesn't clip overflow at the bottom. SwiftUI centres the
content and pushes the header out of the top margin. So content is pinned
top-leading, every text is single-line with a small `minimumScaleFactor`, and a
new element needs room made for it in the budget. Check it by resizing the
widget with its corner handle in Home Screen edit mode (small → medium → large).

**`patches/expo-widgets+58.0.7.patch` is load-bearing.** The widget runtime
stubs React, and `@expo/ui` 58.0.7 calls `React.memo` at module load, so every
widget failed with "Could not create context for layout evaluation" until the
stub gained a pass-through `memo`. `postinstall` applies it. Remove it when
`expo-widgets` ships the fix, and check the embedded bundle loads first:

```bash
/System/Library/Frameworks/JavaScriptCore.framework/Versions/A/Helpers/jsc \
  ios/build/dd/Build/Products/Debug-iphonesimulator/NEXIQ.app/PlugIns/ExpoWidgetsTarget.appex/ExpoWidgets.bundle/ExpoWidgets.bundle
```

Silence (exit 0) means it evaluates. An exception there is exactly what the
widget shows as an error.

The app logs `Could not find an intent with identifier
FleetWidgetConfigurationAppIntent` when the widget is configured. That's
expected: the intent is compiled into the extension, not the app.

---

## The home-screen widget

`modules/nexiq-widget/` is a **local Expo module**, not part of `android/`.
That is the whole point: `android/` is generated, gitignored and wiped by
`npx expo prebuild --clean`, so native code cannot live there. A local module
is autolinked (`nativeModulesDir` defaults to `./modules`) and becomes a real
Android library subproject, so its `AndroidManifest.xml` and `res/` **merge**
into the app — which is how the widget `<receiver>` gets registered — and
Glance/Compose are enabled in that module only, never in `:app`.

Verified, not assumed: a clean prebuild deletes and regenerates `android/`, and
the module comes through byte-identical and still builds.

It is drawn with **Jetpack Glance**, which is `RemoteViews` — not Compose UI.
`glance-material3` is deliberately absent: it drags in `material3:1.5.0-alpha17`
and breaks at render against the Compose that `@expo/ui` puts on the classpath.
`GlanceTheme` alone already gives the wallpaper's dynamic colours.

### Sizing

`SizeMode.Responsive` with an explicit set of sizes, **not** `SizeMode.Exact`.
Exact reports the true dp — better arithmetic — but only produces a layout
*after* a resize commits, so the launcher stretches and crops the old one for
the whole drag. Responsive pre-builds every layout and swaps instantly.

The declared sizes must sit **under** what the launcher reports. This launcher
gives 179x198 for a 2x2 and 373x406 for a 4x4; a 180dp bucket misses the 2x2 by
one dp, and Glance then falls back to the *smallest* layout. Hence 170/270/360
against 190/290/390.

Two rules the layout must keep:

- **Labels are dropped only when a tile is too narrow to hold one** — never
  because the fleet is large. Running out of room means showing fewer screens
  and counting the rest in the footer. Deriving it from capacity instead makes
  a widget lose every label the moment it is dragged shorter.
- **Whatever the arithmetic reserves, the rows must also apply.** The header and
  footer carry explicit heights for this reason; letting the footer size itself
  while the grid budgeted less is what pushed the refresh icon off the card.

### Colour

The app's fixed online-green exception does **not** apply here. A widget tile
carries its state as accent-against-neutral — `primaryContainer` for live,
`surfaceVariant` for offline — so both move with the wallpaper and the contrast
survives every theme. A hand-picked grey is what does not: it lands within a
shade of `widgetBackground` and the tiles dissolve into the card.

### Per-widget settings

Each instance has its own status filter and optional set of screens, written by
`FleetWidgetConfigActivity` into **Glance's own state**
(`PreferencesGlanceStateDefinition`) and read with `currentState`. An empty
selection means "follow the whole fleet", so an unconfigured widget behaves
exactly as it always did and picks up new screens.

**Settings must live in Glance state, not in preferences of our own.** They did
at first, keyed by `appWidgetId`, and a save then applied at once, or thirty
seconds later, or only after the refresh button — because a Glance *session*
watches its own state and nothing else, so it noticed a change only when a
session happened to start. Reading them through `currentState` is what
subscribes the running session to them. This also retires the recycled-id
hazard: Glance keys state by `GlanceId` and deletes it with the widget, so there
is no `onDeleted` cleanup of ours to forget.

Two more rules that are not obvious:

- **The header counts the widget's scope, not its tiles.** An online-only
  widget reads "4 of 8 online" and lists four. Counting the tiles makes it read
  "4 of 4 online" forever.
- **Labels are dropped only when a tile is too narrow to hold one**, never
  because the fleet is large. That rule predates settings and still holds: a
  filter shrinks the list, it does not change the layout mode.

### Two things the widget cannot do

Both cost an afternoon; neither is worth rediscovering.

**A clickable's press highlight is rounded with `cornerRadius()`, nothing else.**
Glance inserts its own ripple for clickable elements and moves any background
image into a separate view behind them
(`NormalizeCompositionTreeKt.transformBackgroundImageAndActionRipple`), so a
`RippleDrawable` supplied as the background is never the view's background and
the flash stays square. `cornerRadius` sets outline clipping on the view Glance
ripples, which clips it. API 31+; below that the highlight is square.

**An icon in a widget cannot be animated.** Four mechanisms were tried on the
refresh glyph and none rotates it: `animated-rotate` on an `Image` (nothing
calls `start()`), a `ProgressBar` driving that same drawable through
`AndroidRemoteViews`, a twelve-frame `AnimationDrawable` of pre-rotated vectors,
and Glance's `CircularProgressIndicator` — which does animate, but draws a
generic ring rather than the glyph. The footer timestamp is the refresh signal.

The configuration screen is a Compose Material 3 **bottom sheet** —
`ModalBottomSheet` in a translucent Activity (`Theme.NexiqWidgetConfig`), so
the home screen and the widget being configured stay visible above it. The
status filter is a connected `ToggleButton` group
(`ButtonGroupDefaults.connectedLeading/Middle/TrailingButtonShapes`) and the
screen list uses the same connected-group corners as `M3Row`.

Those are **Expressive APIs, and every one of them is experimental opt-in** in
the `material3` alpha that `@expo/ui` pins. That is deliberate: a bump breaks
this file's *compile*, which is loud and local. The same is not true of the
Glance render path, which must never import `material3` at all — there a
version change fails at draw time as a grey "Problem loading widget" box with
nothing useful in logcat.

Saving holds the sheet open, showing a `LoadingIndicator`, until
`FleetWidget().update()` returns. Closing the sheet is therefore the signal
that the widget really changed; returning as soon as the settings were written
closed it over a widget still showing the old filter, which reads exactly like
the save was ignored.

The Activity is a `ComponentActivity`, so it draws edge to edge — content needs
`safeDrawingPadding()` or the title sits under the status bar.

**When verifying a widget change, wait for the right log line.** A redraw logs
`AppWidgetServiceImpl: Trying to notify widget update … id: N` when it *starts*
and `Worker result SUCCESS for … SessionWorker` when the new RemoteViews have
actually been handed over — which can be ~15s later. Screenshotting between the
two shows the *previous* render and reads exactly like a bug.

### What it does not do yet

It renders a snapshot the app writes on load (`setFleetSnapshot`). It cannot
fetch on its own, so **refresh only re-renders the cached snapshot**, and the
footer always says how old it is. Self-refresh needs the session token in
native code — see the plan.
