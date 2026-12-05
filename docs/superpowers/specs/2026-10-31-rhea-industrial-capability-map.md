# NEXIQ OS 1 — Rhea integration and production qualification

Status: owner approved and expanded on 2026-10-31; implementation follows
[the OS experience plan](../plans/2026-10-31-nexiq-os-experience.md) and ADR 0029.
Date: 2026-10-31 · Owner: Arshad Aiyoob.

## Intent and confirmed scope

Use the owner's Rhea GUI library in NEXIQ OS 1 while preserving Raspberry Pi support
and adding the custom Nexiq Board. The existing product records identify RK3588
and a separate RK3566 option; the exact board revision and first Rockchip target
still need selection. Neither is qualified by the current Pi images.

“Industrial standard” is provisionally interpreted as reliable, secure, unattended
digital signage with a supported release lifecycle. No named certification, safety
integrity level, real-time deadline or operating-temperature rating has been selected.
Those claims require separate requirements and evidence.

## Evidence and recommendation

Rhea was inspected at commit `a29d8d1957ac57d78960d8ab0330d1c7515b21a2`
from <https://github.com/arshadaiyoob/Rhea>. It is a C11 GUI library, version 0.1.0,
with an explicitly unstable pre-1.0 API. Its Linux native platform is X11 and its
implemented drawing backends are Vulkan and null. There is no implemented DRM/KMS
platform or GLES renderer in that revision. `Rbackend_register` and
`RBackendVTable` provide a public custom-renderer seam; platform integration needs
separate investigation because the platform table is internal.

NEXIQ's accepted [ADR 0025](../../adr/0025-nexiq-shell.md) instead gives `nexiq-shell`
early DRM/KMS display ownership, GLES2 rendering and input, with content isolated in
`nexiq-content`. Preserve those boundaries and first evaluate Rhea as its UI toolkit.
Do not place playlist decoding or update authority inside Rhea's widget process.

Use a GLES2-capable rendering adapter as the common baseline. Pi 3 and Zero 2 W
make a Vulkan-only migration unsuitable. Pi 4/5 Vulkan support does not solve
Rhea's missing direct-display integration. A Rockchip graphics/media stack must be
selected and measured for each actual board; sharing an ARM64 CPU architecture
does not establish display, video or boot compatibility.

