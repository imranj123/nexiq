# NEXIQ OS 1 developer image

The Pi 3 B+ developer image selects HDMI automatically and opens the Ember
sign-in on the physical display. Check `SHA256SUMS` beside the downloaded image
before flashing it with **Use custom** in Raspberry Pi Imager.

Connect a keyboard to the Pi. Sign in as `root` using the private password
created for this image. The password lives separately from the image and its
verification files.

- `exec nexiq-dev start --fps` opens the normal OS and shows the FPS overlay.
  It reports the frame rate, 90th-percentile build and raster times, and missed
  frame budgets. Idle screens draw only when they change.
- `exec nexiq-dev start` opens the normal OS without the overlay.
- `exec nexiq-dev start --fps --skip-setup` opens the real system UI and skips
  pairing and setup for that session. Device enrollment and setup remain as
  the daemon recorded them.
- `exec nexiq-dev recovery` reboots into signed recovery using the same
  daemon command as Settings. It preserves identity, Wi-Fi, and cached content.
  Have the matching signed USB repair bundle available. A successful repair
  clears the recovery request and restarts the display.
- Press **F12** on a keyboard connected to the Pi to return to the password
  prompt from the shell or any fixture. Start again without `--skip-setup`
  to continue normal setup.
- `nexiq-dev screens` lists the registered test screens.
- `exec nexiq-dev screen setup.nearby` opens the selected fixture with the FPS
  overlay. For example, use `exec nexiq-dev screen settings.page` to test Settings
  without going through Setup Assistant. Fixtures use sample state.
- `nexiq-dev logs` shows this boot's shell and daemon journal, including the HDMI
  mode, renderer and frame timings. Press F12 first to reach the local console.
- `nexiq-dev lock` stops the shell and daemon. Reboot also clears activation.

Use `exec` for the start, recovery, and screen commands to close the
authenticated console session. The command prompt and continuation prompt keep
the same left margin as sign-in. Use normal mode for update health checks.

See the [Pi 3 B+ pilot runbook](os1-pi3-pilot.md) for live services, media
profiles, and board tests.

To build another developer image, create a unique strong password, then generate
a salted hash with `openssl passwd -6`. Put only the hash in a private file and
pass its path as `NEXIQ_DEVELOPER_PASSWORD_HASH_FILE` to
`os/docker/build.sh rpi3_64_os1` with the dev channel and development flavour.
A build without the hash uses the ordinary pilot profile. Release builds refuse
a developer hash.
