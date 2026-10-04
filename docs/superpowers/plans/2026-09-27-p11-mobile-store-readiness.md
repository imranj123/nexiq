# P11 — Mobile store readiness

Master plan: phase P11. Goal: a `mobile-v*` tag produces TestFlight and Play internal builds, an
over-the-air update reaches production only after someone approves it, and the app passes store
review (account deletion, privacy manifest, a working reviewer account).

## Context (what exists after P10)

- **SDK.** Expo SDK 58 is still `next` (`58.0.0-preview.7`, React Native `0.88.0-rc.1`); `latest` is
  57. The app can't go back: `@expo/ui`'s SwiftUI and Compose kits, and `expo-widgets`, need 58.
  `.npmrc` sets `legacy-peer-deps` for the prerelease.
- **Config.** A static `app.json` (bundle id `app.nexiq.mobile`, `extra.cloudApiUrl` pointing at
  `127.0.0.1:8787`). Android allows cleartext everywhere (`usesCleartextTraffic`), for the setup
  network's `http://192.168.4.1:8080`. No `eas.json`, no `expo-updates`, no crash reporting.
- **Runtime.** A 401 from the cloud clears the session and returns to sign-in (`onUnauthorized`).
  There is no minimum-version check and no way to delete an account.
- **Dev leftovers.** The More screen shows the cloud URL with an `adb reverse` hint. The template's
  images (React and Expo logos, the web tutorial) are still in `assets/images`.
- **Cloud.** Users are global and belong to organizations through memberships. Every table that
  references a user cascades or sets null. `DeleteOrg` soft-deletes an organization, which is purged
  after 30 days with its screens returned to inventory.

## Decisions

| Topic | Decision |
|---|---|
| SDK | Stay on 58 preview; move to GA when it is published (a one-line bump plus `npx expo install --fix`). **Production builds and updates are blocked while any direct dependency is a prerelease** (`scripts/check-prerelease.mjs`, run by the release workflows). Development and preview builds are not |
| Environments | `app.config.ts` reads `APP_ENV` (`development`, `preview`, `production`; default development). Each has its bundle id (`app.nexiq.mobile.dev`, `.preview`, none), name (`NEXIQ Dev`, `NEXIQ Preview`, `NEXIQ`), cloud URL (`http://127.0.0.1:8787` unless `NEXIQ_CLOUD_URL`; `https://api.staging.nexiq.app`; `https://api.nexiqcloud.com`) and Sentry environment. So all three can sit on one phone |
| Builds | `eas.json`: `development` (dev client, internal), `preview` (internal distribution, channel `preview`), `production` (store, channel `production`, auto-increment build numbers remotely). `runtimeVersion: { policy: "fingerprint" }`, so an update only reaches binaries with the same native code. The EAS project id and the update URL come from `EAS_PROJECT_ID`; without it the app builds without updates |
| Updates | Changes are published to the `preview` channel, where testers and staging pick them up. **Promotion** republishes the same update group to `production`, from a workflow gated by the `mobile-production` GitHub environment (required reviewers). A native change needs a new binary; the fingerprint keeps an incompatible update off old binaries |
| Crash reporting | `@sentry/react-native` with its Expo plugin, on when `SENTRY_DSN` is set at build time. It sends no PII (`sendDefaultPii: false`) and only these tags: environment, release, dist, update id. Source maps are uploaded by the build (`SENTRY_AUTH_TOKEN`) |
| Minimum version | `GET /v1/meta` (public) returns the API version and, per platform, the minimum and latest app versions with a store link, from the cloud's config (`NEXIQ_MOBILE_MIN_IOS`, …). The app checks it at launch and on returning to the foreground. Below the minimum, it shows a blocking **Update NEXIQ** screen with a store link. If the check fails (offline), the app carries on |
| Cleartext | Only the setup network's host. Android: a network security config allowing cleartext for `192.168.4.1` (and `127.0.0.1`/`10.0.2.2` in development). iOS: an ATS exception for `192.168.4.1` plus `NSAllowsLocalNetworking`. Both come from a config plugin (`plugins/with-local-network.js`) |
| Account deletion | `POST /v1/account/delete` (beside the other account operations; a body on DELETE is dropped by some proxies) with the password (and a TOTP code when the account has a second factor). Checks and effects: <br>• Refused (`409 last_owner`) while the user is the only owner of an organization that has other members; the answer names those organizations. <br>• An organization where the user is the only member is deleted with the account (`DeleteOrg`: purged after 30 days), and its subscription is cancelled at period end. <br>• Platform staff can't delete themselves here. <br>• The user row is deleted (sessions, factors and memberships go with it). The audit log keeps the actor id but loses the email, and gains `user.deleted`. <br>The app has **Delete account** under More → Account, with what will happen, the password, and the code if needed |
| Privacy manifest | `ios.privacyManifests`: no tracking. Required-reason APIs: UserDefaults `CA92.1`, file timestamps `C617.1`, system boot time `35F9.1`, disk space `E174.1`. Collected, linked to the user, for app functionality: email address, name. Collected, not linked: crash data and performance data (Sentry) |
| Reviewer account | `nexiqctl seed-review -email … -password …` creates (or resets) an organization `app-review` with no MFA requirement, a reviewer **admin** (no second factor), a playlist and a layout. The `nexiq-sim` deployment (`sim.enabled` in the chart values, as in staging) keeps simulated screens claimed into it. The reviewer's credentials go in App Store Connect and Play Console notes |
| Cleanup | Remove the More screen's Cloud API row and `adb` hint (development shows the URL on the About row instead), and the template images nothing uses |
| Tests | jest-expo + RNTL stay the unit layer. Maestro flows in `apps/mobile/.maestro/` (sign in as the reviewer, see the fleet, open a screen, sign out) run **nightly** on an Android emulator against staging, on a `preview` build. They also run on demand |

