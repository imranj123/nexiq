# Native iOS polish implementation

Spec: `../specs/2026-10-01-native-ios-polish.md`. Preserve existing workflows and
Android visuals. One Conventional Commit per verified task, explicit staged paths.

- [x] Haptic semantics: versioned Android mappings, distinct iOS impacts, long press,
  deduplication and single-owner refresh. 17 focused haptic tests pass; typecheck passes.
- [x] Adaptive iOS foundation: neutral palette, opaque cards, full-width hit regions,
  shared accessibility handling and native numeric motion. Typecheck, accessibility subscription test and palette check pass; simulator confirms opaque neutral surfaces.
- [x] Fleet: themed SwiftUI Liquid Glass summary, rich full-width lone-device card, adaptive card pairs for larger fleets. Simulator and typecheck pass; neutral page background retained.
- [x] More: compact account and native grouped tools/settings. All seven destinations and native back buttons verified after cold launch; appearance sheet and permission-dependent nearby control preserved.
- [x] Device/Reports: themed glass summaries, compact grouped controls/assignments and accessible charts. Simulator confirms adaptive stat cards, readable network address and native back swipe; existing update/report tests pass.
- [x] Forms/sheets/motion: native springs, selection transitions, transient feedback,
  keyboard-scrollable authentication/setup, larger setup detents, and background/focus
  gating. Full motion remains enabled normally. Native sign-in and sheet checks pass.
- [x] Live appearance: subscribe every iOS palette reader with `usePalette()`. Mounted
  Hosts/cards/captions update together and preserve drafts; regression test passes.
- [x] Full-row controls: Software Update and Remote now include blank space in their
  SwiftUI hit regions. Center taps, update history and sheet dismissal verified.
- [x] User outcomes: feedback only after successful/failed user operations. Outcome, refresh and pairing tests pass (35 focused cases).
- [x] Final local verification: TypeScript, full Jest suite, palette scope, native signed
  build and simulator checks. Screenshots/motion captured; limitations recorded below.

## Status and deviations

Initial inspection: tracked files clean; unrelated `.agents/` and `skills-lock.json`
remain untracked. Running simulator: iPhone 18 Pro, iOS 27.0.

Owner refinement during implementation: preserve a custom NEXIQ dashboard, built
with SwiftUI native elements, interactive Liquid Glass and iOS motion. An attempted
Settings-style Fleet was rejected as losing app identity; replace it with the
custom SwiftUI dashboard. More's settings remain native grouped sections.


## Verification record

- iPhone 18 Pro, iOS 27.0: signed Debug native build succeeds; installed and launched.
  Demo sign-in restored with explicit owner authorization. Authentication fields and
  setup actions remain reachable above the keyboard; no provisioning commands sent.
- Fleet filters, native refresh, tabs, venue control, native menus, title collapse,
  interactive back swipe, appearance sheet, Remote sheet and setup dismissal checked.
  All seven More destinations open and return via native Back after a cold launch.
  Software Update and Update History remain readily accessible.
- Light/dark changes propagate live. Accessibility-extra-large text wraps, stacks
  cards and scrolls; simulator restored to its original `large` text size.
  Reduce Motion stayed OFF throughout, following the owner's explicit direction.
- Offline Fleet, filtered-empty Fleet, empty Approvals, compact single-screen report,
  and update history inspected. Haptic tests cover native mappings, older Android
  fallbacks, background suppression, deduplication, outcomes and callback identity.
  Upload regressions cover cancellation, partial completion and retry outcomes.
- Physical haptic feel is pending: an Android Pixel 6 Pro was available earlier,
  but no Android device is connected for this final audit; no physical iPhone is available.
- iOS 26 runtime validation is pending: only iOS 27 is installed. Existing native
  iOS 26 availability guards remain in place.
- Reduce Transparency runtime verification remains pending: its simulator Settings
  switch did not change after physical taps and is absent from the accessibility
  tree. No motion settings changed. Opaque fallback and live preference subscription
  are covered in Jest; default glass is visually verified in both appearances.
- React Native DevTools showed development warnings about multiple Linking schemes
  and SDK animation listeners; no product JS error was observed.

No dependencies or API changes. Unrelated `.agents/` and `skills-lock.json` remain
untouched. Final evidence is saved in the task's `native-ios` visualization folder.


## Reference-led refinement

- [x] Shared SwiftUI rows/cards/fields: compact SF icon tiles, usable full-row targets,
  metadata width, clear native grouped hierarchy and accessibility layout.
- [x] Content: media-led preview cards, adaptive text and native selection/context menus.
- [x] Software Update: branded native overview with compact reported metadata;
  existing progress, release notes, installation actions and history remain intact.
- [x] Inspect reachable routes and editors/sheets on iOS 27; changed-area checks pass,
  captures updated, and unavailable states recorded below.


## Approved theme audit — 2026-10-01

