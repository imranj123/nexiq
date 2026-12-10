# NEXIQ OS 1: the shell — design

Status: approved by the owner · 2026-10-22 · Owner: Arshad Aiyoob.
Decisions: ADR 0025 (the shell), ADR 0026 (OS majors). Plan: `../plans/2026-10-22-nexiq-shell.md`.
Mockups: https://claude.ai/artifact/4fVv8MprvuCZzteE1CmCG9 (Home, control strip, boot, Settings → Home,
About, focus look, the twelve Setup Assistant screens, six boot, power and update screens, and every
Settings page), drawn at 1280 × 720 for a 1080p panel.

## Objective

A screen that behaves like an Apple TV or Android TV box: the interface is the OS, from the first frame
after power-on to the last before power-off. Content plays unattended, and the remote opens a system
interface over it. Nothing an OS 0 screen does today is lost, and the screens people already know keep
their look and words.

Success means:

- Power-on to content with no black frame, no console text and no visible handover.
- Content failing shows a notice and recovers; Home, Settings and the remote keep working.
- A Pi 3 holds 60 fps through focus moves, page changes and the control strip over video.
- A developer adds a screen in one short file and sees it on a laptop; an agent previews it headlessly.

## Users

- **People in the venue** see content; staff use the remote occasionally.
- **The person setting a screen up** walks the Setup Assistant with the phone.
- **Developers and coding agents** write and check screens without a TV.

## Surfaces

| Surface | Behaviour |
|---|---|
| Boot | White mark on black, a thin open ring that turns (the activity indicator) under it, and "Powered by Difference Digital" at the foot. No progress bar, glow or OS label. U-Boot paints the ring's first frame; the shell turns it from that frame, so nothing jumps. The U-Boot still (`assets/brand/boot-splash`) is regenerated to match. The same ring is the one activity indicator everywhere (setup, Settings, notices); where progress is known (installing an update), a thin bar shows it. |
| Power and update | Black, like boot: the mark, the ring, and a short state title (18 px) under the ring; nothing else in the middle. Today's description and footnote run as one quiet line at the foot. Restarting; Shutting Down; Installing Update (the one screen with a progress bar: thin, no percentage); Restarting to finish the update; Finishing Update after the restart. Downloading and checking an update stay in Settings → System → Software Update. |
| Setup Assistant | Today's steps, paths and words (`setup_flow.dart`), on a near-black graphite background (a soft, neutral light from the top, Apple style; no colour) under one glass sheet. The black of boot lifts into it and the mark settles into the step's visual. A row of dots shows progress on the step-by-step path. Phone nearby: Bring Your Phone Close (ripples) → the 4-digit code in glass tiles → All Set, then content. Another way: chooser, Region and Language (a list with the choice focused), the setup network with its QR and credentials, Waiting for Wi-Fi, Update Available, Name This Display (the on-screen keyboard), Add This Display (code, expiry, QR), Welcome to NEXIQ. |
| Straight to content | A set-up screen goes from boot to content: the first content frame fades up from the mark, edge to edge. Content is never framed or placed inside a sheet; glass is only for system UI over it. |
| Home | Content keeps playing full screen; Home floats over it as frosted-glass sheets: a header (the screen's name, Wi-Fi, the time), a "Now playing" card (the top shelf: name, what's next, progress) and a dock of tiles (Now Playing, Network, Display, Updates, About, Settings). A soft gradient at top and bottom keeps the sheets legible on any content. Home on the remote opens it; Home again, or Now Playing, returns to content. |
| Control strip | Menu over content slides up a frosted strip: Wi-Fi, Name, Updates, Sleep, Restart, Settings. Content keeps playing under it. Back closes it. |
| Settings | Every page is a glass sheet on the right over the blurred content, with the page's icon in a glass tile on the left, a breadcrumb, and grouped rows (value and chevron on the right). Pages as today: Settings (General, Network, Account, Home, System; Sleep Now), General (Name, Region, Language; About), About, Network (Wi-Fi, Cloud; Set Up Wi-Fi Again), Wi-Fi, Account, System (Check for Update; Restart, Shut Down), Software Update, Name (the on-screen keyboard; Save in place of Done), Region, Language. The root's hint becomes "Back returns to what's playing." New page, **Home**: Show Home and Show Top Shelf (On or Off, set with OK, like every other row) and Tiles (choose and order). Where other pages show their icon, a live preview shows Home as the options change. With Home off, Home and Menu open the control strip only. |
| About | Name, Software "NEXIQ OS 1 (1.0.0)", Updates "From the NEXIQ app", Model, Serial number, Network; the mark and "NEXIQ OS 1" beside them. |
| Software Update, Power | Today's screens and words; the shell holds them through the restart and continues into the boot animation. |
| On-screen keyboard | Built for a remote across a room: a QWERTY grid of large keys in three rows (Delete at the end of the third), a bottom row of 123, Shift, a wide Space and Done. The focused key turns solid white. The name field sits large beside it, with one-press suggestions under it (Lobby, Menu Board, Window Display, Drive-Thru). |
| Busy | While content changes or restarts, content stays full screen and a small frosted-glass pill at the bottom right shows the turning ring and what is happening: "Updating content" over the playing content, "Restarting content" over its last frame, left as it was (never blurred or dimmed). Nothing else moves. |
| Notices | Identify, low power, "Updating content" and a new "Restarting content" sit over every surface. |
| Sleep | The display signal goes off; any key or the phone wakes it. |

