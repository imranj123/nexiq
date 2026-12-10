# 0030 — Separate local management from content access

Status: accepted. Implemented in OS 1. Pi and phone qualification remain open.

## Context

The loopback player API is reachable by content. An owner check only in the TV
screen cannot protect configuration, updates or power against a compromised media
process. Setup grants authorize provisioning and must not grant management.

## Decision

The OS 1 shell uses a daemon-owned Unix socket in a private runtime directory.
Every connection is checked against the kernel peer uid. A separately signed
Ed25519 `management` grant binds an admin/owner, device, current organization,
fresh random challenge and short expiry. Grants for setup or BLE access fail.
The shell privately claims the session bearer. The content stream exposes status
and challenge metadata and omits setup credentials, claim codes and BLE details.
The trusted shell receives those details privately and reports the first UI frame.
The daemon rechecks durable ownership before each call.

An owner can configure an eight-digit offline service PIN after authorization.
Store PBKDF2-HMAC-SHA256 (600,000 iterations), a random 32-byte salt and a 32-byte
hash in the private atomic state file. No factory PIN. Persist each failure before
returning; five failures enforce fifteen minutes of cooldown. Reboot restarts an
outstanding cooldown, since legacy Pis cannot supply a trusted wall clock. A
failed persistence operation locks management until the daemon restarts.

Sessions expire after five idle minutes or fifteen total. Status polling does not
touch idle time; actual remote input does. Reboot, explicit lock and ownership
change invalidate sessions and challenges. Ownership change also removes the old
PIN. Content telemetry and public status do not acquire authority.

## Consequences and gates

`NEXIQ_MANAGEMENT_DIR` opts the daemon in; `NEXIQ_MANAGEMENT_SOCKET` opts the shell
into the matching private transport. The OS 1 image runs content as `nexiq-content` and gives it group read access to
completed media. The shell and daemon keep their own identities. The cloud issues
a live approval after the owner or admin confirms a scanned TV code. Bluetooth
and setup-network access can upgrade one connection or setup session with separate
proof. Legacy OS 0 images keep their existing transport.

Manual updates need management authorization at the daemon. An offer marked
`fleet_policy` delegates unattended installation to the signed fleet rollout
process. Offers without that designation follow the manual update rule.

Root and signed-runtime compromise remain outside this process boundary. PIN
hashes on legacy removable storage cannot prevent offline brute force. A verified
custom-board boot chain and protected storage need independent hardware evidence.
The PIN work factor must be measured on Pi 3 before production acceptance.

No destructive reset route is introduced here. Recovery preserves identity and
content unless a separate explicit reset confirmation is implemented and approved
by the existing recovery policy.