Sources: [Rhea build configuration](https://github.com/arshadaiyoob/Rhea/blob/a29d8d1957ac57d78960d8ab0330d1c7515b21a2/CMakeLists.txt),
[custom renderer interface](https://github.com/arshadaiyoob/Rhea/blob/a29d8d1957ac57d78960d8ab0330d1c7515b21a2/include/rhea/rhea_backend.h),
[Mesa VC4](https://docs.mesa3d.org/drivers/vc4.html),
[Mesa V3D/V3DV](https://docs.mesa3d.org/drivers/v3d.html).

## Proposed capability boundaries

1. **`rhea-shell-adapter`** — Pin and package Rhea; adapt draw lists, textures,
   input and frame scheduling to the existing shell. First prove one Settings
   screen on the Pi 3, including text, remote focus, reduced motion, preview
   output and an overlay over playing video. Depends on no new module.
2. **`rhea-ui-migration`** — Migrate approved system screens incrementally using
   the adapter, preserving screen fixtures, preview contracts, boot continuity
   and content-process isolation. Depends on `rhea-shell-adapter`.
3. **`nexiq-board-platform`** — Establish separate Rockchip board configurations,
   device trees, boot/storage layouts, graphics/media drivers, watchdogs and
   image compatibility identifiers. Qualify RK3588 and RK3566 independently.
   Depends on no new module; graphics integration consumes `rhea-shell-adapter`.
4. **`boot-update-trust`** — Qualify board-specific verified normal/recovery boot,
   update signing, protected rollback policy, identity and key custody. Retain
   the provisioning gates in ADR 0028. Depends on `nexiq-board-platform` for
   Rockchip; existing Pi/CM5 work is evaluated per board, not inherited as proof.
5. **`production-qualification`** — Own the supported board/version matrix,
   fault tests, soak/performance evidence, SBOM/CVE triage, release artifacts,
   service recovery, support lifetime and vulnerability response. Depends on
   the shipped combination of the preceding modules.

Build order: prove `rhea-shell-adapter` on Pi 3; then migrate UI and bring up the
selected Rockchip board; qualify its trust chain; finally qualify each released
hardware/software combination. Existing Pi support stays in the release matrix.
Zero 2 W retains the existing 512 MB memory qualification gate.

## Proposed acceptance evidence

These are candidate gates for module specifications, not completed checks:

- Preserve the existing Pi 3 UI target of 60 fps and the OS's power-on-to-content
  target under 8 seconds. Record actual measurements per board; compare Rhea
  against the current shell before expanding migration.
- Exercise remote focus, text shaping/languages, screen transitions, HDMI
  disconnect/reconnect and supported resolutions, with video underneath UI.
- Kill or stall content and prove Settings/input remain available; kill or hang
  supervised services and prove bounded restart and hardware-watchdog recovery.
- Cut power during normal operation and at update/confirmation boundaries; prove
  recovery or rollback without manual reflash, and validate writable DATA too.
  A read-only root alone does not prove power-loss safety.
- Run the existing 24-hour media soak, then a proposed seven-day mixed-workload
  pilot soak with explicit memory, thermal, frame-drop and recovery limits in
  the module spec. A soak duration alone is not an industrial certification.
- Prove rejection of wrong-board, corrupt, unsigned and disallowed rollback
  images; separately test board-authenticated boot and signed rescue. RAUC
  bundle authentication alone is not installed-root verified boot.
- Attach reproducible build inputs, source/licence inventory, SBOM, vulnerability
  dispositions and recovery procedures to the exact release candidate.

## Existing work to retain and validate

Read-only squashfs, RAUC A/B updates, health confirmation, recovery, service
sandboxing/watchdogs and OS release/CVE tooling already exist. Their presence
is evidence of implementation, not proof that every target passed bench tests.
The current OS README records Pi 3 B+ hardware experience on the older player
image; it does not establish the Rhea port or OS 1 qualification.

References: [OS verification status](../../../os/README.md),
[hardware checks](../../../os/tests/hardware-checklist.md),
[launch gates](../../launch/go-no-go.md),
[consumer board decision](../../adr/0028-nexiq-consumer-hardware-and-boot-trust.md),
[RK3566 option](../../../hardware/consumer-product/RK3566-option.md).

## Assessment validation

The Rhea source was configured on macOS with its null platform/renderer,
Vulkan and web disabled, and examples/designer disabled. The initial build
compiled the library but failed linking tests because locale detection uses
CoreFoundation and the null-platform configuration does not link that framework.
Adding `-DCMAKE_EXE_LINKER_FLAGS="-framework CoreFoundation"` to the local
configuration allowed the build to complete without changing Rhea source.

`ctest --output-on-failure` then passed 18 of 19 tests. The failing
`bindings_up_to_date` check reported `bindings/go/rhea/rhea.go` as stale.
The integration baseline must address both findings in Rhea; neither is evidence
of a Linux GPU failure. Reproduce from the inspected checkout with:

```sh
cmake -S . -B build-assessment -G Ninja -DCMAKE_BUILD_TYPE=Debug \
  -DRHEA_PLATFORM=null -DRHEA_BACKEND_VULKAN=OFF \
  -DRHEA_FETCH_VULKAN_HEADERS=OFF -DRHEA_BUILD_WEB=OFF \
  -DRHEA_BUILD_EXAMPLES=OFF -DRHEA_BUILD_TOOLS=OFF -DRHEA_BUILD_TESTS=ON \
  '-DCMAKE_EXE_LINKER_FLAGS=-framework CoreFoundation'
cmake --build build-assessment --parallel 4
ctest --test-dir build-assessment --output-on-failure
```

These results check portable logic only; GPU output, Linux cross-compilation,
the Pi and custom-board hardware remain untested here. The proposal's local
Markdown links were checked for existence.

The owner approved the capability boundaries and expanded the requirements to
selectable RK3588 output modes and protected management. That approval accepts
the software direction, not completed board qualification or certification.
The implementation plan and ADR 0029 record the resulting architecture and gates.
