# 0027 — A security epoch and a monotonic floor against rollback

Status: Accepted design; repository parts implemented, hardware gates open · Date: 2026-10-23

## Context

Installs are already floored: `post-build.sh` writes RAUC's `min-bundle-version` as the running
version, so `rauc install` refuses an older bundle from any source, and nexiqd now refuses an older
offer before downloading it. That floor lives in the root filesystem it protects, though. Someone
with storage access can write an old, vulnerable image straight into a slot, past RAUC, and the
board will boot it. ADR 0019's verified boot chain authenticates what boots, not when it was
built. A signed old release is still a validly signed release.

Version numbers aren't the right floor either. Operations sometimes need to go back a version
(a regression that isn't a security problem), by shipping that build again under a higher version.

## Decision

- **Every release has a security epoch,** an integer kept in `os/security/epoch`. A release that
  fixes a vulnerability serious enough that no screen should ever run the old code again raises it
  (`docs/security/vulnerability-handling.md` says when). Other releases leave it alone.
- **The epoch travels in authenticated places.** The build stamps it into `os-release`
  (`NEXIQ_SECURITY_EPOCH`). `mk-slot.py` writes it, with `FLOOR`, into the root metadata inside
  the signed FIT initramfs, and into the slot's artifact record.
- **The floor is the ATECC608's monotonic counter 1** on boards that have the chip. Counter 0 stays
  free. `nexiq-se counter` reads it. `nexiq-se raise-counter N` raises it, refusing on a chip whose
  configuration isn't locked, and refusing a jump of more than 16, which would be a typo spending
  counts that can never be taken back.
- **Root raises the floor only after a slot proves itself:** `nexiqd system confirm` after
  `rauc status mark-good`, with the booted release's epoch. A failed raise is logged and tried on
  the next confirm, and never undoes the confirm. A release that fails its trial never raises the
  floor, so the fallback slot still boots.
- **The verified initramfs checks it** before mapping the root. With `FLOOR secure-element`, an
  epoch below the counter, or a chip it can't read, is fatal: it restarts, and the trusted boot
  policy falls back to the other slot or to recovery. With `FLOOR none` the check is skipped.

## Consequences

- An attacker with storage access can't bring back a release older than the floor on a production
  CM5 board. On boards without the chip (Pi 3 and Pi 4 development units) only the install floor
  applies, and the docs say so.
- Until the verified boot chain runs on hardware (ADR 0019, plan phase D), the initramfs check
  protects nothing: unsigned images can skip it. The counter still rises on confirm from day one,
  so the floor is already right when verified boot is switched on.
- Raising the epoch is irreversible on every screen that confirms the release. Recovery images
  (ADR 0022) must carry an epoch at least as high as the newest floor they may meet, or they won't
  boot. A recovery release is built with the current epoch.
- A screen with a dead secure element won't boot the verified format. This fails closed, by design;
  the unit goes back to the factory.
- The ATECC608 counter counts to 2,097,151, far more than a product will ever need.

## Alternatives

- **Pi OTP bits as a counter.** There are few of them, and privileged software can read and write
  them; the secure element is purpose-built.
- **A floor file on DATA.** Storage access resets it.
- **The version itself as the floor.** It blocks legitimate rollbacks and burns counts on every
  release.

## Acceptance

On sacrificial CM5 units: a release with a higher epoch raises the counter only after it confirms;
a failed trial leaves it alone; an older-epoch slot written directly to storage doesn't boot and
the board falls back; a missing or unlocked chip fails closed; and recovery boots at the current
epoch. Record the counter before and after each step.
