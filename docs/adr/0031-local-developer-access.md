# 0031 — Local developer sign-in for OS 1 diagnostics

Status: accepted for development images. Pi console and HDMI checks remain open.

A developer image is built with a dedicated, salted root login hash supplied as a
private build input. It requires OS 1 on the dev channel. On each boot the local
developer signs in before activating the shell and daemon. A root-owned runtime
directory records the activation for that boot. The image disables the ordinary
LAN preview so the developer controls do not depend on a token visible on TV.

The developer can display frame timings and open registered screen fixtures from
the console. Fixtures run without the device daemon and do not write provisioning,
ownership or management state. The developer commands, image marker and activation
drop-ins are excluded from release images and checked by the release audit.

Physical control of the removable card can replace a Pi image. The console gate
controls normal use of the development build. Authenticated boot on custom
hardware remains a separate qualification requirement.

See [developer runbook](../runbooks/os1-developer.md).
