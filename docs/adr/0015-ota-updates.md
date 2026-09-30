# 0015 — OS updates: staged rollouts that halt themselves, installs through a root unit, sideloading from the phone

Status: Accepted · Date: 2026-09-27

## Context

By P7 a screen had two root slots (ADR 0007), RAUC verity bundles signed under the OTA PKI (ADR 0009)
with anti-rollback, and a health gate that confirms a trial slot or lets the bootloader fall back. The
device protocol had `ota_offer`, `ota_cancel` and `ota_state` (ADR 0012), but nothing published a
release, chose which screens get it, delivered the bundle or installed it.

Screens are unattended and sit in customers' venues. A bad release reaching the whole fleet at once is
the worst outcome the platform has: every screen blank, or every screen on a version support has never
seen. Some screens also never reach the cloud (a closed network, broken Wi-Fi credentials), yet still
need updates.

## Decision

**Releases are one bundle per board family and version.** `os_releases` is keyed by
(`compatible`, `version`) on a channel (`dev`, `beta`, `stable`). `compatible` is per board
(`nexiq-signage-rpi4_64`), as RAUC's `system.conf` has it. A screen sends it in `hello` with an `ota`
capability; only screens that declare both are offered anything. Staff upload bundles from the
platform console (presigned multipart, like media), or import them with `nexiqctl os-release import`.
The worker reads each bundle back for its sha256 and size before it is `ready`. Yanking a release
withdraws it and cancels its rollouts.

**A rollout stages a release across the fleet.** There is one active rollout per (`compatible`,
channel). It has stages of percent (default 1, 10, 50, 100), each with a soak time. A screen is in a
stage when `sha256(rollout id : device id)` falls under the percent. Stages therefore nest: a screen in
10% is also in 50%. Different rollouts also start on different screens, so the same unlucky units
aren't always first. Every minute the `ota_tick` job offers the current stage to connected, eligible
screens, up to 250 a minute per rollout. A screen is eligible when it runs an older version, follows
the channel and hasn't been offered this rollout. Once a rollout reaches 100% it keeps offering to
screens that connect later. It completes when a newer rollout for the same family and channel replaces
it, not on a timer.

**Rollouts halt themselves.** The engine counts the attempts that finished (succeeded, failed, rolled
back). Once there are at least `min_sample` (5 by default), it halts the rollout when the failure rate
is over 5% or the rollback rate is over 2%. Halting withdraws every open offer with `ota_cancel`, and
the bundle endpoint answers 410 to a withdrawn offer. Silence counts as well:

- An offer nobody took up is withdrawn after 6 h and isn't counted.
- A screen quiet for 2 h while installing, rebooting or confirming has failed (`timeout`). This is how a
  unit bricked by a release halts the rollout.
- A screen waiting for its install window is given 48 h.

Halted is final. After a fix, staff publish a new version and roll it out. Staff can also pause,
resume and cancel rollouts by hand.

**Organizations choose how their screens update.** An organization picks:

- its channel: stable or beta. Beta also takes stable releases. Dev is for NEXIQ's own organizations;
- automatic updates, on or off. Mandatory rollouts ignore off;
- an install window, in each screen's local time.

"Update now" offers the newest release on the organization's channel to one screen as mandatory. It
still waits for the window. Screens held in inventory follow stable.

**The bundle is delivered by the cloud and checked by the screen.** The offer carries the sha256 and
size. `GET /v1/device/ota/{offer}/bundle` takes the device's access token. It checks that the offer
belongs to that screen and is still open, then answers 302 to a presigned GET that lasts an hour.
nexiqd downloads into its data directory with Range resume and verifies the checksum. A mismatch is
fetched once more, then fails with `checksum_mismatch`.

**Installing goes through a root unit, not D-Bus.** nexiqd is unprivileged. It writes
`/run/nexiq/install` naming the bundle, and `nexiq-install.path` starts `nexiqd system install` as
root. That command accepts only a regular `.raucb` directly in nexiqd's OTA directory (no symlinks),
runs `rauc install`, and writes `/run/nexiq/install-status.json`. RAUC still checks the signature,
`compatible` and the minimum version. The original design had nexiqd talk to RAUC over D-Bus with
godbus. We chose the path unit because RAUC is built without D-Bus (the recovery initramfs runs the
same binary with no bus), and because nexiqd already asks root to reboot, power off and mark a slot
good this way. It needs no new dependency and no bus policy.

**One update at a time, persisted across the reboot.** The job lives in `ota/job.json`. It moves
through these phases:

- offered, downloading (with progress), verifying;
- deferred, until the window, or until someone at the TV chooses Download or Later on an optional
  update;
- installing, reboot_pending, then reboot;
- confirming: the trial slot must pass the health gate;
- succeeded. Otherwise it ends failed (with an error code), rolled_back (the old slot came back) or
  cancelled.

After the reboot the result is reported against the same offer. A gate with no verdict within
30 minutes is `new_slot_not_booted`. The player shows `state.ota` (`ota.json`). Finished and deferred
updates never take over the screen.

**Sideloading, from the phone, for screens that can't reach the cloud.** Someone at the screen raises
its setup network. The phone opens a PIN session on the setup API (ADR 0012), as it does for setup.
The phone downloads the bundle while it is still online, from the cloud's `download_url` for that
screen (publishers and up). It checks that the setup network belongs to the same screen, then sends
the bundle in 4 MiB chunks, in order:

- `POST /v1/ota/uploads` declares the upload.
- `PUT /v1/ota/uploads/{id}/chunks/{n}` sends one chunk. A chunk sent again is accepted.
- `GET /v1/ota/uploads/{id}` says what arrived, so the phone resumes after the setup network drops.
- `POST /v1/ota/uploads/{id}/install` verifies the whole file and installs it through the same path.

A sideload ignores the install window, because someone is standing there. RAUC's signature check
means the phone is only a courier: it can't install anything NEXIQ didn't sign.

## Consequences

- A broken release reaches at most the first stage or two before it halts. Screens that took it come
  back on their old slot through the health gate (ADR 0007); only the rollback rate tells the cloud.
  The done-when test (`devicegw/ota_e2e_test.go`) runs this over a simulated fleet.
- The engine is idempotent and runs on any worker. One tick's offers fit in a minute, so a large fleet
  takes minutes to reach a stage, which is intended.
- The cohort hash is stable, so a paused and resumed rollout offers the same screens.
- Update state is split three ways: the cloud's `ota_attempts`, nexiqd's `job.json`, and RAUC's slot
  status. A screen that comes back after a long outage reports its job's result against the offer it
  persisted.
- QEMU A/B runs and hardware runs stay on the self-hosted runner and the bench. CI covers the protocol,
  the engine, the daemon's state machine with a fake installer, and the OS units' shape.
