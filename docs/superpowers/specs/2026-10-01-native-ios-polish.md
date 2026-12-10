# Native iOS polish and purposeful mobile haptics

Approved by Arshad on 2026-10-01. Audience: NEXIQ operators using the mobile app.

## Objective and success criteria

Blend NEXIQ summary cards with Apple's native navigation, grouped settings, forms,
menus and sheets. Routine content uses opaque adaptive surfaces, SF typography and
restrained orange accents. A lone Fleet device uses a rich full-width card; larger
fleets retain adaptive pairs, stacking at large text sizes. More's tools become
grouped navigation rows. Existing destinations, APIs, pairing and live refresh survive.
Native springs communicate state changes with full motion in normal use, as
explicitly requested by the owner. Accessibility handling follows the device
preference only; decorative work stops offscreen. Reduce Transparency has an opaque fallback. Haptics distinguish
selection, action, refresh, long press and actual user-initiated outcomes; Android
visuals are unchanged. One iOS pull produces one native haptic.

## Stack, structure and style

Expo SDK 58 preview, React Native 0.88 rc, SwiftUI via @expo/ui on iOS, Compose on
Android. iOS components live exclusively in `apps/mobile/src/components/ios/`;
shared logic stays in `src/lib/`, tests beside their area in `__tests__/`.
Keep existing long-line TSX style and shared kit export parity. iOS React views
subscribe with `usePalette()`; read roles and Host schemes from that local snapshot
so compiled components update together without losing drafts.

## Commands and testing

From `apps/mobile`: `npx tsc --noEmit`, `npm test -- --ci`,
`node scripts/check-palette-scope.mjs`, `npm run lint`, `npx expo run:ios`.
Use focused Jest tests for feedback behavior and accessibility subscriptions. Verify
SwiftUI on the running iPhone 18 Pro / iOS 27 simulator using AXe screenshots and
gestures. Inspect light/dark, accessibility text, reduced motion/transparency,
navigation, keyboard, refresh, sheets and empty/error states. Physical iPhone and
Android haptic feel requires hardware; report missing hardware honestly. Keep
iOS 26 availability guards; verify that runtime if available.

## Boundaries

- Always: preserve workflows and unrelated work; use native controls; verify on device.
- Ask first: new dependencies, API/schema changes or altered security permissions.
- Never: imitate Material on iOS, change Android visuals, emit success for failed work,
  claim physical feedback was validated in a simulator, or overwrite unrelated work.

No open product questions. Chosen direction (reaffirmed during implementation): custom NEXIQ dashboard using
SwiftUI native elements and real Liquid Glass, with system grouped settings.
An all-Form Fleet was rejected for losing the app identity. Blended system + branded cards, expressive
purposeful feedback on both platforms, no new dependencies.


## Owner references — 2026-10-01 refinement

Use the supplied Apple Home and Screen Time images as structural evidence:
compact continuous cards, SF icon tiles, readable grouped metadata, media-led
thumbnails, segmented controls and native inset sheets. NEXIQ's jobs, data,
orange tint, navigation and native Liquid Glass remain its own. Apply the common
row/field/card language to every iOS route; preserve Android's current rendering.
Updates keep honest reported versions/progress and existing actions; do not add
switches or bulk actions that the API does not support. Content preserves folders,
selection order and native context menus while making previews more prominent.
Full motion remains enabled normally. Native availability guards are retained.


## Accepted theme and final review — 2026-10-01

The owner updated and approved the animated blurred orange/purple/blue background,
translucent content plates, colored SF symbol tiles, and the More screen's grouped
Tools panel. Preserve this theme throughout iOS. Full native motion stays enabled;
only system accessibility preferences and screen/app lifecycle suspend decoration.
Android retains its existing Material 3 presentation. The owner explicitly permits
Software Update to adopt the same status → OS identity → release/progress → history
structure while retaining Android controls. Commit and push the reviewed work to
the existing branch; exclude unrelated skill installation files.


### Navigation backdrop follow-up

Native iOS push/pop and interactive back must reveal the selected app background
around rounded transition snapshots, without a default white strip. The native
navigator theme and root/window color follow live appearance changes without
resetting routes or drafts. Android's navigator and all native motion are retained.
