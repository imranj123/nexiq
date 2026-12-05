# Setup motion and pairing artwork

The user approved the full-width Get started sequence and asked for living bends along the opening strokes. Pairing should share its visual language, with a clearly different connecting state and contained motion.

- [x] Replace rigid opening strokes with continuously deforming curves, each with its own wavelength, phase and rate. Use one reusable GLES2 strip buffer in the existing compositor and Animator; retain hosted Rhea, Ember tokens, the later loops/radial/logo stages, automatic advance and skip behavior.
- [x] Refine pairing devices with neutral casings and flowing discovery artwork inside both screens. Connecting uses one shared page motif confined inside the phone and display; device frames remain still. Wi-Fi updates continue to animate only the affected checklist row.
- [x] Preserve animation position across daemon refreshes. Reduced motion shows static artwork, including when enabled during connection. Remove the unused continuous-flow View API from the rejected connector treatment.
- [x] Review actual-renderer captures and pass final checks: Mac development 218/218, Mac hosted Rhea 227/227, Linux ASan/UBSan 251/251, Linux hosted Rhea 260/260. New GPU coverage proves local deformation with opposite movement at separate points, unchanged layer frames and zero cache repaints. OS static suite: 1,101 assertions passed.
- [x] Export and verify Pi 3 B+ image 1.0.0-local.20261111.16, signed local update bundle, SBOM and checksums.

The user rejected the initial shaded device mockups and the subsequent connecting strands crossing device borders. The final design uses neutral device casings and contained page motion. The source is commit `6bc11b4a`; image inputs preserve the .15 OS baseline and record its existing workspace overlays by hash.

Review captures: `/Users/arshadaiyoob/Downloads/NEXIQ-Setup-Flowing-Lines.20261111/`. They use the actual hosted-Rhea renderer at a simulated 60 Hz, not measured Pi performance. Pi frame pacing, phone pairing and sustained playback still need a physical test.

Handoff completed 12 November 2026: image/rootfs/recovery checks and local update signature passed; xz integrity and streamed uncompressed SHA-256 match passed; all downloadable checksums passed. Artifacts: `/Users/arshadaiyoob/Downloads/NEXIQ-OS-1-Pi3Bplus-LAN.20261111.16/`. Docker’s stopped engine was restarted after a disk-space shutdown; seven missing temporary snapshot overlay files were restored only after matching their recorded hashes. No device storage was flashed.