Home preferences are set on the screen and, through the cloud, from the NEXIQ app and the admin web
(an additive field in the manifest's display settings; see the plan, Task 15b).

## Motion and focus

- **Focus:** the nearest item in the pressed direction, by geometry; lists and rows remember their last
  item.
- **Focused:** lift and shadow on a spring of about 350 ms; tiles tilt up to 6° toward the last
  direction pressed; a sheen crosses once. Rows scale 1.03, tiles 1.08.
- **Sharp text:** a focusable item is rasterised at its focused size and shown scaled down when
  unfocused. This replaces OS 0's "focus by fading, not scaling".
- **Reduced motion:** OS 0's behaviour (one size; pill and shadow fade over 180 ms).
- **Pages:** pages crossfade while opaque screens retain a backing throughout the handoff. System pages
  use a short spring entrance. Setup switches its opaque backing immediately to prevent overlapping
  outgoing and incoming text. It keeps its header and footer stationary; its content arrives in
  40 ms stages, with a 180 ms fade and a lightly damped spring (420 ms response, 0.80 damping).
- **First setup introduction:** after the boot handoff, an unconfigured device shows Get started.
  Lines bend continuously along their length as they cross both physical edges, each with its own
  travelling wave. They open into loops, gather into a radial formation, and trace the NEXIQ mark. The greeting stays fixed. After 8.4 seconds it opens phone setup; OK, Back or Home
  continues immediately. An active phone pairing preempts the introduction. Provisioned content
  bypasses it. Reduced motion shows the final mark and advances after 1.2 seconds.
- **Setup activity:** discovery and connection share softly framed display/phone artwork with the introduction’s
  travelling lines inside both screens. Discovery plays once over 3.2 seconds. Connecting replaces
  those interior lines with a shared page motif: the phone page gently brightens while a matching
  page moves within the display. The device frames stay still. Refreshes preserve motion, and reduced
  motion shows one static page in each screen. Pairing digits arrive within 340 ms. Authorized Wi-Fi updates retain the page, header, words and illustration;
  only the changing checklist indicators and active row animate. Success uses neutral/Ember accents.
  Remote input and daemon refreshes preserve motion already in flight. Finite artwork tracks finish
  and stop; reduced motion removes them. These use the existing shell animator around hosted Rhea
  controls and cached artwork, without another presentation loop or blur pass.
- **Materials:** Home's sheets, the strip and pills are frosted glass (blur, slight saturation, a thin
  light border) over the content. The blur is computed at ¼ size. Over video, a Pi 3 refreshes the
  blurred backdrop a few times a second rather than every frame; a Pi 5 and CM5 blur live. Task 12
  measures both.
- **Something always moves while the box works:** the activity bar stays.

## Words

The rules in `player/AGENTS.md` carry over unchanged (they move to `shell/AGENTS.md`): short, plain and
certain; say what's happening and how long it takes; never claim what the screen can't know. New
strings in this design: "Now playing · <name>", "Restarting content", "Show Home", "Show top shelf",
"Tiles", "NEXIQ OS 1", "Phone connected", "Confirm on your phone", "Starting what's assigned to this
display".

## Architecture

Summarised from ADR 0025:

```
            DRM/KMS ─ planes                  evdev ─ keyboard / IR
                 ▲                                 │
   ┌─────────────┴─────────────────────────────────▼──────────┐
   │ nexiq-shell (early boot, DRM master)                     │
   │  boot · setup · home · strip · settings · update · power │
   │  layer compositor · focus engine · notices               │
   └───────▲──────────────────────────────▲───────────────────┘
           │ surface socket (dmabufs,      │ HTTP + SSE
           │ frame done, keys passed down) │ (player-openapi.yaml)
   ┌───────┴──────────────┐         ┌─────┴──────┐
   │ nexiq-content        │────────▶│  nexiqd    │──▶ cloud
   │ playlists, layouts,  │  assets,│            │
   │ menu boards, video   │  pop    └────────────┘
   └──────────────────────┘
```

- Code in `shell/`: `core/` (layers, animation, focus), `render/`, `text/`, `media/`, `platform/` (drm,
  window, headless, input), `daemon/`, `ui/`, `screens/`, `content/`, `preview/`.
- Backends: `drm` on devices; `window` (SDL3) for developers; `headless` (EGL surfaceless, llvmpipe)
  for tests and preview.

## Hosted UI and management

[ADR 0029](../../adr/0029-host-rhea-system-ui.md) pins Rhea as the system toolkit.
The Pi 3 pilot hosts its Settings root page in the shell compositor. The shell
owns presentation, remote focus and text shaping. Video still runs in the
separate content process. Remaining UI migration follows the Pi video checkpoint.

[ADR 0030](../../adr/0030-protected-local-management.md) places protected actions
behind daemon authorization. An organization owner or admin can approve a fresh
challenge on a phone and configure an offline service PIN. Status stays visible.
The content process can read completed media and use the public playback API.
The private management socket carries setup details and authorizes mutations.

## Developer experience

- Screens are functions returning a view tree of plain aggregates with designated initialisers;
  observable state; no macros or code generation.
- Each screen registers an id and fixtures; window, tests and preview read the same registry.
- `cmake --workflow dev` (window against a fake nexiqd), `cmake --workflow test`, `shell/tools/preview`.
- Names and small functions instead of comments; a comment only gives a reason the code can't show.
  clang-format and clang-tidy in CI.

## Preview contract

Lives in `protocol/shell-preview/` (JSON Schema plus fixtures, additive only):

- **Scene:** `screen` (registry id), `state` (fixture name or inline JSON), `focus` (item id), `time_ms`,
  `size` (`1920x1080` by default), `board` (`pi3 | pi5 | cm5`), `motion` (`full | reduced`).
- **Result:** a PNG and a layer tree: per layer `id`, `role` (text, image, video, shape, group), `bounds`,
  `text`, `fill`, `focused`, `animating`.
- **CLI:** `nexiq-preview render scene.json --out dir/`. **Server:** `nexiq-preview serve` on localhost:
  `GET /screens`, `GET /screens/{id}/fixtures`, `POST /render`, `POST /sessions`,
  `POST /sessions/{id}/key`, `POST /sessions/{id}/advance`, `GET /sessions/{id}/tree`. **MCP:** the same
  calls as tools.
- **Development images** also run the server, on the LAN, behind a token printed in the journal and on
  the About page, so an agent can preview a real panel. Release images never include it.

## Versions

As ADR 0026: OS 0 is every `0.x`; OS 1 starts at `1.0.0`; `os-0` branch for OS 0 fixes; A/B update from
0.x with rollback to OS 0 on a failed health gate; "NEXIQ OS *N*" shown wherever the version is.

## Boards

Pi 3 B/B+, Pi 4, Pi 5 and CM5 take OS 1. **Pi Zero 2 W** takes it if both processes fit its 512 MB with
room to spare (budget: shell + content under 160 MB resident with a 1080p menu board and a 720p clip);
otherwise it stays on OS 0.

## Testing

- Unit tests (GoogleTest) for layers, animation curves, focus graph, SSE/JSON parsing, surface protocol.
- Goldens rendered headless on amd64 against today's Flutter goldens: at most 1% of pixels differ by
  more than 8/255.
- Every Flutter test has a native equivalent or a recorded reason it doesn't apply.
- Hardware: frame stats on a Pi 3 and a Pi 5; 24 h soak; a high-speed video of boot; OTA 0 → 1 and the
  rollback.
- ASan and UBSan in CI; the SSE, JSON and surface parsers fuzzed.

## Boundaries

- **Always:** nexiqd's API is the only way to the rest of the system; words follow the TV's rules;
  system keys stay with the shell.
- **Ask first:** a protocol change beyond the additive fields named here; a new dependency in the image;
  dropping a board from OS 1.
- **Never:** the preview server on a release image; content drawing to the display directly; a
  whole-screen redraw for a local change.

## Out of scope

The visual editor on top of the preview API (later); third-party apps; audio UI; touch remotes.
