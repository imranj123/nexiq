# Certification and market access

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

What a NEXIQ screen needs before it can be sold in the EU, the UK and the US, and where the
evidence for each requirement lives. This is an engineering checklist, not legal advice: a test
lab and counsel confirm the list for the actual product (board, radio module, power supply,
enclosure) before the first sale. Lab testing is a launch item (`docs/launch/go-no-go.md`).

A screen is radio equipment: Wi-Fi and Bluetooth, through the CM5's module or the board's radio
part. That decides most of the list.

## European Union (CE marking)

| Law | What it asks of us | Evidence | Status |
|---|---|---|---|
| **Radio Equipment Directive 2014/53/EU**, art. 3.1(a): safety | Electrical safety of the product with its power supply (EN IEC 62368-1), and RF exposure (EN 62311 or EN IEC 62479) | Lab report | ☐ Lab |
| RED art. 3.1(b): EMC | EN 301 489-1 and -17, with EN 55032 and EN 55035 for the multimedia side | Lab report | ☐ Lab |
| RED art. 3.2: radio | EN 300 328 (2.4 GHz), EN 301 893 (5 GHz). The module's own reports may cover this, if its integration conditions (antenna, placement) are kept | The module's reports, plus the lab's spot checks in our enclosure | ☐ Lab |
| RED art. 3.3(d), (e), (f): cybersecurity (Delegated Regulation (EU) 2022/30, applied since **1 August 2025**) | EN 18031-1 (network), -2 (personal data), -3 (fraud) | The mapping below; a lab or self-assessment against EN 18031 | ☐ Assess |
| RoHS 2011/65/EU and (EU) 2015/863 | Restricted substances in every part | Suppliers' declarations; the board's BOM (`hardware/`) | ☐ Collect |
| WEEE 2012/19/EU | Registration as a producer in each country we sell to; the crossed-out bin mark | Registrations | ☐ Register |
| **Cyber Resilience Act (EU) 2024/2847** | Reporting since **11 September 2026**; everything else from **11 December 2027**: secure by design, an SBOM, a support period, vulnerability handling, technical documentation and conformity assessment | The mapping below; `docs/security/vulnerability-handling.md` | Reporting ☑ in place; the rest ☐ by Dec 2027 |

Radio equipment is covered for safety and EMC by RED itself, so the Low Voltage and EMC
directives don't apply alongside it. A screen with no radio fitted would fall under them instead.
Confirm the CRA product category with counsel. A digital signage player isn't listed as an
"important" product as far as we can see, which would allow self-assessment against harmonised
standards once they exist.

The EU declaration of conformity lists every law above and the standards used. The technical file
keeps the lab reports, the design (`hardware/`, `docs/adr/`), the SBOM and the risk assessment
(`docs/security/threat-model.md`) for 10 years.

## United Kingdom (UKCA)

- **Radio Equipment Regulations 2017**: the UK twin of RED. The same tests, with UKCA marking and a
  UK declaration. CE marking is still accepted in Great Britain for now; check the date when
  we ship.
- **PSTI Act 2022**: applies to products sold to consumers. It requires no universal default
  passwords (release images lock root and every console, and each screen has its own identity key),
  a published way to report vulnerabilities (`SECURITY.md`) and a published support period.

## United States (FCC)

| Rule | What it asks of us | Status |
|---|---|---|
| 47 CFR Part 15 subpart C: the radio | Covered by the module's FCC grant, if we keep its integration conditions (approved antenna, no changes to the module). The label says "Contains FCC ID: …" with the module's ID | ☐ Check the module's grant and conditions |
| Part 15 subpart B: the rest of the electronics | The whole product is a digital device: test it, and issue a Supplier's Declaration of Conformity. Use Class B: screens go into cafés and shops, but may be used in homes | ☐ Lab, then SDoC |
| Labelling and the user manual | The Part 15 statements (15.19, 15.105) | ☐ Write them |

US retailers and insurers usually also want a safety listing from a recognised lab (UL/CSA
62368-1). It isn't an FCC rule.

## How the product meets the cybersecurity requirements

The same evidence serves EN 18031, the CRA's essential requirements and the PSTI Act.

| Requirement | How NEXIQ meets it | Evidence | Gap |
|---|---|---|---|
| No default passwords | Release images lock root and every console, checked on each built image; a screen is identified by its own key and claimed by its organization | `os/security/audit-release.py`, `os/tests/lockdown.sh`, ADR 0006, ADR 0018 | — |
| Secure updates | Signed RAUC bundles, A/B slots with fallback, staged rollouts that halt themselves | ADR 0009, ADR 0015, `os/tests/rauc.sh`, `devicegw/ota_e2e_test.go` | — |
| No going back to a vulnerable version | RAUC's install floor; a security epoch checked at boot | `os/tests/rauc.sh`; plan A1–A5 | The boot-time floor (A1–A5) |
| Integrity at boot | The verified boot chain on the CM5 | ADR 0019, `os/verified-boot/` | Not yet on hardware (plan D) |
| Protected data at rest | An encrypted data partition, keyed to the board (designed; images build plaintext today) | ADR 0020, `os/tests/data-security.sh` | Implementation and bench acceptance of ADR 0020 |
| Least network exposure | Only the setup API and Bluetooth during setup; an outbound cloud link | `docs/security/threat-model.md` | — |
| SBOM | CycloneDX for every image | `build.sh <board> sbom`, attached to each `device-v*` release | — |
| No known exploitable vulnerabilities at release | A release stops on an unwaived critical | `os/security/cve-scan.py` | Today's criticals (plan C2b) |
| Vulnerability handling and disclosure | A public policy, an internal process, CRA reporting | `SECURITY.md`, `docs/security/vulnerability-handling.md` | A named deputy |
| A support period | Published security updates for a stated period | — | The owner decides it (at least five years for the CRA) |
| Keys kept safe | Release keys in an HSM, behind a recorded ceremony | `os/rauc/README.md` | The ceremony (plan E) |
