# 0026 — NEXIQ OS major versions: 0 is what has shipped, 1 is the shell

Status: Accepted · Date: 2026-10-22

## Context

OS images carry a semver version (`NEXIQ_OS_VERSION`, stamped into `/etc/os-release` and the RAUC
manifest as `min-bundle-version`). Everything released so far is `0.x`. The native shell (ADR 0025) is a
different system: a different display stack, boot sequence and process model. People, support and the
apps need a name for "which system is this screen on" that is simpler than a version number.

## Decision

- **Everything released as `0.x` is NEXIQ OS 0.** The native shell ships as **NEXIQ OS 1**, `1.0.0`.
  Later majors are NEXIQ OS 2, 3, …; minor and patch releases within a major are ordinary updates.
- **Semver stays the machine version.** `/etc/os-release` adds `NEXIQ_OS_MAJOR=1` and
  `PRETTY_NAME="NEXIQ OS 1"`. Anything that shows the version to people (TV About, admin, mobile) shows
  "NEXIQ OS *N*" with the full version beside it, derived from the semver major.
- **OS 0 lives on the `os-0` branch**, cut from the last 0.x release. It takes security and field fixes
  only, until the fleet has moved. `main` is OS 1 and does not carry the OS 0 stack.
- **0 → 1 is a normal A/B update.** If OS 1 fails the health gate, RAUC boots the OS 0 slot again, so
  OS 1 images carry no copy of the old player. Once a slot is confirmed on 1.x, `min-bundle-version`
  refuses 0.x bundles.
- The migration bundle advertises the source board's OS 0 compatibility ID.
  The installed OS 1 root keeps its own compatibility ID for future updates.
  The bridge includes both the root and boot images from one unattended build.
- **A new major is for a change in what the system is** (display stack, process model, partition
  layout, protocol major), recorded in an ADR. Features ship as minors.

## Consequences

- Support and customers can say "OS 0" or "OS 1" without reading version strings.
- Two branches to maintain while the fleet moves; fixes to OS 0 are kept small.
- Boards that can't run OS 1 (if any) stay on OS 0 and keep getting `os-0` fixes; the cloud offers each
  screen only bundles for its board and major.
- Rollouts of 1.0.0 use the staged, self-halting rollouts of ADR 0015.
