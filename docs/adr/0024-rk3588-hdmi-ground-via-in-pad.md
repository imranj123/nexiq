# 0024 — RK3588 HDMI1 BGA transitions and return copper

Status: Proposed layout trial; fabricator acceptance required · Date: 2026-10-15

## Context

The lower HDMI1 implementation needs all eight TX1 signals out of the processor
corner. The documented non-crossing escape removes three existing Ground
dog-bone vias and crossing Front Ground links. The resulting native layout
isolates U37.AN7, a Ground ball at (145.459,116.697) mm. Leaving it isolated is
unacceptable. A search for an adjacent conventional via is obstructed by the
surrounding signal channels, an unused AP7 pad, and Bottom power copper.

## Decision

Trial 0.35 mm copper / 0.15 mm hole through vias centered on AN7 (Ground)
AM3/AN3 (HDMI1 clock), and AP4 (HDMI1 D0N),
with 0.10 mm signal necks inside the short BGA breakout. Shift the two adjacent
escape channels by 0.01 mm to preserve the existing outer-layer track rule. Each is an intentional via-in-pad exception and
requires filled, copper-capped construction: IPC-4761 Type VII / VIPPO. Ordinary
mask tenting or ink plugging is not a replacement. Keep the existing six-layer
stack; no blind or laser microvia is selected by this trial.

The via land extends beyond the original 0.30 mm BGA pad; verify the combined
copper and mask aperture with the assembler. Preserve every processor pad's
identity, net and location. The trial restores one Ground dog-bone
via and changes three adjacent Ground vias plus the existing TX0 REXT via to
0.35/0.15 mm. Move R34 on the Bottom layer and reroute its calibration link
without changing the 8.2 kΩ resistor, net, or processor connection.

Five ordinary tented signal vias complete the eight transitions. D0P uses a
0.35/0.15 mm via; D1P/N and D2P/N use 0.30/0.15 mm vias. The existing Bottom
DDR_RESET line has a local reroute with its original width and endpoints.
The source HOST0 and HDMI0 lane copper is retained.

A notch in the GND2 encoder-power pour restores Ground under the existing USB
host pair. The shared HDMI_VDDA0V85_S0 feed originates at RK806 U40.NLDO3;
its firmware voltage setting and combined TX0/TX1 load still need verification.
An initial supply transition at (155,121.65) mm changed the nearby HDMI0 return
field and added 48.86 mΩ nominal trace resistance over the compared feed section.
Those are actionable review findings, not evidence of a qualified power rail.
The retained replacement uses a tented transition at (155,118.3) mm and
0.60 mm PWR/GND1 copper north of HDMI0. Its routing guard includes the
projected HDMI0, USB and VDD_LOG geometry. Native review finds no new
HDMI0/HOST0/VDD_LOG trace-projection loss or retained Ground1 component split.
The owned Top PHY-feed approach has a small projected-edge Ground crescent
change at its existing via, explicitly unqualified. HOST0 return-field loss
from the signal antipads remains. Full CPU-via-to-PMIC-via nominal trace
resistance is 54.76 to 107.13 mΩ; combined load and voltage margin are open.
Do not accept the older close-via route merely because it passes DRC. Supply
resistance, reference coverage and plane connectivity remain open acceptance
conditions; DRC and retained bypass links alone do not qualify them.

Native clearances, all Ground connections and
reference-plane contact must pass before accepting the trial. Eight signal transitions are now present in the trial. Coupled lane runs,
support circuitry and electrical qualification remain separate unfinished
requirements; this decision does not release the board.

## Consequences

Suppliers must quote and accept the exact via location, hole/land dimensions,
fill and cap process, BGA pad geometry, coplanarity and X-ray inspection. Include
these instructions in the final fabrication drawing and supplier packet.
Fabricator confirmation and the final stack/impedance review remain prototype
release gates. Do not represent advertised process availability as acceptance
of this board or promise a particular price.

## Alternatives considered

The first relocated USB-host pair crossed GPU power copper and was rejected.
Ordinary off-pad vias around AN7 did not meet the all-layer spacing screen in
the current escape. A blind microvia would change the manufacturing stack and
is not selected. A different complete breakout can supersede this proposal if
it restores the Ground ball with a simpler checked process.

## References and acceptance

[JLCPCB BGA guidance](https://jlcpcb.com/help/article/bga-design-guidelines---pcb-layout-recommendations-for-bga-packages)
recommends a filled-via inner diameter of at least 0.15 mm and an outer solder
land of at least 0.35 mm. [PCBWay via-in-pad guidance](https://www.pcbway.com/pcb_prototype/PCB_Via_in_Pad.html)
describes filling and plated caps for BGA soldering. These sources support a
trial process choice, not board-specific DFM approval. Keep the status proposed
until native CAD checks, complete HDMI1 routing and supplier acceptance resolve
this process requirement.
