# Rhea runtime source

Source: https://github.com/arshadaiyoob/Rhea
Revision: 4ef4fabc751b000d37574dceb87931d508e8aa59 (published review branch).
Upstream review: https://github.com/arshadaiyoob/Rhea/pull/1 (draft; not merged).
Licence: Apache-2.0; retain LICENSE, NOTICE and THIRD_PARTY.md and bundled notices.

This is the source runtime subset: `src`, `include`, `third_party`, `cmake`,
`tools/rheac`, root build files and notices. No generated build artifacts are copied.

This revision includes the tested upstream build changes:
- Always link CoreFoundation on Apple: null-platform locale detection uses it.
- `RHEA_BUILD_XMLC` allows library-only cross-builds without producing a target
  XML compiler. Rhea's tests still build their compiler when requested.

NEXIQ builds this as a static hosted library with Vulkan, web, examples, tests,
tools and XMLC disabled. It has no configure-time downloads. A new source pin
requires a fresh review and reapplication/testing of these small changes.
The original generated Go-binding drift is fixed in the same upstream commit;
bindings are outside this runtime subset. `nexiq-build-fixes.patch` records the
complete change against the original a29d8d1 revision. All 19 upstream null-platform
tests pass on macOS without an external CoreFoundation linker flag.
