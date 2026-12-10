# Nexiq Board independent consumer redesign — 2026-10-23

The owner explicitly selected independent proprietary redesign after the existing
CAD's GPL derivation was explained. Preserve that project and all attribution.
This is a larger new-design track; it does not turn the repaired PCB proprietary.
The owner also selected an RK3566 one-HDMI option alongside RK3588 two-HDMI.
Apply source/trust/electrical/DDR qualification per SoC; share product requirements
and suitable independently authored work only after applicability review.
Canonical task state: claude-mem `hardware-consumer-product`; original electrical
work remains recorded separately in `hardware-remediation`.

The capability map and acceptance requirements are in
[the product record](../../../hardware/consumer-product/README.md); the decision
is [ADR 0028](../../adr/0028-nexiq-consumer-hardware-and-boot-trust.md).

## Checkpoint 1 — Evidence and product boundary

- [x] Record selected redesign route, preserve existing project and attribute its
  provenance. Acceptance: no relabelling/removal of credits or native CAD edits.
  Verify: bind/hash all 125 current native project files and source declarations.
- [x] Audit consumer/service interfaces and current software licence conflicts.
  Acceptance: separate MaskROM/recovery/power/reset functions and distinguish
  host tools from board licences; identify Bash and missing RK3588 target.
  Verify: fresh native XML export, current fragments and primary licence sources.
- [x] Finish fresh-context review and check snapshot hashes/document links.
  Acceptance: actionable findings reconciled, no false rights/boot/readiness
  claims; all local evidence references resolve. Verify before committing.

## Checkpoint 2 — Trust and source inputs before schematic freeze

Owner confirmed no official document/distributor access. Prepared the
[Rockchip vendor information request](../../../hardware/consumer-product/vendor/Rockchip-Information-Request.md)
for both variants and 10/25/50 prototype quotations. Not sent; actual documents,
rights, component selection and per-SoC security support are still pending.

- [ ] Define module specs in capability order, using vendor constraints and the
  owner's consumer interfaces. Record exact components, permitted sources,
  mechanical boundaries and verification commands. Preserve prior-exposure
  disclosure; do not copy the GPL project into the new design directory.
- [ ] Select the RK3588 boot/recovery chain and protected rollback mechanism.
  Acceptance: signed DDR-init/first stage, later-stage verification, customer
  restore, failed-storage service path and debug restrictions are feasible and
  have explicit wiring/BOM needs. Verify vendor/bootloader support against exact
  versions before choosing parts. No ROM-root fuse writes in this task.
- [ ] Obtain applicable reference revisions and exact memory documentation;
  record rights for any reused artwork/library/model and pinned firmware terms.
  Acceptance: no unresolved inherited source becomes proprietary product CAD.
  Verify source register and authorship/reference review.

## Checkpoint 3 — Independent electrical and physical implementation

2026-10-23 increment: [shared USB-C service / protected inputs](../../../hardware/consumer-product/circuits/usb-service/README.md)
independently authored from official library and manufacturer functional data.
P4 has71 physical parts,39 checked nets and22 unused pins: preserved P1 startup/
3A gate, P2 auxiliary OVP/limiting and P3 separate TPS259470L main/USB paths with
independent USB UV clamp. P4 adds PJ-063AH8A jack,6.3A fuse, SMBJ13CA TVS and
LM74700-Q1/CSD18533Q5A active reverse-polarity path. Main R20 is84.5k to preserve
running headroom after explicitly budgeted losses; the conditional bus floor is
4.0325V, not a regulated peripheral5V guarantee. There is no active source
priority, seamless-transfer, fuse-clearing or surge-rating claim.

- [x] Author and verify P4 adapter connector/protection **schematic checkpoint**.
  Seventeen tests pass:143 schematic/assembly/corner/drive and21 native package
  faults rejected,16 logic states,8-file exact isolated replay/local-library ERC
  and original author replay. Native ERC0 with stock ignored categories disclosed.
  P4 A1 SVG visually inspected. Architecture review corrected a3A resistance
  specification being applied provisionally at3.5A and USB-isolation wording.
  Native review found a gate/source swap guard gap; bind actual port positions
  and reject a real swap. Bounded follow-up review recorded in P4-review.md.
  Source/report hashes bind the evidence. Exact Q20 copper/stencil remains open.

This is still a standalone engineering schematic, not either complete board.
Next: original exact Q20 land/stencil, exact passive MPN/bias data, controlled
brownout/restart and regulated peripheral5V supply; exact per-SoC vendor inputs
before trust/schematic freeze. Real transient/inrush/current/thermal/ramp/POR/
dip/CC/ESD/SI and manufacturing qualification remain open. All existing125
GPL-derived native project files remain unchanged.

- [ ] Independently implement product schematic, protected power, sequenced
  rails, brownout/full restart, recovery straps and factory access. Resolve the
  load/headroom problems exposed by the engineering study. Verify datasheet
  pin/current/timing contracts, source budget, ERC and peer review per circuit.
- [ ] Select fabricator stack/process and route independent DDR/HDMI/power.
  Acceptance: SI/PI and package/via-inclusive DDR timing close on the real stack,
  with continuous return paths and DFM-approved BGA/via/stencil structures.
  Verify native DRC/parity, independent geometry/timing checks and simulations;
  six layers/80 × 80 mm remain targets subject to evidence.
- [ ] Implement distinct RK3588 and RK3566 OS/BSP targets and signed recovery flows.
  Acceptance: display/network/storage support, bounded signed USB restore,
  root verification, rollback and production console policy work on this board.
  Verify target tests; do not change working Raspberry Pi targets as a shortcut.
  Verify cross-variant images are rejected; one successful SoC does not qualify
  the other's boot ROM, DDR initialization, rollback or recovery behavior.
- [ ] Resolve final target/recovery/service-tool licence delivery and the
  owner-only signing policy, including any Bash replacement and dependencies.
  Verify actual build legal-info, shipped files, source/notice delivery and
  applicable installation information; a config grep is not clearance.

## Checkpoint 4 — Hardware and manufacturing release

- [ ] Test unfused pilots, then separately authorized fused sacrificial units.
  Verify all positive/negative boot/recovery paths, signed service loader, power
  loss, storage corruption, rollback, debug and alternate-media bypass tests.
- [ ] Close electrical, DDR, display, thermal, EMC and manufacturing pilot gates.
  Acceptance: actual results tied to board revision, BOM, stack and firmware.
- [ ] Prepare reviewed key custody and production provisioning ceremony for the
  owner's explicit approval. No private keys at the supplier or in the repo.
- [ ] Generate final PCB outputs, BOM/CPL, factory test/provisioning instructions
  and the requested branded manufacturing PDF from the released revision.
  Until then, historical quote files remain quotation-only and release is HOLD.

## Deviations and review findings

Original power-integration promotion is paused because the owner selected an
independent design, not further modification as a route to proprietary CAD.
Existing calculations and fault findings remain study evidence. No scratch
USB20/PLDO6 route has been promoted.

The first independent review required splitting pre-fuse and post-fuse tests
and moving trust/recovery hardware decisions ahead of schematic freeze. Both
changes are incorporated in the capability map and ADR.
The follow-up boundary review found no actionable issue. The RK3566 option review
found an inherited two-HDMI requirement in the shared dispositions; it now states
RK3588 two / RK3566 one explicitly. Evidence hashes, native service netlist claims,
archive checksums and local document links pass. Native CAD is unchanged.
