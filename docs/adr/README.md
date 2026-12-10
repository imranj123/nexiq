# Architecture decision records

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

Each record states one decision, the context that forced it, and what it costs.
Records are immutable once accepted: a change of mind is a new record that
supersedes the old one.

| # | Decision | Status |
|---|---|---|
| [0001](0001-web-sessions-and-tenant-hosts.md) | Host-scoped cookie sessions for the web, org-bound bearer tokens for mobile | Accepted |
| [0002](0002-identity-memberships-and-platform-staff.md) | Global users with org memberships; platform staff as a separate identity | Accepted |
| [0003](0003-tenant-isolation.md) | Tenant isolation in the schema: composite foreign keys plus forced RLS | Accepted (roles amended by 0011) |
| [0004](0004-code-first-openapi.md) | Code-first REST contract with Huma, OpenAPI 3.1 generated and committed | Accepted |
| [0005](0005-jobs-and-device-delivery.md) | River for background jobs; outbox + LISTEN/NOTIFY doorbell for devices | Accepted (device side completed by 0012) |
| [0006](0006-device-identity.md) | Device identity is an ECDSA P-256 key generated on the device | Accepted (implemented by 0012) |
| [0007](0007-appliance-partition-layout.md) | Appliance partition layout with an updatable boot region | Accepted (frozen before first unit ships) |
| [0008](0008-uboot-environment.md) | U-Boot environment stored raw and redundant on the boot medium | Accepted (frozen before first unit ships) |
| [0009](0009-ota-signing-pki.md) | OTA signing PKI: offline root, HSM/KMS intermediate, CRL, anti-rollback | Accepted (frozen before first unit ships) |
| [0010](0010-delivery-pipeline.md) | Build once, promote by digest; push-based Helm; Gateway API edge | Accepted |
| [0011](0011-rls-by-settings.md) | Row-level security keyed by settings, not by Postgres roles | Accepted (amends 0003) |
| [0012](0012-device-protocol-v1.md) | Device protocol v1: keyed sessions, cloud-issued pairing, pulled manifests, local setup lockdown | Accepted |
| [0013](0013-media-pipeline.md) | Media pipeline: direct uploads to the bucket, a worker that converts for each board, delivery by checksum | Accepted |
| [0014](0014-billing.md) | Billing: plans as data, entitlements per organization, Stripe as the source of truth, signage-aware dunning | Accepted |
| [0015](0015-ota-updates.md) | OS updates: staged rollouts that halt themselves, installs through a root unit, sideloading from the phone | Accepted |
| [0016](0016-mobile-releases.md) | Mobile releases: an install per environment, EAS builds, updates promoted by approval | Accepted |
| [0017](0017-licensing.md) | Licensing: proprietary, with an end-user licence for the apps and screen software | Proposed |
| [0018](0018-ble-setup.md) | Setting screens up over Bluetooth LE, with the setup network as the fallback | Accepted |
| [0019](0019-cm5-boot-trust.md) | Authenticate the CM5 boot chain through the installed root | Accepted design; hardware gates open |
| [0020](0020-board-bound-data.md) | Encrypt CM5 DATA with a device-unique secret | Accepted design; hardware gates open |
| [0021](0021-hardware-device-identity.md) | Use a factory-registered secure-element signing key on CM5 | Accepted design; hardware gates open |
| [0022](0022-independent-appliance-recovery.md) | Keep rescue independently trusted and require local consent for DATA loss | Accepted design; hardware gates open |
| [0023](0023-rk3588-board-power-and-outline.md) | RK3588 80 × 80 mm outline, lower HDMI and protected dual-input power | Accepted design; CAD integration and hardware gates open |
| [0024](0024-rk3588-hdmi-ground-via-in-pad.md) | Trial a filled/capped through Ground via for the HDMI1 BGA breakout | Proposed layout trial; fabricator acceptance required |
| [0025](0025-nexiq-shell.md) | The TV interface is part of the OS: a native shell that owns the display | Accepted |
| [0026](0026-os-major-versions.md) | NEXIQ OS major versions: 0 is what has shipped, 1 is the shell | Accepted |
| [0027](0027-rollback-floor.md) | A security epoch and a monotonic floor against rollback | Accepted design; hardware gates open |
| [0028](0028-nexiq-consumer-hardware-and-boot-trust.md) | Separate proprietary consumer hardware from inherited CAD; qualify RK3588 trusted recovery | Independent redesign selected; implementation/qualification open |
| [0029](0029-host-rhea-system-ui.md) | Host Rhea system UI inside the shell, retaining display ownership and media isolation | Accepted design; opt-in implementation and hardware gate open |
| [0030](0030-protected-local-management.md) | Separate local management from content with daemon sessions and a private socket | Accepted design; opt-in implementation, image and phone delivery pending |
| [0031](0031-local-developer-access.md) | Require local sign-in for an OS 1 developer image and its diagnostics | Accepted for development, Pi console qualification open |
| [0032](0032-independent-hdmi-playback.md) | Keep one DRM owner and run separate content for an assigned HDMI port | Implemented for development, hardware qualification open |
| [0033](0033-flasher-desktop-framework.md) | Build NEXIQ Flasher with Tauri 2 | Accepted |
| [0034](0034-phone-system-controls.md) | Phone system controls use live commands and device receipts | Accepted for local testing; physical qualification open |
| [0035](0035-payments-lk.md) | payments.lk as the billing provider, one provider per installation; the card comes first | Accepted |
