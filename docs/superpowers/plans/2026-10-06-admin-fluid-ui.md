# Admin console — fluid, Apple-style interface on shadcn/ui

## Context

The web consoles (`apps/admin`: org and platform) are shadcn/ui on Tailwind v4 with our own tokens
(`src/styles/globals.css`). There are 99 page and component files, but the look comes from a small
layer: 30 primitives in `src/components/ui/` and a dozen shared components (`app-shell`,
`page-header`, `stat-card`, `connected-list`, `data-table`, `empty-state`, …).

Motion today is tw-animate-css's fixed-duration fade/zoom on overlays, `transition-all` on buttons
and a press scale on primary buttons only. Nothing tracks velocity, nothing is interruptible, and
reduced motion and transparency aren't handled.

**Goal:** apply Apple's interface principles (WWDC _Designing Fluid Interfaces_ and _The Details of
UI Typography_, translated for the web) and **keep shadcn/ui**:

- immediate response;
- interruptible motion that starts from where things are;
- springs over fixed curves;
- materials and depth;
- size-specific typography;
- full reduced-motion, reduced-transparency and more-contrast support.

## Decisions

- **Change the system, not the pages.** The work goes into tokens, `components/ui/*` and the
  shared components, so all 99 files change together and page diffs stay small. The shadcn APIs
  (props, `data-slot`s, variants) don't change.
- **CSS first.** Presses, hovers, enter and exit use CSS: transitions with spring easing curves
  (CSS `linear()` generated from damping and response) and `@starting-style`. There is no runtime
  cost, the work runs on the compositor, and it is CSP-safe. CSS transitions re-target from the
  current value, so hover and press are interruptible.
- **Springs in JS only where a gesture drives the motion:**
  - the mobile navigation sheet: drag to dismiss, with velocity handed off and momentum projected;
  - drag-and-drop reorder: dnd-kit already, with a spring drop.

  This is a small hand-written spring (`src/lib/spring.ts`, about 60 lines), not a new
  dependency. It writes `element.style.transform` through the CSSOM, which our
  `style-src 'self' 'nonce-…'` allows, as dnd-kit already shows.

- **Spring presets:**

  | Preset             | Damping | Response | Used for                                   |
  | ------------------ | ------- | -------- | ------------------------------------------ |
  | `--spring-default` | 1.0     | 0.35s    | Most UI                                    |
  | `--spring-snappy`  | 1.0     | 0.2s     | Press and hover                            |
  | `--spring-bouncy`  | 0.8     | 0.3s     | Only after a flick: sheet and drag release |

- **Keep the brand.** IBM Plex Sans, the NEXIQ orange and the OKLCH palette stay. Typography gets
  size-specific tracking and leading tokens, not a new face.
- **Spatial consistency:**
  - popovers, menus, selects and tooltips scale from their trigger (Radix's
    `--radix-*-transform-origin`);
  - sheets leave the way they came;
  - dialogs rise from slightly below and go back the same way.

## Tasks

### Phase 1 — Foundations (`globals.css`, `lib/spring.ts`)

- [x] 1.1 **Motion tokens:**
  - spring curves as `linear()` (default, snappy and bouncy) with their durations;
  - `--ease-out-quick` for colour changes;
  - one `@media (prefers-reduced-motion: reduce)` that turns moves and scales into short
    cross-fades.
- [x] 1.2 **Typography tokens:**
  - display, title, heading, body and caption sizes, each with matched tracking (negative large,
    slightly positive small) and leading (tight large, loose body);
  - `font-optical-sizing: auto`;
  - tabular figures stay.
- [x] 1.3 **Materials:**
  - `.material-chrome` (bars), `.material-popover` (menus, popovers) and `.material-thick`
    (sheets, dialogs), each a translucent background with backdrop blur and saturation and a light
    top edge;
  - a heavier shadow for bigger surfaces;
  - `prefers-reduced-transparency` makes them solid;
  - `prefers-contrast: more` gives solid surfaces with a defined border.
- [x] 1.4 **Scroll edge effect:** a utility that fades content under sticky chrome, replacing hard
      `border-b` dividers.
- [x] 1.5 **`lib/spring.ts`:**
  - `springTo(el, prop, target, {damping, response, velocity})`, which starts from the live value,
    re-targets carrying velocity, and returns cancel;
  - `project(velocity, rate)`, Apple's projection;
  - `rubberband(overshoot, dimension)`;
  - unit tests.

