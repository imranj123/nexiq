# 0028 — Separate the proprietary consumer revision from inherited CAD

Status: Independent redesign selected by owner; implementation/qualification open · Date: 2026-10-23

## Context

The owner requires a closed, original Kernal 3 / Nexiq Board consumer appliance,
independent DDR engineering from permitted Rockchip references, recovery/DFU and
execution of owner-signed OS releases. The current RK3588 engineering CAD is an
explicitly attributed GPL-3.0 derivative of mizewei's design. Extensive repairs,
translation and new HDMI routing do not establish rights to relicense that work.
The proprietary root licence expressly preserves third-party obligations.

The common OS configuration selects GPLv3-or-later Bash. There is no RK3588
defconfig in the audited tree. CM5 verified-payload tools and OTA signatures do
not provide an RK3588 hardware root of trust. Main-PCB power sequencing and
manufacturing qualification are unfinished.

The owner additionally requested an RK3566 option and explicitly selected one
HDMI output for it, alongside the two-HDMI RK3588 model. This requires separate
independent CAD, power/memory choices and board firmware, not substitution of a
part in the RK3588 design. The [RK3566 option record](../../hardware/consumer-product/RK3566-option.md)
defines that boundary. Security mechanisms must be checked for each SoC; RK3588
OTP/signing characteristics below are not assertions about RK3566.

## Decision and proposed implementation

Preserve the current GPL engineering project and its credits. Define the consumer
revision separately in [the product record](../../hardware/consumer-product/README.md).
The owner selected independently authored consumer hardware using permitted vendor technical
references; do not seed it with the inherited schematic, netlist, layout or
imported library collection. Adequate written commercial rights from all relevant
rights holders are the alternate route. Neither route is complete today, and
the prior design exposure is disclosed rather than labelled a clean-room result.

Replace development headers with internal factory/service access. Retain an
intentional service recovery control and independently available MaskROM entry;
remove customer access to interactive consoles. Final interface population and
enclosure controls must be reviewed before CAD implementation.

Select a board-specific ROM-authenticated boot flow and authenticate every later
executable/configuration through the installed root. Independently signed rescue
must survive root-slot corruption. RockUSB/MaskROM is the low-level service path;
any DFU interface is a bounded transport inside authenticated recovery, not a
raw-write or script-execution backdoor. Hardware configuration and software
policy must support recovery even after secure boot is enabled. Select these
mechanisms, protected rollback state, debug controls and their schematic/BOM
requirements in a trust-architecture gate before hardware freeze. Implement and
qualify the software chain after the board-specific platform exists.

Reconcile the final target and recovery software inventory with the owner-only
signing policy before provisioning. Do not remove notices, skip source delivery
or assume a proprietary application relicenses the kernel and utilities. Audit
GPLv3 installation-information duties and any relevant LGPL obligations; select
compliant dependencies and validate any replacements. Do not weaken the user's
security requirement silently to accommodate the current image.

Retain an irreversible provisioning gate. First validate signing artifacts and
positive boot/restore on unfused pilots. Then provision sacrificial units only
under a separate reviewed owner-authorized ceremony, and test fused rejection,
normal/service recovery and key custody/disaster recovery for the selected
chip/ROM revision. Do not program production root-key hashes or lock fuses until
those tests pass and the owner authorizes production provisioning. Root key replacement must
not be promised for the documented single-root RK3588 OTP flow.

## Consequences

The existing PCB remains GPL-derived and on manufacturing hold. Its engineering
measurements can inform requirements and fault analysis but do not certify a
closed product. New component/layout choices, possible layer-count changes and
board-specific software require more than a final cosmetic pass. Existing
eight-/ten-layer DDR examples do not qualify the inherited six-layer stack.

There is no new PCB, BSP, signing integration or fuse programming in this record.
ADI/TI/Rockchip and other candidate circuits need their own provenance review
before reuse. Actual supplier stack, source-rights review, SI/PI, power closure,
thermal, security and pilot test evidence remain release prerequisites.

## Alternatives

Relabelling the existing PCB as proprietary would contradict the recorded
derivation. Retaining it as a GPL commercial product is technically possible
but does not meet the owner's requested closed hardware goal. Removing recovery
and test access with development features makes field repair/manufacturing
harder without establishing secure boot. Plain DFU writes and RAUC-only signing
leave parts of the boot chain unauthenticated.

## Acceptance

Trace every consumer CAD/library/firmware input to authorship or adequate rights;
review the actual shipped target/recovery/service-tool licences. Complete native
CAD checks, actual-stack DDR/SI/PI, electrical power/reset and mechanical/thermal
qualification. On RK3588 pilot hardware prove signed boot/recovery, reject
wrong-key/modified/unsigned/old-epoch images, close alternate-boot/debug bypasses,
and recover from update power loss and corrupted storage. Only then approve the
production key ceremony and release manufacturing artifacts.

## References

- [Evidence audit](../../hardware/consumer-product/source-audit.md)
- [Recorded original source licence](../../hardware/kernel3-rk3588-min-6l/source/README.md)
- [GPLv3 consumer installation information](https://www.gnu.org/licenses/gpl-faq.en.html#Tivoization)
- [KiCad official-library exception](https://www.kicad.org/libraries/license/)
- [RK3588 secure boot implementation](https://pengutronix.de/en/blog/2026-06-19-rk3588-secure-boot.html)
- [U-Boot DFU](https://docs.u-boot.org/en/latest/usage/dfu.html)
