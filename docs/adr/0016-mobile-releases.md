# 0016 — Mobile releases: an install per environment, EAS builds, updates promoted by approval

Status: Accepted · Date: 2026-09-28

## Context

Before P11 the phone app ran only from a developer's machine:

- One static `app.json` pointed at a local cloud.
- Android allowed plain HTTP everywhere, for the one host that needs it: a screen's setup API at
  `192.168.4.1`.
- There were no store builds, no over-the-air updates and no crash reports.
- There was no way to delete an account, which Apple requires of any app that can create or use one
  (App Store Review Guideline 5.1.1(v)).
- There was no way to retire an app version that no longer works with the cloud.

The app also depends on Expo SDK 58, which is still a preview. The SwiftUI and Compose kits in
`@expo/ui` and the iOS widgets (`expo-widgets`) need it, so there is no going back to 57.

## Decision

**One app, three installs.** `app.config.ts` reads `APP_ENV` (`development`, `preview`, `production`)
and gives each one its own bundle id (`.dev`, `.preview`, none), name and cloud. All three can then
sit on one phone. The rest of the config stays in `app.json`.

**Builds on EAS, updates by fingerprint.** `eas.json` has a profile per environment. Over-the-air
updates use `runtimeVersion: { policy: "fingerprint" }`: an update reaches only binaries whose native
code matches it, so a JavaScript update can never land on a binary that lacks a module it calls.

**Store builds from tags.** A `mobile-v*` tag, cut by `release.yml` from Conventional Commits under
`apps/mobile`, starts `mobile.yml`. That workflow:

- refuses prerelease dependencies (`check:prerelease`);
- runs the checks;
- builds both platforms on EAS with the tag's version and auto-incremented build numbers;
- submits to TestFlight and to Play's internal track.

Promotion to the public tracks is done by hand in the stores, after TestFlight and internal testing.

**Updates are promoted by approval.** Updates are published to the `preview` channel, which preview
builds and testers follow. Promotion republishes that exact update group to `production`, optionally
to a percentage of installs first. It runs only after a reviewer approves the `mobile-production`
GitHub environment. Nothing reaches production that preview didn't run.

**Prereleases stop at production.** Development and preview builds may use the SDK 58 preview. A
production build or promotion fails while any direct dependency is a prerelease. The day SDK 58 is
final, the version bump is the only change release needs.

**Plain HTTP only where it must be.** On Android, a network security config (written by the
`nexiq-wifi` config plugin) allows cleartext to `192.168.4.1` and nowhere else. Development builds
allow it everywhere, since they load JavaScript from Metro. On iOS, App Transport Security stays on,
with local networking allowed.

**The cloud can retire old apps.** `GET /v1/meta` (public) gives each platform's minimum version,
latest version and store link, from the cloud's configuration. The app checks it at launch and on
returning to the foreground. Below the minimum it shows only "Update NEXIQ". The screens it manages
keep playing. If the check fails, the app carries on: a flaky network never locks anyone out.

**Accounts can be deleted from the app.** `POST /v1/account/delete` takes the password, plus the
authenticator code when the account has one:

- It is refused while the account is the only owner of an organization others belong to.
- An organization with no other members is deleted with the account (purged after 30 days), and its
  subscription ends with the paid period.
- The audit log is append-only. Migration 00021 allows one change to it: a deletion may clear the
  account's email, IP and user agent from its entries, and nothing else.

**Crash reports carry no personal data.** Sentry runs when the build has a DSN, with
`sendDefaultPii: false`. Its tags are the environment, the release and the update id. Source maps are
matched by debug ids.

**The privacy manifest** declares no tracking, the required-reason APIs (UserDefaults, file
timestamps, boot time, disk space), and what is collected:

- linked to the account: email and name;
- not linked to the account: crash and performance data.

**Store review has a real account.** `nexiqctl seed-review` makes, or resets, an organization on the
enterprise plan with a reviewer admin who has no second factor. Simulated screens (`nexiq-sim`) are
claimed into it. The same account drives the nightly Maestro smoke test against staging.

## Consequences

- The development install is now `app.nexiq.mobile.dev`. An existing local install stays behind as a
  separate app until it's deleted.
- The first `mobile-v*` tag is the acceptance run. It needs the EAS project, `EXPO_TOKEN`, the store
  credentials in EAS, and SDK 58 final.
- Raising a minimum version locks out everyone below it. The runbook says to raise it only once the
  replacing version is live in both stores.
- Store credentials stay in EAS. GitHub holds only the Expo token, so a leaked workflow log can't
  publish to a store without it.