### Phase 2 — Primitives (`components/ui/*`)

- [x] 2.1 **Button.**
  - Feedback on pointer-down for every variant: scale 0.97 with a snappy spring.
  - Transition only `transform`, `background-color`, `box-shadow` and `color`, not `all`.
  - Hit area padding for `icon-sm`.
- [x] 2.2 **Dialog and AlertDialog.**
  - `material-thick` surface over a dimming scrim, with the background scaled back slightly.
  - Enter: a spring from 96% scale and 8px below. Exit: the same path in reverse.
- [x] 2.3 **Sheet.**
  - Spring slide from its side, out the same way.
  - Mobile drag to dismiss: 1:1 tracking with the grab offset, rubber-banding past open, a release
    that projects momentum and decides by velocity sign, and a bouncy spring.
- [x] 2.4 **Popover, DropdownMenu, Select, Tooltip and Command.**
  - Grow from the trigger origin on a spring, with the `material-popover` surface.
  - Items highlight with no delay.
- [x] 2.5 **Tabs, ToggleGroup and Switch.**
  - The active indicator glides between items, not jumping.
  - The switch thumb springs, and a press stretches it slightly.
- [x] 2.6 **Card.** Interactive cards (links and buttons) press like buttons. Static cards are
      unchanged.
- [x] 2.7 **Toast.**
  - Enters from its edge and swipes away with velocity.
  - Status, success, warning and error tones.
- [x] 2.8 **Skeleton and Progress.**
  - A gentle shimmer, static under reduced motion.
  - Progress eases to new values rather than jumping.

### Phase 3 — Shell and shared components

- [x] 3.1 **App shell.**
  - The header becomes `material-chrome` with the scroll edge effect instead of `border-b`.
  - The sidebar's active item has a pill that glides to the new route.
  - Page content cross-fades on route change, with no slide, so the shell feels fixed.
- [x] 3.2 **PageHeader and StatCard.** Display and title type tokens, and hierarchy from weight,
      size and leading.
- [x] 3.3 **ConnectedList and DataTable.**
  - Rows highlight on press.
  - Clickable rows get a hysteresis-friendly hit area and keyboard focus rings.
- [x] 3.4 **EmptyState and errors.**
  - Clear wayfinding: where you are and what to do next.
  - Specific action labels.
- [x] 3.5 **Drag reorder** (playlists, layouts, menu canvas).
  - Lift on grab with scale and shadow.
  - Neighbours make room on the default spring.
  - Drop on a bouncy spring from the release velocity.

### Phase 4 — Verify

- [x] 4.1 Run `npx tsc -b`, `npx eslint`, `npx vitest run`, `npx prettier --check` and
      `npm run build` (bundle checks).
- [ ] 4.2 **Browser pass** (`browser-testing-with-devtools`):
  - pages: org dashboard, displays, playlists, billing and the platform plans page;
  - modes: light and dark, phone width, reduced motion, reduced transparency and more contrast;
  - no CSP violations in the console.
- [ ] 4.3 **Frame check.** Slow-motion review of the sheet, dialog and drag in the Performance
      panel: no layout thrash, only `transform` and `opacity` animate.

## Out of scope

- The mobile app, which has its own platform-native UI.
- New features, and changes to page information architecture.

## Status and deviations

- **Phase 1 is done.**
  - Spring curves are sampled from the exact solution into `linear()`. The bouncy curve peaks at
    1.5% overshoot, as damping 0.8 should.
  - `lib/spring.ts` steps with the closed-form solution, not numerical integration. A first Euler
    version damped the bounce to 0.9%, which the tests caught. It is exact at any frame rate.
- **Phase 2 is done.**
  - Overlays use the materials, and their entry runs on a spring (`motion-overlay`).
  - Exits stay short ease-out keyframes, because Radix waits for an exit *animation*, and they
    retrace the entry path.
  - The gliding pill (`lib/use-glide.ts`) covers tabs and single-choice toggle groups. The 2
    multi-select groups keep a highlight per item.
  - Drag to dismiss (`lib/use-drag-dismiss.ts`) is for touch and pen only. A mouse has the close
    button and Escape.
- **Phase 3 is done.** Deviations:
  - **Row presses.** Rows highlight on press with no scaling: they sit in a shared rounded list,
    where a scale looks broken. The highlight lands instantly and fades on release.
  - **Drag reorder.** This is the playlist list only. The layout editor and the menu canvas place
    things freely and don't reorder, so they're unchanged.
  - **Drop spring.** A drop settles on the default spring, not the bouncy one. dnd-kit uses one
    transition for neighbours and the drop, and neighbours shouldn't bounce.
