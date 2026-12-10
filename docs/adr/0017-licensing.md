# 0017 — Licensing: proprietary, with an end-user licence for the apps and screen software

Status: **Proposed**. The owner decides this; it's recorded here so launch doesn't happen without a
decision · Date: 2026-09-28

## Context

The repository now has a root `LICENSE` (all rights reserved, copyright Arshad Aiyoob,
https://github.com/arshadaiyoob). Counsel still has to confirm the entity name. Some of NEXIQ
reaches people outside the company, and each part needs a clear licence:

- the mobile app, through the stores;
- the admin consoles, which run in customers' browsers;
- the screen software (nexiqd, the TV player, the OS images), on hardware customers may own;
- the protocol and API descriptions (`protocol/`), which third parties may want to build against.

`apps/mobile/LICENSE` is the MIT licence of the Expo project template, with Expo's copyright. It
came with `create-expo-app`, and it isn't a decision about NEXIQ's code. Left there, it could be read
as licensing the app's source under MIT.

The OS images carry open-source components under their own licences (Linux under GPL-2.0,
BusyBox, U-Boot, RAUC under LGPL-2.1, and Buildroot's packages). Distributing images brings
obligations: source offers, notices, and not locking down GPLv3 components where they apply.

## Options

1. **Proprietary.** All rights reserved in the repository, and an EULA for the app and the screen
   software (as the terms of service already assume). The API and protocol are documented for
   customers' use of the service.
2. **Source-available** (for example, BSL or the Elastic licence) for the cloud, keeping commercial
   use for NEXIQ. It invites contributions and self-hosting, at the cost of a licence to explain and
   enforce.
3. **Open source** (Apache-2.0) for the protocol descriptions and a client SDK only; the rest
   proprietary.

## Recommendation

Option 1, with option 3's split for `protocol/` if an integrator ecosystem is wanted later.

- Add a root `LICENSE` stating the copyright and "all rights reserved", and replace
  `apps/mobile/LICENSE` with it. Keep Expo's MIT notice among third-party notices, where the template
  code remains.
- EULA terms for the app and the screen software sit in the terms of service (section 5).
- The OS images: generate Buildroot's `legal-info` for every release build, publish the source it
  lists (or a written offer) with each `device-v*` release, and include the notices in the image.
  The os-image workflow can attach `legal-info` to the GitHub release.
- The apps: a third-party notices screen (licences of the bundled packages), generated at build
  time.

## Consequences

- Nobody outside the company may use, copy or modify the code without a separate agreement.
- Open-source obligations for the OS images become part of the device release checklist.
- Revisit if NEXIQ wants self-hosted customers or outside contributors (option 2).
