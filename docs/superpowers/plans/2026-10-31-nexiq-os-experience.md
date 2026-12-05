# NEXIQ OS 1 — complete appliance experience

Status: owner approved 2026-10-31; implementation in progress.

The approved scope is content-first startup, Rhea system UI hosted by the existing
shell, Raspberry Pi support, RK3588 and RK3566 production targets, selectable
mirrored/independent RK3588 outputs, protected management with phone approval and
an offline service PIN, and the model support lifetime described below.
The existing 2026-10-22 shell plan remains the record of its completed work.

## Ordered tasks and checkpoints

- [x] R1: Native baseline passes 169/169 checks with socket access. Rhea pinned to
  4ef4fabc751b000d37574dceb87931d508e8aa59; null-platform/linking and generated
  bindings fixes pass 19/19 upstream tests. Published as draft Rhea PR #1.
- [x] R2: Add a hosted GLES2 drawing adapter, using Rhea's null platform and the
  shell's presentation loop. Verify rounded fills, borders, clipping, atlas
  textures and transparent composition with GPU pixel tests.
- [x] R3: Add an opt-in Settings root page using real Rhea layout/widgets, existing
  controller actions, text shaping and remote focus. Verify deterministic preview,
  focus, reduced motion, resize and independent preview instances.
- [ ] Checkpoint R: Pi 3 over-video proof: 60 fps, readable existing languages,
  working focus and reduced motion, unchanged content playback. No default UI
  migration before this evidence. Desktop/headless results cannot close this gate.
- [ ] U1: Migrate Settings/About; U2: Home/control strip; U3: setup/keyboard;
  U4: notices/update/power/sleep; U5: boot/shutdown. Preserve existing screen ids,
  controller semantics, fixtures and deterministic previews. Verify each slice
  with its controller, focus and GPU tests before moving to the next.
- [x] U6 cloud policy: owner/admin can save visibility and order in Admin or
  mobile with a version check. The authenticated manifest applies the policy
  on the TV and preserves it across offline playback.
- [x] U6 TV edits: support owner-authorized TV edits to cloud-managed
  preferences with pending, confirmed and failed states. Save against the
  current revision and active device connection.
- [ ] U6 qualification: run the mobile controls on iOS and Android and
  verify bidirectional sync on a paired Pi.
- [x] M1: Authoritative daemon sessions and private local socket. The content uid
  can read completed media. Setup credentials and UI boot health stay on the
  private system connection.
- [x] M2: Fresh-challenge phone approval for organization owners and admins. The
  app handles TV scans, local setup session upgrades and BLE Wi-Fi approval.
- [x] M3: Eight-digit service PIN with a salted password hash and durable failed
  attempts. Session expiry, cooldown, reboot, lock and owner change are tested.
- [x] M4a: TV unlock prompt, PIN configuration and explicit lock. The pending
  action resumes after daemon confirmation and Back restores focus.
- [x] M4b software: owner-authorized reset on supported software-identity Pi
  images, with a separate typed confirmation in recovery before any write.
- [ ] M4b hardware: verify cancel, erase, restart and re-enrollment, including
  power loss during reset. Verify signed firmware repair preserves DATA.
- [x] Checkpoint M, automated: unauthorized keys, direct requests, content uid,
  setup-only sessions and replayed or expired proofs are denied. Manual updates
  require management and fleet policy updates remain unattended.
- [ ] Checkpoint M, hardware: use a paired Pi and both phone platforms to exercise
  QR approval, BLE Wi-Fi, offline PIN, updates and recovery. Measure PIN work.
- [ ] D1: Stable output ids/capabilities and additive fixtures; D2: per-output
  content supervision; D3: mirrored/independent composition and remote selection;
  D4: mode/orientation test with fifteen-second rollback; D5: cloud/admin/mobile
  output assignment. Verify hotplug, disconnect, mode rollback and process failure.
- [ ] B1: Separate RK3588 board/BSP/image/recovery integration; B2: separate RK3566
  integration. Each requires frozen board/DDR/storage/port definitions, permitted
  BSP inputs and pilot hardware. Do not invent device trees or advertise support.
- [ ] Q1: Board-specific boot/recovery/rollback trust and security capability record;
  Q2: power-cut/watchdog/storage/thermal tests; Q3: 24-hour media then seven-day
  pilot soak; Q4: staged signed release with SBOM/licences/CVE dispositions.