- **Phase 4, partly done.**
  - **4.1 passes:** `tsc`; `eslint` (no new warnings); `vitest` (191 tests); `prettier`; `vite build`.
  - **4.2 browser pass:** done in Chrome via Playwright, against the local cloud.
  - **Confirmed in that pass:**
    - the nav pill glides (8px → 27.7px at 90ms → 168px);
    - buttons scale to 0.97 on pointer-down;
    - the header's fade edge is hidden at the top and shows once scrolled;
    - the phone navigation sheet opens over the scrim;
    - reduced motion zeroes the entry scale;
    - light and dark both render, and the console is clean apart from the expected
      signed-out 401.
  - **Still open in 4.2:**
    - CSP isn't enforced by the Vite dev server, so CSP needs the cloud-served build. The JS
      motion only writes `element.style` through the CSSOM, which `style-src` allows.
    - Reduced transparency can't be emulated by Playwright; check it by hand.
  - **4.3** (the slow-motion Performance-panel review) is still to do.
- **Review round 1** (feedback on the running console):
  - **Contrast softened, hues kept.** Dark background 0.16 → 0.2, ink 0.965 → 0.92, orange
    chroma 0.18 → 0.16. Light uses Apple's grouped grey (0.975) with softer ink (0.24). Text
    selection is tinted, not solid.
  - **Wide screens.** The content cap is 1680px, up from 1280px (`max-w-7xl`), which left wide
    empty margins.
  - **Phone drawer.** It was content-width, because the portaled sheet never got
    `--sidebar-width`. It is now `min(85vw, 22rem)` with 44pt rows and body-size text.
  - **Sign-in.**
    - The split brand panel is gone. One centred sheet (`material-thick`) sits under the app icon
      over a faint brand glow, with larger fields, and it rises in on a spring.
    - All auth pages share it: login, simple pages, the org picker and signup.
  - **Touch hit areas.** Icon buttons reach 44pt on coarse pointers, invisibly.
- **Review round 2: sign-in.**
  - **The mark.** It stands on its own, without the tile, with a soft warm glow.
  - **The backdrop.**
    - Four blurred fields of warm colour drift on unrelated 23–37s cycles. Only `transform`
      animates, and each field is blurred once.
    - A fine grain (an inline SVG; the CSP allows `data:` images) removes the banding.
    - Reduced motion holds it still, which the browser pass confirmed.
  - **The entrance.** The mark, the title, the sheet and the footer rise in 70ms apart.
- **Review round 3: palette.**
  - **The palette.** Color Hunt's orange and black: cream `#faf3e1`, sand `#f5e7c6`, orange
    `#ff6d1f` and charcoal `#222222`. It is one of the most-liked in that tag (2,875 likes).
  - **Light:** cream page, cream-white cards, sand for quiet surfaces, charcoal ink.
  - **Dark:** charcoal page, dimmed cream ink at 12.2:1, against about 17:1 for pure white on
    black.
  - **Orange fills** carry charcoal text (5.65:1). White on this orange is 2.82:1, under AA.
  - **Orange as text on cream** uses `--primary-ink` (`#c2470a`, 4.52:1). Every pairing passes
    AA.
- **Review round 4.**
  - **Light mode.** The cream page, sand sidebar and cream cards blurred together. Now the page
    is a near-neutral off-white (`#f7f6f3`) with white cards, and the cream is only a warm
    accent: Apple's light-mode relationship, matching dark. All pairings pass AA.
  - **Sign-up in steps:** you, the organization, a plan (only when there's a choice), then a
    review with Edit links and the terms.
    - Steps slide in from the side they lead to, and capsules show where you are.
    - Focus moves to the step's first field after Continue or Back. There's no `autoFocus`
      (jsx-a11y).
    - New test: Back keeps what was typed.
  - **Setup checklist.**
    - A progress ring with "1/4" replaces the bar.
    - Steps are hairline-divided rows, each with a tinted icon, a title and a one-line hint.
    - The next step is marked "Up next", and done steps get a green check with no
      strikethrough.
  - **Stats.**
    - `StatGroup` puts related numbers on one surface with hairline dividers, on all 5 pages.
    - Icons are tinted, and a tone means status only: Online is green, Offline is amber when
      above 0.
