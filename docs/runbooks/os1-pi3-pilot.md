# NEXIQ OS 1 pilot on Raspberry Pi 3 B+

## Flash and sign in

1. Check the current image directory with `shasum -a 256 -c SHA256SUMS`.
2. In Raspberry Pi Imager, select Raspberry Pi 3 and **Use custom**. Select the
   developer `.img.xz` and write it to a spare card. Keep the previous OS card
   for migration and rollback tests.
3. Connect HDMI and a keyboard before powering on. Sign in with the private
   developer credentials, then run `exec nexiq-dev start --fps`.
4. Pair with the NEXIQ app using Setup Assistant, assign a published program,
   and wait for it to cache. Press **F12** to return to the developer console.

For service-only testing, `exec nexiq-dev start --fps --skip-setup` skips setup
for the current session. Use ordinary start when measuring boot and OTA
confirmation. The [developer runbook](os1-developer.md) lists the local commands.

## Check live services

- In **Settings › Display**, compare the active mode with the monitor's input
  information. Start an owner-authorized mode test and let the 15-second timer
  expire. Then test keeping a mode and reboot to check automatic detection.
- Approve management from the app as an organization owner or admin. Check
  that the QR and countdown remain readable over the page background. Set a
  service PIN and check offline unlock and lock behavior.
- Change Home preferences in Admin or mobile after the matching cloud build and
  migration are deployed. Check the order and visibility on the TV, then
  disconnect and reboot to verify that the confirmed policy and content survive.
  With an owner session, edit Home and its tile order from Settings. Verify the
  TV waits for cloud confirmation and Admin and mobile show the saved policy.
  Change the same policy in Admin while the TV has the old revision to verify
  that the TV refreshes after a conflict.
- Put the matching signed repair bundle at the root of a FAT32 USB stick.
  Run `exec nexiq-dev recovery` from the developer console, or use **Settings ›
  System › Display recovery › Restore signed software** with an owner session.
  Record the live install percentage and verify identity, Wi-Fi, and content
  after the automatic reboot. The password-gated recovery environment accepts
  signed repairs and does not open an unauthenticated shell.
- On a fresh disposable card, enter recovery before the display has a saved
  identity. Check that **Display recovery** opens on HDMI and offers signed USB
  repair. Select **Recreate display data**, verify that **Cancel** starts
  focused, and select it to return to the menu. On a disposable card, repeat
  and explicitly choose **Erase data**. Verify the GUI stays visible through
  completion. Capture `/run/nexiq/recovery-display.log` from a bench
  serial shell if HDMI falls back to text.
- Use a disposable card for factory reset. Check that **CANCEL** preserves data
  and that typing **ERASE NEXIQ DATA** returns the display to Setup Assistant
  after removing its local identity, network profiles, and cache.

## Media and qualification

Cloud media workers prepare the stored, checksummed assets that screens cache.
Pi 3 and Zero 2 W prefer H.264 at up to 720p30. Pi 4 prefers H.264 at up to
1080p30. Pi 5 uses HEVC, with higher resolutions subject to hardware
qualification. The native renderer sizes images and video for the display or
layout zone and keeps the UI in a separate process from playback.

New uploads get the 720p rendition after the matching cloud migration and
worker update. For a video published before the rollout, run
`nexiqctl media-optimize-720 -org <org-id> -asset <asset-id>` to queue the
rendition from its stored original. The current program remains available
while the job runs. The device receives the new rendition through a manifest
refresh and activates it after the verified download.

Record the exact image hash, power supply, HDMI mode, network, phone OS,
and media encoding. Measure warm boot to cached content separately from first
boot, and record frame timing over video and through remote navigation. Keep
the Pi 3 video target at 720p. Follow the [hardware checklist](../../os/tests/hardware-checklist.md)
for power loss, recovery, OS 0 migration, and soak. Mirrored playback requires
two HDMI outputs. Independent assignments and the custom board release gates
remain open.