## Tasks (one commit each; CI green throughout)

- [x] **0. Task plan.** This file.
- [x] **1. Cloud: meta, account deletion, reviewer org.**
  - Status:
    - Deleting erases the account's address, IP and user agent from the audit log. The log stays
      append-only: migration 00021 lets a transaction that sets `nexiq.audit_erase` null those three
      columns and nothing else.
    - A closed organization's subscription is ended by the billing sync. It sees the organization
      deleted and calls the new `CancelSubscription` (at period end).
    - The chart's `mobile.*` values feed `NEXIQ_MOBILE_*`.
    - `nexiqctl seed-review` puts the organization on the enterprise plan and resets the reviewer's
      password and role when run again. `GET /v1/meta` (config `mobile.*`, chart
  values). `DELETE /v1/me` (policy, store `DeleteAccount` in one transaction, audit scrub, billing
  cancel for closed organizations). `nexiqctl seed-review`. Tests: meta; deletion refused for a sole
  owner with members, allowed for a co-owner, closes a solo organization, and signs the user out
  everywhere; `seed-review` is idempotent.
- [x] **2. Mobile config and builds.**
  - Status:
    - Android's network security config comes from the `nexiq-wifi` plugin, which already set iOS's
      local networking. `expo-build-properties`' blanket `usesCleartextTraffic` is gone.
    - The development profile builds Debug (no `expo-dev-client`), matching `npx expo run:*`.
    - `expo-widgets` 58.0.7 is still the newest, and the patch still applies and is still needed.
    - CI runs the script tests and resolves the config for all three environments. `app.config.ts` over `app.json` per `APP_ENV`. `eas.json`.
  `expo-updates` with fingerprint runtime versions. The local-network plugin replaces
  `usesCleartextTraffic`. The privacy manifest. `scripts/check-prerelease.mjs` (tested). The
  `expo-widgets` patch re-validated.
- [x] **3. Mobile runtime.**
  - Status:
    - Sentry starts only with a DSN. The metro config is Sentry's wrapper around Expo's (debug ids
      for source maps). The Expo plugin, which uploads source maps, is added only when
      `SENTRY_ORG`/`SENTRY_PROJECT` are set.
    - The gate redirects to `update-required` (kit-only), with the store link.
    - Account deletion is its own kit route (`delete-account`). The prompt dialog can't take a
      password: it trims, and has no secure mode. It is reached from More on all three platforms.
    - More's Cloud card is now About: the version, plus the cloud's address in development.
    - The template's Expo and React images, tab icons and `reset-project.js` are gone. Sentry (off without a DSN). The minimum-version gate (`useVersionGate`,
  tested) and its screen. Account deletion under More → Account (all three platforms). Remove the
  dev-only UI and the template assets.
- [x] **4. Release workflows.**
  - Status:
    - The one workflow is `mobile.yml` (the name release.yml already pointed at). It takes the
      version from the tag.
    - Store credentials live in EAS, not in GitHub. The only secret is `EXPO_TOKEN`, and
      `EAS_PROJECT_ID` is a repository variable.
    - Promotion republishes a named update group, so what reaches production is exactly what was
      tested, with an optional staged rollout percentage.
    - The nightly e2e job downloads the newest preview APK from EAS and verifies Maestro's
      checksum.
    - No npm caching in these workflows (zizmor: cache poisoning). `mobile-release.yml` on `mobile-v*` tags: prerelease guard, tests,
  `eas build --profile production --platform all --auto-submit` (TestFlight and Play internal track).
  `mobile-update.yml`: publish to `preview` (dispatch), and **promote** to `production` behind the
  `mobile-production` environment. `mobile-e2e.yml`: the nightly Maestro smoke. actionlint clean.
- [x] **5. Docs.**
  - Status: ADR 0016 and `docs/runbooks/mobile-release.md` are written. The done-when is still
    open, and can't be met from this repository: it needs an EAS project, the store accounts and
    SDK 58 final. Every workflow passes actionlint and zizmor, and the eas-cli flags were checked
    against 24.8.0. The first real `mobile-v*` tag is the acceptance run. ADR 0016 (mobile releases and updates) and `docs/runbooks/mobile-release.md`
  (secrets to set, cutting a release, promoting and rolling back an update, the reviewer account,
  the store checklist, moving to SDK 58 GA). Spec and plan marked done. The done-when needs the
  EAS and store credentials, which this repository doesn't hold: the workflows are validated with
  actionlint and dry runs, and the first real tag is the acceptance run.
