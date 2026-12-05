# OS 1 companion APK on the local network

The `testing` app flavor installs as **NEXIQ Test**, package `app.nexiq.mobile.test`, separately from development and store installs. It is an embedded-JS release build, has Expo updates disabled, and talks to `http://192.168.1.3:8787` by default. Cleartext LAN access is confined to development/testing flavors. Store builds retain HTTPS and their existing signing process.

## Build

Use JDK 21 and the Android SDK. `scripts/build-testing-apk.sh` applies the repository's native patches, generates Android and assembles ARM64 release. Set `JAVA_HOME`, `ANDROID_HOME` and optionally `NEXIQ_CLOUD_URL` before running it. Keep the cloud address consistent with the Pi image.

Signing is explicit: `NEXIQ_ANDROID_KEYSTORE_PROPERTIES` names a private properties file outside the repository, with `storeFile`, `storePassword`, `keyAlias` and `keyPassword`. The signing initialization runs in Android's `finalizeDsl`. The local testing key and properties live under `~/.config/nexiq/mobile-testing/` with mode 0600. Back them up privately to retain upgrade compatibility. They are not store upload credentials and must never be included with the APK.

## Cloud and device

Start compose PostgreSQL, S3 and Mailpit without resetting volumes. Bind S3 to the current LAN address through the ignored compose override. Run the cloud's `all` role on port 8787, the database on 127.0.0.1:5433, local S3 endpoint on 127.0.0.1:9000 and public S3 endpoint on 192.168.1.3:9000. Keep the probe listener private on 9090. Verify `/readyz` on that listener and the API using the LAN address.

Use an existing organization owner/admin account. The app does not create a default management PIN. On the TV, open Unlock management and approve its fresh code in the app before changing display settings or entering recovery. Viewing reported state is separate from authorization.

Open the device page → Display & recovery. Mode controls require the new firmware's `mode_control` inventory marker. Confirm a tested mode within the device's 15-second window; otherwise it restores itself. Disconnect the phone during a trial to verify rollback. Keep/revert cannot apply to an unrelated trial. Mirrors require secondary independent assignments to be cleared first; independent assignment editing remains on the device page.

Reset requests restart into the real recovery prompt, which still requires separate physical consent before erasure. Repair progress follows the existing real Software Update data. OS 0 guidance checks actual installed software and compatible signed offers; it does not permit an incompatible image or imply an unqualified migration succeeded. Orientation is not offered because the current display backend does not implement it.

Home preferences show cloud-save/device-apply state using the policy version or legacy manifest acknowledgment. Background refresh preserves unsaved edits and their concurrency version.

## Physical test gates

Android/iPhone BLE and Wi-Fi changes, trial expiry with network loss, phone approval expiry, recovery entry/reset confirmation and sustained Pi playback require hardware checks. A build or emulator launch does not qualify those flows.
