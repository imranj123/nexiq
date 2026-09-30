# Mobile releases

How the phone app is built, released and updated (ADR 0016).

| Install | `APP_ENV` | Bundle id | Cloud | Gets updates from |
|---|---|---|---|---|
| NEXIQ Dev | `development` | `app.nexiq.mobile.dev` | local (`NEXIQ_CLOUD_URL`) | Metro |
| NEXIQ Preview | `preview` | `app.nexiq.mobile.preview` | staging | the `preview` channel |
| NEXIQ | `production` | `app.nexiq.mobile` | production | the `production` channel |

## Setting up (once)

1. **EAS project.** In `apps/mobile`, run `npx eas-cli init`. Put the project id in the repository
   variable `EAS_PROJECT_ID` (Settings → Variables). A robot token goes in the secret `EXPO_TOKEN`.
2. **EAS environment variables**, per environment (`preview`, `production`) on expo.dev:
   - `EAS_PROJECT_ID`;
   - `SENTRY_DSN`, `SENTRY_ORG`, `SENTRY_PROJECT`, and `SENTRY_AUTH_TOKEN` (secret visibility; it
     uploads source maps).
3. **Store credentials, in EAS** (`npx eas-cli credentials`):
   - iOS: let EAS manage the distribution certificate and profiles. Add an App Store Connect API key
     for submissions.
   - Android: let EAS keep the upload keystore. Add a Google Play service account key (with release
     access) for submissions.

   Create both store listings first. Play needs one manual upload before the API can submit.
4. **Approval.** Create the GitHub environment `mobile-production` with required reviewers. Only
   `main` may deploy to it.
5. **Reviewer account**, on staging and on production:

   ```bash
   nexiqctl seed-review -email review@nexiq.app <<<'a long review passphrase'
   ```

   Then claim a few simulated screens into the `app-review` organization (`nexiq-sim`, as on
   staging). Put the address and password in App Store Connect (App Review Information) and in Play
   Console (App access), and in the secrets `REVIEW_EMAIL`/`REVIEW_PASSWORD` for the nightly smoke
   test. Running the command again resets the password and role.

## Cutting a release

1. Check `npm run check:prerelease` in `apps/mobile` passes. It won't until Expo SDK 58 is final (see
   below).
2. Run **Release** (`release.yml`) with train `mobile`, first as a dry run, to see the version and
   notes. Then run it for real. It tags `mobile-vX.Y.Z` from `main`.
3. The tag starts **Mobile** (`mobile.yml`). It builds both platforms on EAS with version `X.Y.Z` and
   submits them to TestFlight and Play's internal track. Follow the builds on expo.dev.
4. Test the TestFlight and internal builds. Then submit them for review, and release in App Store
   Connect and Play Console (staged rollout on Play).

A change to native code (a new native module, a config plugin, an SDK bump) needs a new binary. A
JavaScript-only change can go out as an update.

## Updates

1. **Publish.** Run **Mobile** with action `publish` and a message. The update goes to the `preview`
   channel; preview installs pick it up on their next launch. The run's summary names the **update
   group**.
2. **Test it** on a preview install.
3. **Promote.** Run **Mobile** with action `promote`, the group id and, optionally, a rollout percent.
   A reviewer approves the `mobile-production` environment, then the same update group is
   republished to `production`.
4. **Widen a partial rollout** by promoting the same group again at 100.

**Rolling back:** promote the previous good group again, or run
`npx eas-cli update:roll-back-to-embedded --channel production` to send installs back to the code
their binary shipped with. Crash reports are tagged with `update_id`, so Sentry shows which update a
crash came from.

Updates reach only binaries with the same native fingerprint. If a group doesn't reach older installs,
that's why, and it's working as intended.

## Retiring an old version

In the cloud's values (`mobile.ios.minimum`, `mobile.android.minimum`, and `storeUrl` for each),
raise the minimum **only once the version replacing it is live in both stores**. Anything older then
shows only "Update NEXIQ" until it's updated. Screens are unaffected. `latest` is informational.

## Moving to Expo SDK 58 final

1. In `apps/mobile`, set `expo` to the final version, then run `npx expo install --fix`. This also
   moves `react-native` off the rc.
2. Remove `legacy-peer-deps` from `.npmrc`, and the `LogBox` note in `src/app/_layout.tsx`.
3. Check whether `patches/expo-widgets+*.patch` is still needed (AGENTS.md, "The iOS widget"). Delete
   it if the release includes the fix.
4. Confirm `npm run check:prerelease` passes. The next `mobile-v*` tag can build for the stores.

## Checklist for store review

- [ ] The reviewer account signs in on production and sees screens.
- [ ] More → Delete account is reachable, and works on a throwaway account.
- [ ] The privacy manifest (`app.config.ts`) and the stores' privacy answers agree: email and name
  are collected for app functionality and linked to the account; crash data is not linked; nothing
  is used for tracking.
- [ ] The Local Network and photo permission strings read well.
- [ ] Screenshots come from a production build, with the reviewer organization's screens.
