# OS 1 mobile companion and LAN test APK

Use the native mobile kit and real cloud/device state. Preserve the Pi 3 single-output default and advertise controls only when the installed device supports them. The requested APK is a signed, self-contained release build for local testing, not a store publication. Local cloud remains at 192.168.1.3:8787, matching image .16.

- [x] Add Home cloud-save versus device-applied feedback using manifest acknowledgments.
- [x] Add owner-authorized display mode test/confirm/revert with device-side 15-second rollback and live status; retain capabilities and output targeting.
- [x] Add recovery/reset request confirmation, actual update progress and OS 0 upgrade guidance. Reset must still require the recovery screen's separate physical confirmation.
- [x] Update shared contracts/fixtures and clients together; preserve existing dirty workspace changes.
- [x] Verify mobile, cloud, daemon, protocol and shell changes with their required checks. Cloud includes the new live-mode database constraint and replay regression.
- [x] Start the LAN cloud and storage, verify health and phone-reachable endpoints.
- [x] Build and verify a signed release APK with embedded JS and LAN endpoint; record signing provenance without exposing key material.

Orientation is not currently implemented by the shell display backend. Do not offer an effective-looking orientation control without renderer support. New controls must identify older firmware as unsupported rather than report a fictitious success.

Validation so far: mobile 154 tests and TypeScript/palette checks pass; cloud full tests pass; daemon full Linux tests pass; cloud/daemon lint pass; shell Mac 219/219 and Linux sanitizer 252/252 pass; OS static 1,101 assertions pass. Admin generated-client verification passes TypeScript, ESLint (existing warnings only), 172 tests and generated-file formatting. Native APK build and emulator image installation are in progress. New mode receipts require matching Pi firmware; older firmware remains capability-gated.

- [x] Build and verify matching Pi 3 B+ firmware .17 for the new remote controls; keep the .16 OS/security baseline unchanged.


Handoff: signed ARM64 release APK at `/Users/arshadaiyoob/Downloads/NEXIQ-OS1-Mobile-Test.20261115.1/`; matching .17 SD image, signed bundle, SBOM and hashes at `/Users/arshadaiyoob/Downloads/NEXIQ-OS-1-Pi3Bplus-LAN.20261115.17/`. APK signature and embedded testing/LAN settings verified. Android 16 installed and launched the native release without Metro; real `/v1/meta` requests reached the LAN cloud successfully. Cloud readiness confirms database, schema, bus and startup; API is LAN-reachable, probe listener binds only loopback. SQLc regenerated without query changes. Existing database/storage volumes and unrelated workspace changes were preserved.

The repository's Expo haptics patch was partially applied in node_modules; restoring its missing config hunk fixed native autolinking. Release signing uses Android finalizeDsl with a private testing keystore outside the repository. A missing emulator system image was installed for the actual APK launch check. Completed disposable Linux test build outputs were removed to keep disk space available.

Limitations: no physical Pi/phone was attached. Orientation remains unsupported by the renderer; OS 0 guidance uses real compatibility/offer state rather than claiming an unqualified migration. Signed recovery/reset and HDMI must still pass physical qualification. No production rollout or SD write was performed.
