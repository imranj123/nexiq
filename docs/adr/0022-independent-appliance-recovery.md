# 0022 — Keep rescue independently trusted and require local consent for DATA loss

Status: Accepted; software paths implemented, bench acceptance pending · Date: 2026-09-30

## Context

The rescuer must survive failure of the root slots it repairs. Previously recovery could use local
media but rejected cloud offers. Lost identity needs firmware access without revealing tenant data.
Ordinary rollout approval is insufficient authority to select a rescue image automatically.

## Decision

Staff explicitly approves rescue releases independently. Discovery selects the latest approved,
ready, non-withdrawn, non-halted release for exactly one board compatibility and channel. Reuse
resumable downloads, checksum checks and RAUC's baked-in keyring; HTTPS is required in release.
Serialize USB/cloud installs, reset boot trials only after successful installation and report progress.

With retained identity use authenticated recovery; firmware-only public discovery/download exposes
no tenant data, credentials, release notes or device update attempts. That path still installs only
signed compatible bundles. Anonymous discovery cannot authorize claims or prove genuine hardware.

Recovery supports wired networking and encrypted BLE Wi-Fi setup with local code comparison.
When DATA is missing, formatting requires the local owner to type the explicit erase phrase at the
recovery console. Remote admin recovery commands set a boot flag; they never grant erase consent.
The GPIO trigger enters rescue without consuming root-slot trials. Legacy lost keys require a new
identity/claim; a provisioned CM5 secure element retains identity.

Independently version recovery artifacts and approvals. Wired EEPROM fallback must fetch a signed
repair environment from our controlled endpoint; prove it with absent/broken storage. The signed
factory USB restore image is restricted because it gives raw storage access.

## Consequences

Approval withdrawal blocks new offer/download authorization; already-issued presigned URLs can
remain usable until their expiry. Downloaded artifacts still require signature verification. Network
absence must keep local repair available. Permanent storage failure requires replacement. Cloud
approval and signing keys remain separate trust boundaries. Current recovery software is not proof
of GPIO, watchdog, BLE or EEPROM behavior on a board.

## Alternatives

Treating normal rollout approval as rescue approval can install an experimental image during a
failure. Anonymous organization discovery leaks data. Automatic DATA formatting destroys ownership
and credentials while masking storage corruption.

## Acceptance

Interrupted fetch/install, wrong board/signature/keyring, revoked approval/device, both-slot failure,
DATA loss with and without local consent, offline networking, boot button, remote role checks,
watchdog and wired signed EEPROM fallback. Record rescue and OS versions separately.