- [x] Preserve the owner's new color wash, glass summaries and grouped More design.
- [x] Fix Software Update's missing icon import and misleading phase/unsupported
  text; show the checked time, target version and truthful offline delivery options.
- [x] Preserve Material 3 outside the permitted Software Update restructure;
  compare extracted shared views with their original route JSX and build Android JS.
- [x] Restore Add Screen as a detached glass bubble, deduplicate its presentation,
  and cancel promotion retries after unmount. Signed simulator build succeeds.
- [x] Give Remote a scrollable large sheet; compact its controls so the title and
  bottom actions fit inside the safe area, including access to overflow content.
- [x] Expand grouped-row hit regions, honor Reduce Transparency in grouped plates,
  disable busy/read-only editor controls, and retain persistent retry actions.
- [x] Stop the color wash while unfocused/backgrounded; add lifecycle regression
  coverage. Normal motion and native transitions remain enabled.
- [x] Add export parity guards for all ten new iOS screen mirrors.
- [x] Finish the fresh-build visual pass: More, Fleet, Device, Remote, menu detail,
  layout/playlist editors, Software Update, history, and setup; save screenshots
  and a 68-second recording of native navigation, refresh, and sheet dismissal.
- [x] Commit the reviewed tasks and push the current branch: foundation `112c116`,
  Software Update `9272ba4`, tools/editors `dfddda4`; remote push verified.

Checks so far: TypeScript passes; 31 Jest suites / 133 tests pass; palette scope
passes; signed iOS 27 build succeeds; Android Metro bundle resolves. No Android
native implementation, palette, or Material 3 kit files changed in this audit.
Shared view extraction retains the existing Android rows, badges, pagination,
filters, actions and callbacks. Software Update is the sole visual exception.
Android device validation is pending: `adb devices` currently lists no device.
Physical iPhone haptics and iOS 26 runtime validation remain unavailable. No new
dependencies, API changes, data publication or destructive demo operations.

Final audit findings: Remote's fixed-size controls overflowed its sheet; the large
scrollable sheet now keeps the title and bottom actions reachable. Error feedback
now wraps within a bounded glass card and presents a readable connection message.
An initial Fleet fetch failure no longer implies an empty fleet or zero online
screens. Layout preview taps now open the editor exactly once, with native Back
returning directly to Layouts.

Final checks: TypeScript and palette scope pass; 31 Jest suites / 133 tests pass;
signed native build succeeds. Lint has no errors; remaining warnings are documented
React Compiler diagnostics and existing duplicate imports. Android JS resolves
through Metro; physical Android appearance and tactile checks remain pending.
The simulator was restored to its current Light appearance and original large
text size; Reduce Motion remained OFF. More rows expand and scroll at
accessibility-extra-large text; the system navigation subtitle truncates visually
while its full accessibility label is retained.

Fresh runtime verification does not cover nonempty approvals, a real update
installation/sideload, or a new authentication/onboarding session. These require
additional demo data or hardware; authentication/onboarding were reviewed and
previously exercised. Reduce Transparency and iOS 26 runtime checks remain pending
as recorded above. Newer login-view/login-route and hardware workspace edits are
excluded from this audit's commits, alongside .agents/ and skills-lock.json.

Evidence: `native-ios/more.png`, `more-light.png`, `more-large-text.png`,
`fleet.png`, `remote.png`, `menu-detail.png`, `layout-editor.png`,
`playlist-editor.png`, `rename-keyboard.png`, `software.png`,
`update-history.png`, `setup.png`, `connection-error.png` and
`native-motion.mp4` in the task visualization folder. The rename capture verifies
the native alert/input and dismissal; the simulator's software keyboard was
hidden by its connected hardware keyboard in that final capture.


## Follow-up: white transition backdrop

- [x] Reproduce the bright strip around rounded native push/pop snapshots on iOS 27.
- [x] Match the navigator theme and UIKit root/window backdrop to the live iOS
  palette, using installed Expo Router/SystemUI APIs. Android retains its existing
  navigator configuration; native animations and interactive back stay enabled.
- [x] Add regression coverage for dark/light container colors, root background
  synchronization, draft retention and unchanged Android behavior.
- [x] Verify fresh-runtime dark transitions: white strip reproduced in 8 frames
  before the fix and absent in every frame after it (bottom 20pt at 30fps).
  Push, Back and interactive swipe-back remain native. TypeScript/palette checks
  pass; 32 suites / 135 tests pass; new files lint clean. Android Metro bundle
  resolves the unchanged passthrough; no native binary/dependency changes.
- [x] Commit and push the follow-up fix: `fc13cd4`, remote push confirmed.
  Light transition recording also inspected; simulator restored to Light.

Transition evidence: `transition-before.mp4`, `transition-final.mp4` and
`transition-light.mp4` and `transition-checks.log` in the existing task visualization folder.