- [ ] Release gate: all advertised boards and output profiles pass. Warm boot to
  cached content under eight seconds; Pi 3 UI 60 fps and existing 720p video cap;
  Zero 2 W fits 512 MB without OOM. No unrecovered crashes or sustained memory
  growth during pilot soak. Existing production rollouts halt on unhealthy updates.

## Contracts and safeguards

Extend existing device/player/preview contracts additively with output inventory,
capabilities, assignments, command targeting and management session state. Legacy
top-level content/untargeted commands map to the primary output. Setup grants do
not confer management authority. Regenerate clients and vendor protocol changes
with fixtures. Physical device identity and billing unit stay unchanged.

Preserve cached usable content during network failures, truthful status and daemon
acknowledgements, approved design/wording, reduced motion, and independent content
failure recovery. Root stays read-only; release images contain no preview service.
Custom-board secure boot and legacy-Pi signed OTA have distinct security claims.

Model security updates last until the later of five years from first sale and two
years from last sale. General desktop apps, an app store and safety certification
are outside this release.

## Verification and execution record

Use the area's required checks from AGENTS.md. Each implementation task gets a
Conventional Commit containing only its paths. Hardware/soak evidence records the
board revision, image hash, configuration, measurement and log, never expectations.

- The immutable Rhea revision is in [draft upstream PR #1](https://github.com/arshadaiyoob/Rhea/pull/1).
- Linux ASan/UBSan ran 219 tests with Rhea enabled, including an invalid content
  buffer and restart with the last frame preserved. The native development
  workflow passed 182 tests.
- Cloud, daemon race checks, shared device protocol fixtures and mobile tests
  cover session isolation, QR delivery, release and management expiry. Mobile
  type checking and 149 tests passed. Phone hardware remains open.
- The Pi 3 B+ development image was assembled with the hosted Rhea proof and
  passed the built image verifier and 1,026 static OS assertions. It has an
  83 MB root filesystem and Pi 3 B+ device tree. See the
  [pilot runbook](../../runbooks/os1-pi3-pilot.md) for bench checks.
- Hardware gates remain open. The Pi test precedes default UI migration. Both
  Rockchip production targets require their frozen board inputs and bench results.

- First Pi 3 B+ boot reached Linux and started nexiqd. VC4 reported no usable
  connector and systemd reached its shell start limit. The 720p60 diagnostic
  boot showed Setup Assistant and presented roughly six frames per second.
  The automatic pilot forwards firmware-detected modes, retries late HDMI,
  and avoids live framebuffer copies on the Pi 3. The Pi frame timing and
  video checkpoint remains open.

- The automatic developer pilot still showed a blank display. Its journal showed
  no firmware HDMI mode hint and no usable Linux connector before login. The
  next Pi 3 B+ pilot adds a driver probe for valid EDID when hotplug is absent.
  The power-on artwork uses the mark, followed by a thin activity line in Linux.

- [x] Reduce compositing work on the Pi 3 Setup Assistant. The next journal
  showed automatic 1920×1080 at 60 Hz on VC4 V3D 2.1, with Setup presenting
  about 12 fps and raster p90 at 76.2 ms. The small-board profile now draws a
  solid glass backing, tint and border together without the soft shadow.
  Rectangular textures use a simpler shader. The 1080p headless Setup fixture
  dropped from 21.6 ms to 11.2 ms raster p90 in the second ten-second window.
  The Pi frame-rate and physical picture-quality checks remain open.

### TV design and phone handoff

- [x] Adopt the approved Ember palette and six-tile Settings overview. Rhea
  lays out and draws the Settings and Service controls. The shell compositor
  supplies motion, text, boot artwork, and the connection to content.
- [x] Replace the TV Home sheet with Service and its four-action strip. Keep
  the Home preference and remote focus restoration, close after 30 idle
  seconds, and keep ordinary status notices off customer content.
- [x] Make nearby setup phone-led. The daemon publishes actual code and lockout
  deadlines to the trusted shell. The TV shows discovery, connecting, code
  verification, app handoff and a five-second success countdown. The app
  retains ownership of Wi-Fi and organization enrollment. Setup-network
  and on-screen keyboard flows remain available.
- [x] Draw the firmware splash from the shell's first frame and show a
  sweeping Ember line during first setup boot. Render branded empty and
  unavailable content states and replace internal update errors with
  operator wording.
- [x] Align alternate setup, owner approval and PIN, service notices,
  display status, updates and power with the approved Ember screens.
- [x] Include all 67 review entries in the native Rhea developer previews.
- [x] Enter existing signed recovery from Settings on managed builds that
  advertise support. The private daemon API requires an owner session.
- [x] Keep enrolled display names cloud-authoritative. The TV directs operators
  to the app's existing rename action and applies the name in the authenticated
  manifest, even if an asset download fails. The daemon rejects stale local
  rename requests with a conflict.
- [x] Complete first-run setup only after nexiqd confirms the saved state. A
  failed completion request keeps the Setup Assistant open with a retry action.
- [x] Share the signed USB/cloud recovery installer and display RAUC's
  progress percentage and final result on the recovery console.
- [x] Fix the Pi pilot's setup button label and management approval layout.
  Use a quiet recovery boot, reserve the HDMI console for restore status,
  and include the packaged system bus account in the recovery initramfs.
- [x] Run the approved service and restore screens from the independent OS 1
  recovery image. Drive progress from the signed installer and offer a normal
  restart during manual recovery. Keep a console for graphics failures and
  typed destructive confirmation.
- [ ] Qualify recovery console readability and signed repair on a physical Pi,
  including DATA preservation.
- [x] Sign an OS 0 compatibility bridge from a complete unattended OS 1 image
  for the same Raspberry Pi model. Keep ordinary OS 1 bundles distinct.
- [ ] Qualify the signed OS 0 to OS 1 A/B upgrade on each supported board, with
  identity and cached content preserved on success and rollback.
- [ ] Integrate and qualify multi-output mode tests and rollback on RK3588.
- [x] Show DRM's live HDMI connector status and advertised modes in Settings.
- [x] Report the live DRM inventory through the private shell socket and
  the cloud's device telemetry API. Omit it after the shell stops reporting.
- [x] Target Identify from Settings or the cloud command API at one active
  HDMI port. Reject inactive outputs and keep untargeted commands compatible.
- [x] Wire a primary-output HDMI mode trial to the private daemon session.
  Keep the previous scanout available for cancel, a failed modeset, and the
  fifteen-second timeout. A confirmed mode lasts for the current shell run.
- [ ] Verify HDMI mode selection and rollback on physical displays with
  different EDIDs. Add per-output mode preferences and test them with
  mirrored and independent playback.
- [x] Add a session-scoped mirrored playback setting and a separate secondary
  HDMI scanout. Use the same content frame, keep controls on the primary, and
  allow a progressive mode up to 1080p60 on the secondary.
- [x] Persist independent HDMI assignments by physical port. Deliver published
  media through the existing manifest and cache. Run assigned secondary
  playback in a separate process and keep system controls on the primary.
- [x] Add owner/admin assignment controls to admin and mobile. Route live
  phone navigation to the selected active independent output. The daemon
  rejects stale, disconnected, or mirrored secondary targets.
- [x] Verify assignment validation, stale writes, and manifest delivery against
  PostgreSQL. Check legacy program selection, two worker processes, secondary
  crash and retirement, and targeted command routing in the host suites.
  The macOS shell passed 204 tests and Linux with ASan/UBSan passed 245.
  Admin passed 172 tests and mobile passed 150.
- [ ] Implement primary-disconnect control handoff and durable per-port mode
  and orientation preferences. Qualify both playback modes and secondary
  process isolation on the physical RK3588.
- [ ] Build and qualify separate Rockchip images. RK3588 remains on
  manufacturing hold and requires frozen board inputs and pilot evidence.
  RK3566 requires its independent schematic, PCB and BSP. Capture evidence
  against the [hardware checklist](../../../os/tests/hardware-checklist.md).

- [ ] On the Pi, test remote focus over real content, the setup sequence with a
  phone, and the fallback with Bluetooth unavailable. Check 1080p readability
  and frame timing before enabling Rhea by default.

- [x] Keep system controls and footers in the TV safe area across display
  aspect ratios. Keep the outgoing opaque page visible during transitions.
- [x] Style the password-protected developer console and return to it with
  F12. Allow a session-only setup skip for shell testing.

### Media engine

- [x] Refresh content when a decoder updates pixels in place. Bound stalled
  preroll and playback with one retry within the output's video cap, keep the
  last picture during recovery, and move to the next playable item. Back off
  when every playlist item fails.
- [ ] Define per-board budgets for active decoders, preroll, decoded surfaces and
  textures. Exercise a single hardware video stream with widgets and schedules
  on Pi 3 B+ before qualifying concurrent video or outputs on the RK boards.
- [ ] Qualify workload profiles with offline playback, decoder failures,
  memory pressure and repeated program changes. Measure missed presents, GPU
  upload or import path, memory and per-output recovery across the soak run.
