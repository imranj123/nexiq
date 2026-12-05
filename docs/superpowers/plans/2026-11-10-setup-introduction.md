# Setup introduction and local progress motion

User-directed revision of the approved Ember setup flow, informed by the supplied ColorOS welcome and app-transition videos. Preserve NEXIQ branding and hosted Rhea controls. Do not copy the references' assets.

Design contract: an 8.4-second Get started introduction sweeps lines across both screen edges, opens into travelling loops, gathers into a radial formation, traces the NEXIQ mark, and automatically opens the real setup flow. The greeting stays stationary below the artwork. The animation uses finite compositor tracks and cached vector strokes; no per-frame daemon/page updates. OK/Back can continue immediately. Show it once per unconfigured boot after the visible boot handoff, never over provisioned content or an active phone pairing. Reduced motion shows the finished mark and advances after 1.2 seconds. Replace discovery radar and connection particles with a composed display/phone illustration. Setup success uses neutral/Ember accents, never green. Keep the authorized phone handoff page and its words fixed when Wi-Fi changes; animate only the changing status indicators in the checklist. No artificial service progress or new API state.

- [x] Regression: authorized Wi-Fi updates retain page identity and static surrounding layers.
- [x] Implement stable status rows, neutral success, and device illustration.
- [x] Implement full-width multi-stage introduction with automatic advance, immediate continue, pairing preemption and reduced motion.
- [x] Verify controller/renderer tests, all setup fixtures, real-renderer walkthrough and Linux sanitizer suite. Record Pi hardware qualification separately.

Source: `shell/src/app/{app,setup}.cpp`, `shell/src/screens/setup.cpp`, shared kit/animator; tests in `shell/tests/`. Build with `cmake --workflow dev` in shell; hosted Rhea builds in `build/rhea` and Linux `build/rhea-linux`. Format changed C++ with repository clang-format. Keep unrelated workspace changes intact. Image flashing remains a user hardware step.

The initial contained ribbon proposal was superseded by the user’s full-width, multi-stage direction. Outline strokes are derived from the existing NEXIQ vector mark in `landing/public/favicon.svg`; no reference-video assets are shipped.

Verification evidence:

- macOS `cmake --workflow dev`: 216 tests passed; the subsequently added full-width sequence test passed with all 13 host tests.
- Hosted Rhea on macOS: 226 tests passed. The strengthened in-flight phone-preemption regression also passed.
- Linux headless ASan/UBSan workflow: 249 tests passed. Hosted Rhea with DRM enabled and ASan/UBSan: 258 tests passed. Formatting and scoped diff checks passed.
- Rendered all 28 setup fixtures through hosted Rhea. Reviewed the native-renderer sequence frame by frame, including edge coverage, logo tracing, phone handoff and checklist-only updates.
- Review artifacts: `~/Downloads/NEXIQ-Setup-Fullscreen-Review.20261110/` (`welcome-to-pairing.mp4`, full `setup-introduction.mp4`, `welcome-sequence.jpg`, and all fixture PNGs/trees).
- Physical Pi 3 B+ frame pacing remains unmeasured. The initial UI review did not rebuild the SD image; the follow-up build is recorded below.

## Pi 3 B+ image handoff — 2026-11-11

- [x] Built `1.0.0-local.20261110.15` with Rhea enabled from shell revision `4136f6a6`, using frozen build inputs and the existing local OS configuration. `BUILD-INPUTS.json` records existing workspace overlays without committing them.
- [x] OS static suite passed: 1,101 assertions. Used Debian trixie with Git safe-directory configuration, OpenSSL code-signing support, image utilities and cryptsetup; incomplete/older test containers were not accepted as verification.
- [x] `verify-image.sh rpi3_64_os1` passed against the actual boot partition, rootfs, recovery archive and partition table. Rootfs is 89 MiB; raw SD image is 2,628 MiB.
- [x] Verified all animation identifiers in the packaged shell, all ten logo strokes byte-for-byte, Rhea selection, automatic HDMI mode policy, graphical recovery payload, locked root login and absent developer/preview facilities.
- [x] Built and verified the development-signed RAUC update bundle. Exported the matching CycloneDX SBOM.
- [x] Compressed SD image passes `xz -t`; its decompressed SHA-256 matches the built SD image. Compressed SHA-256: `c7df18f1113dcd8df9d21bf55e35c75b0b9bff49cefcbd677baaae473a466d10`.

Artifacts: `~/Downloads/NEXIQ-OS-1-Pi3Bplus-LAN.20261110.15/`. The image retains `ws://192.168.1.3:8787/v1/connect`, boots without a developer login, and is a LAN pilot rather than a production release. No SD card was written. Physical smoothness, phone setup and recovery on this exact image still require the Pi test.
