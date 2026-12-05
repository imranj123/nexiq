# 0023 — RK3588 board outline and protected dual-input power

Status: Accepted design; CAD integration and hardware gates open · Date: 2026-10-06

## Context

The imported six-layer RK3588 board has an 80 × 66 mm outline, unprotected
shared input power, and a disabled second HDMI interface. The requested lower
HDMI port conflicts with existing circuitry inside that outline. Moving the
port into a trial 80 × 80 mm outline removes its mechanical conflicts without
moving the DDR routing. The user selected a regulated 5 V / 5 A main adapter,
a second protected USB-C input limited to advertised 3 A, and recovery/data
operation while the main adapter powers the board on weaker computer ports.

## Decision

Use the 80 × 80 mm outline and shift the two lower mounting holes by 14 mm.
Retain HDMI0 and implement HDMI1 on the lower edge. Mechanical fit is checked;
the second port's electrical restoration and routing are separate acceptance
requirements.

Feed the common board rail through independent TPS259470L input protection
paths with reverse blocking, overvoltage protection and current limiting.
The main jack's UVLO/OVLO sensing is supplied through a reverse-oriented
BSS84AK P-channel MOSFET with a12V gate clamp. This isolates the low-current
sensing network from a reversed5V adapter; the main load still passes through
the eFuse. Keep the main sensing supply distinct from raw jack power, and
include its forward-drop acceptance limit in threshold analysis.
USB-C remains a fixed 5 V sink, with TUSB320LAI current advertisement decoding.
Enable its board load only after a valid 3 A advertisement and supervision.
Do not request USB Power Delivery or infer a 5 A USB-C capability.

Start the USB auxiliary LDO after raw input reaches its checked threshold,
and independently reset the CC controller after the auxiliary rail settles.
This controller reset must not depend on the current advertisement it is
needed to read. Use TPS3808G30 for both auxiliary supervision paths and
a15kΩ/30kΩ decode-enable divider. The G33 selection left only13.55mV
static release margin; G30 provides284.35mV after a20mV routing/ground
drop budget while its earliest modeled falling threshold keeps the
controller above2.7V. Verify both released-reset and timer-qualification
output loading separately; pilot brownout timing remains an acceptance gate. Keep current permission supervision separate. Maintain CC Rd
in shutdown and dead-battery states.

Use a regulated shared HDMI power supply and individually current-limited,
reverse-isolated port feeds. Qualify the actual topology, parts and routing
before replacing the old Schottky feeds. A selected adapter current rating
alone does not establish the delivered board current or HDMI voltage margin.

## Consequences

The enclosure and lower mounting pattern must accommodate the larger board.
The main input limit is approximately 4.452 A nominal, with 3.921–4.889 A
analytical corners, so the 5 A adapter is supply capacity rather than a
promise of 5 A delivered through protection. USB has a 2.917 A worst
continuous limit plus a 20 mA auxiliary design budget; transient and workload
current remain measurements.

Local manufacturer land patterns and stencil requirements become assembly
constraints. Reference capacitor curves support engineering selection models;
they do not certify combined bias, temperature and aging behavior. Actual
USB startup, source transitions, reverse currents, thermal behavior and HDMI
voltage require pilot measurements.

## Alternatives considered

Keeping the 66 mm height with a lower HDMI port produced connector and copper
conflicts. Directly combining input power lacks the requested protection.
USB-C 5 A requires a different PD design and was not selected. A current
permission delay alone cannot reset the CC controller or waive its supply
ramp specification.

## Acceptance

Complete active schematic/PCB integration, source-bound netlist parity,
ERC and DRC, assembly selections, enclosure fit, and actual fabricator stack
and impedance review before releasing prototype files. Pilot qualification
then records USB ramp/reset timing, advertised-current behavior, input/HDMI
fault tests, DDR margin, boot image, eMMC readback, thermal results and factory
test. The current CAD and outputs remain on fabrication hold.

## References

- [Hardware remediation](../../hardware/kernel3-rk3588-min-6l/DESIGN-REMEDIATION.md)
- [Protected inputs and source evidence](../../hardware/kernel3-rk3588-min-6l/design-work/power-inputs/README.md)
- [HDMI power design](../../hardware/kernel3-rk3588-min-6l/design-work/hdmi-power/README.md)
- [Recorded qualification gates](../../hardware/kernel3-rk3588-min-6l/qualification.json)
