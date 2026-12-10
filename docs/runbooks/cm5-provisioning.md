# CM5 bring-up, recovery and factory provisioning

Current status: software foundations only. `cm5_prebuilt` is a development target; production is
blocked. No OTP has been programmed by this work. The factory planner verifies artifacts and
records pending evidence, but never executes a provisioning action.

## Bench sequence on official hardware

1. Use an eMMC CM5, official CM5 IO Board, approved power supply, wired Ethernet, keyboard, screen
   and selected ATECC608 breakout. Confirm the part's factory configuration before locking anything.
2. Build `cm5_prebuilt`, apply its generated defconfig as a separate build invocation, and run
   `os/tests/verify-image.sh cm5_prebuilt`. Flash eMMC through the official nRPIBOOT/rpiboot flow;
   verify DTB, eMMC numbering/PARTUUIDs, UART, HDMI, Ethernet, Wi-Fi/Bluetooth, cooling and watchdog.
3. Prove software behavior first: recovery GPIO's actual U-Boot name, remote admin recovery flag,
   USB/cloud resumable repair, both failed slots, lost DATA with local consent, Ethernet/BLE setup,
   and refusal of wrong signatures/board/channel. Save logs and exact artifact hashes.
4. Select the secure-element backend. Runtime expects I²C bus 1, 0x60, locked slot 0. Establish
   least-privilege helper/bus access and verify signatures, host binding and retention after DATA
   loss. Document and independently review slot configuration, key non-exportability and locks.
5. Before enabling `cm5-luks2`, allocate final DATA size and provision a device-unique 64-byte OTP
   secret on a sacrificial unit using supported Pi tooling. Factory initialization and boot trust
   must precede shipping. The runtime helper only reads OTP; it cannot provision it. Unlock fails
   closed on a missing secret, wrong LUKS header or wrong board. Local recreation erases DATA.
6. Implement/validate the verified image format and U-Boot policy in ADR 0019. Signed `boot.img`
   alone is insufficient while unsigned scripts/environment can select a kernel or root hash.
   Reject altered kernel, DTB, initramfs, installed root blocks and unsigned fallback paths.
7. Build and approve a separately versioned wired EEPROM rescue. Verify the CM5 firmware customer
   counter-signature and boot configuration; test with root slots unavailable and storage absent.
   Ethernet is required. Permanently failed eMMC needs replacement; rescue cannot repair its cells.
8. Run the [factory planner](../../os/factory/README.md). Attach evidence to the exact unit serial,
   manifest and customer public-key hash. The production allowlist must admit its registered key
   and refuse an unregistered clone and a retired/revoked unit before shipping.
9. Only after these tests pass, separately review sacrificial-unit OTP results and the exact
   production commitment. Use official Secure Boot Provisioner; never guess or retry a different
   key after programming. Re-test the provisioned unit and keep a completed record before shipment.

The factory record includes public identity, OS/recovery versions, customer public-key hash,
artifact/signature digests, slot policy/configuration evidence, fuse-state readback evidence,
allowlist-registration evidence and measured unit tests. Store encryption material only under the
chosen secret custody policy, never in logs or the unit's public record. ADR 0020 leaves optional
escrow unresolved; choose it before provisioning rather than inventing a shared fleet key.

## Recovery approval and network loss

Staff approves a rescue bundle via `POST /v1/platform/os-releases/{id}/rescue-approval` independently
of normal rollout. Discovery is exact board/channel and excludes withdrawn/halted releases. The
retained-key path is `/v1/device/recovery/offer`; lost-key firmware-only discovery is
`/v1/rescue/{compatible}/{channel}/offer`. Public responses contain firmware information only.
RAUC still verifies its baked keyring. A completed repair restores trial counters before reboot.

With no network, retain signed USB installation and the local consent UI. BLE recovery offers
Wi-Fi only; it cannot format DATA or claim an organization. A lost legacy key needs a new identity
and claim after local recreation. A configured secure element retains identity and uses authenticated
recovery after recreation. Every encrypted unlock failure stays closed; do not switch to plaintext.

A repaired DATA partition may contain no Wi-Fi profiles. Use wired Ethernet or local-code BLE,
repair, reboot and pair again. A failed storage device must be replaced. Never distribute factory
mass-storage restore images as public customer rescue.

## References

- [Official Secure Boot Provisioner](https://www.raspberrypi.com/documentation/security/secure-boot-provisioner.html)
- [Pi security architecture](https://www.raspberrypi.com/documentation/security/security-architecture.html)
- [Pi wired HTTP boot](https://www.raspberrypi.com/documentation/computers/raspberry-pi.html#http-boot)
- [Official signature tooling](https://github.com/raspberrypi/rpi-eeprom/blob/master/rpi-eeprom-digest)
