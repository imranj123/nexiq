# CM5 carrier: software and official-board acceptance first

No custom PCB is needed for this software phase. Begin with an eMMC CM5, official CM5 IO Board and
selected ATECC608 breakout. Finish the [official-board gates](../runbooks/cm5-provisioning.md)
before freezing a carrier schematic. Production signing, encryption, recovery, identity and factory
records must work on that reference setup; a custom PCB should introduce only electrical differences.

## Reference and required functions

Start from [Raspberry Pi's CM5 IO Board revision 2 KiCad reference](https://pip.raspberrypi.com/categories/1098-design-files).
Keep its revision/license and the reviewed CM5 datasheet with the later hardware project. Preserve:

- Two CM5 high-density connectors and official pin assignments, keepouts and mounting tolerances.
- Power from USB-C PD or a 12 V barrel through reviewed regulation/input arbitration. Define peak
  CM5, fan, HDMI and accessory current, startup/inrush, protection and thermal limits before choosing parts.
- HDMI output with appropriate ESD protection and controlled impedance.
- Gigabit Ethernet jack/magnetics and the CM5's Ethernet signals; use the module's PHY.
- ATECC608-class secure element on the reviewed I²C bus, pull-ups, decoupling and test access. Match
  the runtime helper's bus/address/slot to the actual board and approved factory slot policy.
- Local recovery button and status LED, with a verified bootloader GPIO alias, pull-up and debounce.
- Factory USB connection for rpiboot, nRPIBOOT access and accessible provisioning fixtures.
- Cooling/fan provision and appropriate wireless antenna clearance/connector for wireless variants.
- Battery support for the CM5's existing RTC before adding a separate RTC IC.

The [CM5 datasheet](https://datasheets.raspberrypi.com/cm5/cm5-datasheet.pdf) exposes the on-board
RTC's VBAT input (2.5–3.5 V). Review battery chemistry, charging configuration and leakage before
choosing a coin cell; a separate RTC is an option only if the measured requirements need it.

## Work and review gates

1. Schematic/BOM: derive the minimal design from the official reference, annotate bus/pin ownership,
   regulator margins, boot/recovery fixtures and assembly substitutions. Run ERC and review connector
   orientation and power sequencing. Use approved CM5 resellers; other parts may come from LCSC,
   DigiKey or Mouser, with validated footprints and available assembly inventory.
2. Layout: routine placement/routing and DRC can be automated. HDMI, Ethernet, USB high-speed
   routing, stack-up/impedance, return paths, power integrity, ESD and thermal behavior require
   specialist review before ordering. Record sign-off, fabrication stack-up and assembly files.
3. First spin: five boards after review. Use JLCPCB or PCBWay assembly as selected at procurement;
   insert CM5 separately. Bring up rails and shorts before inserting modules, then test power,
   flashing, GPIO, secure element, HDMI/EMI, Ethernet, wireless/antenna and worst-case cooling.
   Record corrections and order a second revision when needed. The first spin is a learning spin.
4. Pilot: repeatable flashing and provisioning on approved hardware, sacrificial-unit validation
   before OTP, per-unit completed evidence, then a small batch on real screens. Compare Pi 3 input
   and frame gates with the CM5 60 fps gate. Do not mark a hardware phase complete from ERC/DRC alone.

No board order, BOM freeze, irreversible provisioning or electrical sign-off has happened in this
phase. The software planner and ADRs record prerequisites; they do not replace those reviews.
