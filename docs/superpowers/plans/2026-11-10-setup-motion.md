# Setup motion refinement

Keep the approved Ember layouts, real setup controller and hosted Rhea controls. The shell's existing animator and compositor own presentation. No new rendering loop, blur pass or setup delay.

Acceptance: steady setup chrome; short, lightly damped content entrances; legible pairing codes within 400 ms; calm discovery/connection activity; one success arrival; input and daemon refreshes preserve in-flight entrances; reduced motion keeps positions fixed and stops decorative loops. Pending/error states must not imply success. Verify every setup fixture, manual focus, live phase changes and rapid interruption.

- [x] Add spring entrances with independent opacity timing and preserve them through focus refreshes. Regression tests for interruption and reduced motion.
- [x] Refine setup content, code, discovery, connection and success motion using shared presets. Keep actionable controls available immediately.
- [x] Run Mac and Linux sanitizer suites with hosted Rhea, inspect rendered motion and layout, and save a review clip.
- [x] Record verification and remaining physical Pi 3 checks. Commit only this task's files.

Inspection findings: initial focus resolution snapped entrances to their end, and reduced-motion entrants began displaced. Both reproductions fail against the previous tree implementation. Setup-to-setup crossfades superimposed text; opaque handoffs now retain the background while individual content springs in. The setup-method and software-update labels were truncated in their Rhea rows; two-line rows preserve the full labels and explanations.

Review artifacts: `~/Downloads/NEXIQ-Setup-Motion-Review.20261110/` includes a 24.5-second walkthrough captured from the actual hosted-Rhea renderer, all 26 setup fixture PNGs/layer trees, and a contact sheet. The video uses a deterministic 60 Hz clock, not measured Pi performance. Inspected page transitions frame by frame, 1080p pairing and a 4:3 reduced-motion failure state. All captured text and control bounds fit the viewport.

Physical Pi 3 smoothness and real phone pairing remain hardware checks. This task updates shell source and local builds; the earlier LAN SD image is unchanged.

Verification: Mac dev workflow 208/208; Mac hosted Rhea 217/217; Linux ASan/UBSan workflow 240/240, followed by 36/36 relevant checks after the last row-layout change; final hosted-Rhea Linux ASan/UBSan run 249/249. Formatting and scoped diff checks passed. The first hosted-Rhea Linux run hit a timing limit under concurrent builds and lacked the `nexiq-content` account required by its DRM-enabled build. The isolated rerun created that account in its disposable container and passed all tests without changing thresholds or disabling checks.
