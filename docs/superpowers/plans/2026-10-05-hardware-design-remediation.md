# Hardware design remediation — 2026-10-05

User request: fix the findings from the RK3588 board review. Execution follows
`using-agent-skills`, `planning-and-task-breakdown`, and `incremental-implementation`.
The canonical task state is claude-mem list `hardware-remediation`.

## Contract

Preserve the six-layer construction and source archive. The active outline is
80 × 80 mm, expanded after the lower-HDMI mechanical review and the user’s
instruction to continue through manufacturing readiness. The user has
reopened HDMI1 implementation, confirmed that it must face the lower board edge,
and accepted two protected 5 V inputs. Retain HDMI0. Keep an incomplete HDMI1
placement/routing trial separate from the active fabrication design.
Do not weaken electrical or manufacturing checks to hide violations. Keep every
change reviewable and check schematic/PCB parity and regenerated fabrication data.
Never describe unmeasured boot, impedance, thermal or production behavior as proven.
The pre-existing board plan remains historical context; this plan tracks corrections.

## Ordered work

- [x] Assembly: honor all explicit NC/DNP instructions, fix C406's footprint,
  and reject ambiguous/unorderable BOM or mismatched placement exports.
  Verify with failing regression tests, hardware tool tests, parity and BOM/CPL export.
  Done: U22 and five assembled `/NC` resistors excluded; other explicit NC symbols
  marked DNP consistently. C406 footprint corrected. Export now fails on audit or
  placement errors. 95 tests pass; parity 0 with 26 waivers; 591 placements at that stage. Further PCB/package reconciliation exposed 90
  resistors assigned 0201 stock for 0402 lands; matching catalogue selections and
  regression checks implemented. Final counts are in `fab/BOM-AUDIT.md`.
- [ ] Physical DRC: test narrower drills on offending vias with copper unchanged,
  review connector holes and mask geometry, and check component bodies/courtyards.
  Verify with DRC before/after, drill geometry and schematic parity.
  Partial: libraries synchronized, all 606 pad geometries preserved; 15 passive placements and ten local
  track endpoints changed after trial DRC, clearing 16 assembly overlaps, selective
  via drills and three unused copper items corrected. A further seven passive moves, four local endpoints and one local decoupler
  branch clear seven more overlaps. The 80 × 80 mm outline and 14 mm lower-hole
  shift clear two further overlaps; all retained copper and pad nets/geometries
  pass the native preservation audit. Ten further small-component moves and 46 local endpoint edits clear nine
  overlaps with all vias and differential copper preserved. H1/U29/U30 now relocated tolower-left expansion with22newtracks/3vias
  and allpreviouscopper retained. Six furthermechanicalmoves and3localendpoints clear eight overlaps,
  with all1,743vias/differentialcopper preserved. DRC18errors/0warnings;
  16courts and2USBholes remain; headerPTH/courtyard conflicts cleared.
- [ ] ERC: correct imported passive/electrical pin types and invalid empty footprint
  assignments. Account for true supply sources and net ties explicitly.
  Verify ERC without disabling error checks or declaring every IC pin passive.
  Partial: known pin types and caches repaired, 700 virtual symbols annotated.
  131 tool tests; ERC 3 errors/1 warning. Known RK806/RTL8125BG models verified,
  21 traced sources, all28 virtual shorts reconciled;12 merged waivers removed.
  Reserved BG regulator footprints/copper removed and pin40 directly grounded.
  Input/HDMI port protection and TVSS classification remain open.
- [ ] Power: implement the accepted two protected 5 V inputs with reverse-current
  isolation. A regulated 5 V / 5 A adapter is the starting capacity, pending a
  measured worst-case load budget. USB-C power is enabled only for advertised 3 A;
  recovery/data can use the main adapter. Respect USB-C source limits. Check the part's voltage/current
  limits, datasheet circuit, pin map, routing and DRC/parity before release.
  Draft checkpoint: `design-work/power-inputs/` contains the editable dual-eFuse
  circuit and local libraries, 0-error/0-warning ERC, an exported-netlist contract
  check and eight mutation tests. A separate regulated HDMI-power draft passes ERC0/0
  and its static audit, with eleven mutation tests. Three cross-draft reference
  tests include existing DNP parts. USB permission requires a sustained 3 A decode
  and valid auxiliary supply. PDF inspected. Active PCB integration, connector
  drawing/stencil validation and hardware ramp/transition testing remain open.
- [ ] HDMI1: fit a connector on the lower edge, restore the support circuit,
  and complete all four paired signal routes plus DDC/HPD/CEC and protected 5 V.
  Verify mechanical drawing, through-board mounting clearances and full DRC/parity.
  Partial: source-bound mechanical trials in `design-work/hdmi-fit/` confirm
  no connector findings at the lower edge on 80 × 80 mm, with two lower holes
  moved 14 mm. At 80 × 66 mm the same location has pad/tab collisions. The active
  outline now uses this expansion. Support circuitry and routes are absent from the trial;
  no new connector has been added to the fabrication design.
- [ ] DDR/qualification: audit actual routing geometry and timing constraints,
  record fabricator impedance requirements and exact boot/thermal acceptance gates.
  Provide honest pending measurement states for items requiring a real board.
  Audit delivered: 136 DDR nets in `DDR-ROUTING-AUDIT.csv`; boot, eMMC, DDR and
  thermal evidence gates recorded in `qualification.json`. Field-solver and timing
  review remain open; no DDR reroute or laboratory qualification claimed.
- [ ] Fabrication release: regenerate BOM/CPL/Gerbers only from checked source;
  prevent a clean BOM audit from being interpreted as a cleared board order.
  Run the hardware suite, ERC, DRC, parity and the release gate; document remaining
  blockers, change counts and manufacturing options.
  Implemented source/report-bound release gate and explicit REVIEW-ONLY export.
  Ordinary fabrication export remains blocked while design checks are unresolved.

## Baseline

KiCad 10.0.6: ERC 371 errors/3018 warnings; DRC 404 errors/371 warnings;
0 unconnected items; parity 0 after 26 explained waivers. Tool suite: 92 passes.
Assembly export: 597 parts, 93 lines; U22 incorrectly fitted; C406 footprint blank.
Hole clearances: 199 violations, 0.1512–0.1985 mm against 0.20 mm.

## Constraints and external evidence

- JLCPCB supports 0.20 mm drilled vias; smaller drills can improve clearance
  without moving high-speed copper, but order options and cost change.
- A field-solver result for the actual stack and measured DDR margin are required
  before claiming signal integrity. Closed-form estimates are screening tools.
- Board-specific RK3588 software, flash/readback/cold boot, thermal operation and
  factory yield require hardware access. A document or a passing Python test
  cannot satisfy those gates.
- User's other repository changes and the untracked legacy CAD directories are
  excluded from this work and from commits.

## Earlier verification and deviation (superseded by Oct-7 checkpoint)

156 tests pass; parity zero with 14 eMMC-ball waivers; BOM/CPL 590 parts,
91 lines and 590 unique placements. ERC remains 3 errors/1 warning;
DRC 18 errors/0 warnings, zero unconnected items. The normal exporter rejects
this revision. Preservation evidence covers every retained pad and all retained
high-speed copper against `7c3fe24`, with the Ethernet cleanup explicitly recorded.

The requested complete redesign is not finished. Power architecture/load budget,
connector mechanical qualification, physical placement review and a fabricator
field-solver result are required before the remaining layout can be released.
Actual board measurements are required for production qualification. No passing
results, blanket power flags or relaxed clearance exceptions were invented.


Latest incremental checkpoint: two isolated electrical proposals pass native
ERC and static audits. Duplicate reserved references were corrected against all
active/DNP parts. Seven additional active placement fixes pass native DRC with
zero added findings and zero opens. The active outline now follows the 80 × 80 mm mechanical proposal with the
lower mounting holes shifted 14 mm. CAD integration
and routing are still open; these checkpoints do not complete the redesign.

Package increment: USB4085-GF-A and PJ-063AH drawings checked; RPW and
TPS63000 lands/stencil corrected with geometry regressions. DVDT rating guard
added. Isolated native package DRC0/0, both draft ERC0/0 and static audits pass.
TPS63000125µm stencil acceptance and U74 supply ramp remain integration gates.

## Oct-7 reproducible integration checkpoint

Active CAD is80×80mm with source-bound7DRC/3ERC errors and zero opens;
release remains HOLD. The isolated integration resolves the schematic source
errors and input connector/clearance findings. It now includes main sense-side
reverse-polarity isolation, a selected local output capacitor, explicit main
current routing and all-added copper-net checks on native reload.

Five exact0402 auxiliary bypass capacitors now sit within2mm of their IC
supply pins, with local supply/ground routes. Seven local USB detection and
eFuse controls have been routed; two cross the GPIO fan-out using four
explicit tented vias. Trial native ERC/static audits/parity pass;184 tool
tests pass. The current routing checkpoint has68 opens and three named
legacy dangling endpoints. Protection integration is still confined to the
reproducible scratch trial, with evidence under design-work/power-integration.

Next: USB raw/protected/auxiliary rail paths and balanced recovery data,
HDMI feeds/HDMI1 support and signals, host-power voltage correction, exact
procurement and full placement/SI/DFM review. Fabricator field-solver and
physical RK3588 qualification remain external gates. No fabrication release
or ordering has been authorized or claimed.


### 2026-10-12 — auxiliary reset margin correction

U77/U79 now use TPS3808G30DBVR and the enable divider uses15K/30K1%.
The conservative TPS709 envelope is3.207..3.393V, including its full10mV
line-regulation allowance. Static startup headroom is284.35mV after a20mV
remote supply/ground budget; the controller retains28.15mV static falling
headroom above2.7V. Released-reset and asserted-reset qualification loading
are audited separately. Fresh-context review identified and corrected both
load-state and rail-envelope calculation gaps; no further scoped circuit
change was required. Dynamic recovery/fast collapse still require pilot tests.

187hardware tool tests pass. Fresh native scratch ERC/static audits/parity
pass, all306newcopper/74footprint nets survive native reload; DRC retains only
three named legacy dangling endpoints and68opens. The editable proposal and
source-bound evidence are saved; active CAD remains7DRC/3ERC and fabrication
HOLD. Long auxiliary/raw paths, USB power/data, HDMI1/feeds, host regulation,
exact procurement and DDR/DFM/pilot qualification remain open.


### 2026-10-12 — USB protected output and validation guards

U73OUT now connects through a0.3mm local neck, rear spreading copper and
six tented0.5/0.2mm vias to the existing filled5V plane. Whole via-land disks
must lie inside filled plane/spreader geometry; bounding boxes and sparse
samples are insufficient. Reload checks now validate added zones as well as
tracks/vias/pads, including the spreader's explicit net/layer/connection mode.

Native pre/post DRC must prove the intended U73 pad6 open closes, exactly
one VCC5 open disappears, no other net's open count changes and no added
output copper remains open. The independent review found and resolved these
open-connection and zone-identity proof gaps.191tool tests pass; current
native trial has313added track/via items,5added zones and74placed footprints
with preserved nets, only3namedlegacydangling warnings and67opens. Current,
voltage-drop and thermal acceptance remain pilot work; this is an unreleased
integration trial. Active CAD and fabrication status remain7DRC/3ERC HOLD.


### 2026-10-12 — front auxiliary control routing

Seven local reset, sense and enable nets now route on the front layer. A
native before/after check proves exactly 13 local connection closures, with
no change to other net open counts. The independent review identified a
missing retained-zone check after this phase; control routing now preserves
both existing copper and zone net identities across native save/reload.

192 hardware tool tests pass. Fresh trial ERC/static/parity checks pass with
14 existing eMMC waivers; all 395 added tracks/vias, five zones and 74 placed
footprint nets are verified. Native DRC has three named legacy dangling
warnings and 54 opens. Cross-board controls, raw/auxiliary rails, recovery
data and HDMI1 remain unfinished. Active CAD stays 7 DRC / 3 ERC errors and
fabrication HOLD. See the front-control routing review and source-bound
checkpoint reports for the exact scope.

### 2026-10-12 - cross-board control checkpoint

- [x] Close CC_OUT1, CC_OUT2, USB_ENABLE and USB_CC_RESET_H in the unreleased trial.
  Source/destination/escape/long phases preserve retained geometry; final native
  contact/annulus/net checks pass. C441 uses a short off-pad ground-plane return.
- [x] Strengthen native physical contact proof and pad/via/drill screens through
  scoped reviews and regressions. 205 tests and a fresh full native trial pass:
  ERC/static/parity0, 815 new tracks/vias +5zones +74FP, 3 legacy warnings/50 opens.
- [ ] Complete raw/auxiliary rails, recovery data, HDMI feeds/HDMI1, host power,
  procurement, solver/DFM and pilot qualification. Active CAD remains HOLD.

The contact travels to China on 2026-10-13 and requested quotations for10-50
boards. A separate quotation-only brief for10/25/50 is being prepared now;
this deadline deviation does not turn the unfinished design into a release.

- [x] Deliver the travel-deadline quotation-only brief:17 visually inspected
  pages, native active board views and candidate schematics, provisional
  655-component trial /57-component HDMI1 supplement and590-part reference CSVs,
  source manifest,10/25/50 pricing worksheet and10-file byte-verified ZIP.
  Saved under hardware/kernel3-rk3588-min-6l/output/pdf/; commits5491fe8/af8c9ca.
- [ ] Regenerate a final manufacturing PDF/package after CAD/qualification
  release. The travel packet explicitly records fabrication HOLD.

- [x] Recheck lower HDMI against the newer protected-power placement. Native
  scratch fit finds6USB4conflicts with C447/C448 and a rear5V trace; the earlier
  fit is not approval of the current placement. Supplier brief updated.
- [ ] Relocate converter parts/5V trace and reserve USB4's actual PTH/pad
  geometry on all layers before continuing HDMI1 integration.

### 2026-10-13 - lower HDMI and sense checkpoint

- [x] Relocate converter input capacitors/VIN filter branch and reserve actual
  mounting lands. Complete lower-connector native fit adds0findings.
- [x] Add short off-pad input-cap ground returns; final native full In1 annuli pass.
- [x] Integrate Q23 raw sensing feed with exactly six new items, native50→49
  closure, source-bound contacts and complete retained physical/stack proof.
- [x] Complete scoped reviews/regressions and a fresh full native run:214tests,
  ERC/static/parity0,826copper+5zones+74FP,3legacywarnings/49opens.
- [ ] Finish USB raw/auxiliary/data, HDMI1 support/four-pair escape and feeds,
  host regulation, procurement and fabrication/physical qualification.

The lower connector conflicts are resolved for this power trial. Active CAD
remains unchanged/HOLD; this checkpoint is not manufacturing release.

### 2026-10-13 - auxiliary supply checkpoint

- [x] Close all14 auxiliary3.3V connections with a repeatable source-bound
  recipe:45 own control tracks replaced,624 new copper,2 rotated footprints.
- [x] Verify final native ground annuli and whole retained physical/stack
  geometry; fix false fracture-bridge failures using copied, unfractured fills.
  Real KiCad regression retains hole/outer-boundary rejection.
- [x] Review and validate conservative saved-copper drop:15.518mV supply plus
  explicit1mV ground allowance,20mA/85C, stated copper/barrel/etch conditions.
- [x] Complete224 tests and fresh native auxiliary02 run: ERC/static/parity0,
 1405newCu+5zones+74FP,3legacywarnings/35opens; lower HDMI fit0addedfindings.
- [ ] Finish USB raw/data/CC, board5V andHDMI feeds, HDMI1 restoration/four-pair
  escape with close ground returns,hostregulation,procurement/DDR/DFM/pilot.

HDMI via-bank experiments remain rejected: native hole clearance0.1941mm below
0.2mm, and no complete return-transition topology. Active CAD remains HOLD.

### 2026-10-13 - protected 5 V feed checkpoint

- [x] Route main/USB fault pull-ups and HDMI converter input; exactly16 new
  copper objects close35→32 opens with no other-net count/participant delta.
- [x] Verify final full plane/trunk annuli, actual six-layer lands and exact
  through drilling. Add native regressions for curved objects, removed lands
  and extra machining; preserve all three documented legacy warnings.
- [x] Accept only source-bound native contact aliases for the capacitor tree.
- [x] Trim two existing front 5 V zone vertices50um after direct/native review;
  preserve its via, neck, all original contacts and unchanged clearance rule.
- [x] Run233 tests and fresh native five-volt05 pipeline: ERC/static/parity0,
 1421Cu/5zones/74FP,3legacywarnings/32opens; lower-HDMI fit0new findings.
- [ ] Complete remaining USB/HDMI routing and layout, host power, procurement,
  impedance/DDR/DFM and physical qualification; issue final manufacturing PDF.

HDMI0 isolated-supply trial reaches29 opens without additional native findings,
but its bypass placement and local input decoupling require improvement before
acceptance. Whole-cell relocation collided with retained USB control routes and
was rejected. These experiments have not changed active circuit CAD.

### 2026-10-14 - HDMI0 physical routing checkpoint

The separate unreleased design-work/hdmi0-cell checkpoint closes HDMI0 supply and
protection controls, adds local input bypass C463, and improves C455/C460 lands.
Native saved refill finds0physicalerrors/2legacyUSBwarnings/24USBopens. Six local
returns have full GND1/GND2 annuli; four AUX GND1 returns and foreign USB anchors
are preserved. Complete23-padlowerHDMIfit adds0findings; exact frozen replay
reproduces the whole physical geometry. Paired fit/replay snapshots are archived.

Fresh review found and corrected optimized-Python replay guard and recipe-type
bypasses. All245hardwaretests pass. Schematic/BOM/hierarchy and capacitor sourcing
reconciliation remain open; this checkpoint does not alter active circuit CAD.
USB routing, lowerHDMI1support/escape,hostregulation,DFM/impedance/pilot and final
manufacturing PDF remain unfinished. Active CAD remains7DRC/3ERC and HOLD.

### 2026-10-14 - HDMI0 paired schematic/PCB checkpoint

The complete unreleased project in design-work/hdmi0-integrated reconciles C455/
C460 package and candidate procurement fields, adds local input C463, and restores
the three PCB hierarchy associations without changing physical primitives. All
existing native netnodes/component identities/multiunit instances are preserved.
Fresh native ERC0/staticaudits0/parity0(14eMMCwaivers) pass. Native DRC remains
0physicalerrors/2USBwarnings/24opens; local/retained ground annuli still pass.

Fresh review caught a missing imported-symbol library table entry; corrected and
independently reproducedERC0. Current1498sourceinstances,656provisionalfittedBOM
rows and hash-bound CAD/shared-library evidence are archived.249tests pass.
Effectivecapacitance/sourcing and remainingUSB/HDMI1/host/DFM/qualification work
remain open; active root CAD and quotation-only PDF remain fabrication HOLD.

### 2026-10-14 - USB-C configuration routing checkpoint

38addedCCcopper items, including3tented0.3/0.15mm vias, close all4CCconnections
in the unreleased trial. U81 moves0.25mm south. Its one netted GND pad remains
in the frontpour. Native refill reshapes the original broad SIG1 3.3V pour
without changing its outline or losing any of4203previously full named-net-zone
via annuli. Retained physical objects/stack, USB raw/data copper and native open
participants are preserved, allowing only the owned ESD pad shift.

Independent optimized frozen replay and native refill reproduce the final PCB
byte-for-byte:0physicalerrors/2legacyUSBwarnings/20opens. Parity0(14waivers),
255tests and complete23padlowerHDMIfit0addedfindings pass. Archive:design-work/
usb-cc. USB raw supply/recovery data, local eFuse bypass placement, HDMI1, host
power, sourcing/impedance/DDR/DFM/pilot and final manufacturing PDF remain open.
Active root CAD stays7DRC/3ERC/HOLD.

### 2026-10-14 — remote USB raw supply and close bypasses

The unreleased paired project in `design-work/usb-remote` closes all six remaining
RAW supply opens. The six remaining opens are recovery DP/DM only; native saved
refill has zero physical errors and the same two legacy data-via warnings. Fresh
native ERC is zero and parity is zero with the same 14 eMMC waivers. Every
schematic byte is unchanged from the accepted input-cell project.

C438/C459 retain their packages and values and move to close Bottom sites. Actual
RAW centerline paths to U75/U78 are about 2.18 mm/one via and 3.82 mm/two vias;
projected pad distances are 1.101/1.055 mm. Dedicated Bottom/GND1/GND2 returns
and an eFuse ground-pour stitch restore all local ground connectivity. The 92
new copper items remove no predecessor copper. All other physical objects/stack
and all 4,213 previously full named-zone via annuli remain unchanged/full.

The 74.718 mm auxiliary RAW feed uses Bottom and Front segments with a 7.618 mm
SIG1 bridge and two transitions. A rejected all-SIG1 feed split two existing
supply pours. The final route preserves those supplies and the lower HDMI body
reservation. Conditional 20 mA DC path bounds give 14.577 mV including the stated
1 mV ground allowance; finished-copper/width/barrel assumptions require supplier
confirmation. Charging/transients/current/thermal measurements are not covered.

USB recovery routing, main input bypass, host voltage margin, lower HDMI1,
procurement/DC bias, impedance/DDR/DFM and pilot qualification remain unfinished.
Active root CAD and supplier PDF remain fabrication HOLD / quotation only.

### 2026-10-14 — close main-input bypass

The paired unreleased `design-work/main-input-bypass` checkpoint replaces C437
with the same selected 1uF/35V/0603 TDK candidate used in the other input cells.
Its Front RAW pad sits opposite U72.IN5; a 1.5 mm/0.3 mm neck reaches a tented
0.5/0.2 mm RAW via and the retained Bottom main-input feed. The dedicated GND
return at (116,143) has full Front/GND1/SIG1/GND2/Bottom annuli. Two obsolete
capacitor branches are removed; all other input-current copper/vias remain.

Fresh independent review accepted exactly four added copper items, one changed
footprint and C437 candidate fields only, unchanged 788-component netnode graph,
all 4,228 retained annuli, ERC zero, repository graph parity zero with 14 waivers,
zero physical DRC errors/two legacy warnings/six recovery-data opens. Dynamic
behavior/effective capacitance/sourcing/current/thermal qualification remains.

Native schematic parity separately reports 597 identical inherited capped
issues in source and final. Review samples found PCB assembly flags/values/
purchasing fields that differ from schematic, and internally contradictory C1
procurement details, besides generated-name/no-connect representations. These
require reconciliation before final CAD handoff; graph parity does not cover
assembly/purchasing metadata. Source-bound evidence and representative pointers
are archived. USB recovery, lower HDMI1, host voltage margin, full sourcing,
stack/DDR/DFM/pilot and final manufacturing PDF remain open. Fabrication HOLD.

### 2026-10-15 — USB recovery layout completed

- [x] Close the six recovery-data opens and reconcile ESD/indicator placement.
  Paired `design-work/usb-recovery` native DRC0/ERC0/opens0, graph parity0
  with14waivers; independent review accepted50newCu/24ownedremovals/5FPmoves/
  1reference-notch,4233annuli retained, all other physical objects/netnodes
  unchanged. Local LED footprint changes one silk segment only. Reference and
  current-path limits are recorded in the checkpoint README; no SI or release
  qualification is claimed.
- [ ] Continue lower-HDMI1 breakout/support routing, inherited assembly/name/
  sourcing reconciliation, host supply margin and final pre-fabrication gates.
  Native597metadataissues persist unchanged. Active rootCAD and PDF remainHOLD.

### 2026-10-15 — HDMI1 eight-ball transition checkpoint

- [x] Retain a paired, independently reviewed partial breakout in
  `design-work/hdmi1-breakout`: eight TX balls reach through vias, four intentional
  VIPPO locations including Ground; 74 added/45 removed Cu and six modified
  objects only. Native zero physical errors/opens, eight unfinished-via warnings,
  ERC zero; 4,231 retained annuli, unchanged 30 schematics and pad identities.
- [x] Correct review findings beside HDMI0 and beneath VDD_LOG. Ground1 retained
  component membership remains intact. The owned PHY feed's small projected-edge
  crescent is an explicit exception; HOST return-field loss at signal antipads
  and shared-feed trace resistance 54.76→107.13 mΩ remain unqualified.
- [ ] Restore lower connector/support and close coupled lanes/controls; resolve
  supply load/voltage margin, reference/SI, sourcing/metadata, stack/DDR/DFM/pilot
  gates before root promotion or manufacturing PDF. This archive remains HOLD.

### 2026-10-15 — lower HDMI1 protected port-power checkpoint

- [x] Restore lower USB4 and route U71/U69, dividers, bypasses and protected
  output. Paired `design-work/hdmi1-port-power` has native physical DRC0/errors,
  opens0, eight unchanged unfinished BGA warnings and ERC0. Retains 4,232 full
  source zone contacts, adds six local ground returns; 121 new physical objects,
  one removed orphan DVDT via, no modified source physical objects.
- [x] Close fresh review findings: restore local C43218nF and move R191 pull-up
  behind isolation. Independent second review found no further scoped issues.
- [ ] Reconcile Rockchip connector1uF versus switch-local18nF arrangement, fix
  matching HDMI0R190 pull-up, restore/select remaining HDMI1 support and route
  coupled lanes. Shared PHY rail allocation/sequencing, metadata and final
  pre-fabrication gates remain open. RootCAD/PDF remain HOLD.

### 2026-10-16 — HDMI output capacitor and fault protection correction

- [x] Add both connector 1µF bypasses, local HDMI0 switch18nF and move
  HDMI0R190 pull-up behind isolation in paired `design-work/hdmi-output-bypass`.
  Final independent review accepted; native physical errors0/opens0/eight
  unchanged unfinished BGA warnings/ERC0;4,261 retained full zone contacts.
  ThreeFP/28Cu added,22oldsegments/onevia removed;onlyR190pad1net changes.
- [ ] Resolve dual-PHY regulator architecture using the higher guide prose
  bounds (882mA at0.75V,400mA at1.8V beforeotherloads); guidefigure has lower
  conflicting bounds. No supply reassignment made. Complete HDMI1 support/
  coupled lanes, metadata and all remaining fabrication gates.

### 2026-10-16 — preserve main power while opening HDMI1 corridor

- [x] Archive independently reviewed main 5 V reroute: 17 new 2 mm Top
  segments, one removed straight bus, no other physical changes; all21 power
  field vias/4266 full zone contacts retained, native0errors/0opens/8same
  warnings. Conditional resistance increase and unqualified current/thermal/
  host margins documented in `design-work/main-5v-corridor`.
- [ ] Finish relocated HDMI1 protected power cell, coupling capacitors, ESD
  and differential routing. Complete support/PHY rail and release gates.

### 2026-10-16 — HDMI1 interface placement and protected cell

- [x] Restore8corrected220nF0201caps/twoESDarrays; move11power parts and route
  protected cell/controls/short connector fanouts. Paired interface-cell has
  native0physicalerrors/ERC0,16expectedHSopens/16viawarnings;4237retained
  contacts/15newfullGroundreturns/noSMDviaoverlap. Correct newSMDflags and
  local footprint references; document shared-feed trade-off.
- [ ] Finish four coupled paths and controls/PHYrails. Investigate DDR_RESET
  detour through the proposed Bottom corridor using its existing transition
  vias; preserve all ground traces and review before accepting a reroute.
  Keep manufacturing/PDF release on HOLD until all prerequisite gates close.


### 2026-10-16 — bounded DDR reset bridge

- [x] Archive reviewed `design-work/ddr-reset-bridge` (359e1248…92dad):
  3 Bottom reset segments replaced by11Cu, 2ordinaryvias, other Source geometry
  and30SC unchanged;0physicalerrors/ERC0/16sameHSopens+warnings,4312contacts.
  Second independent review closes reference-margin/return findings.
- [ ] Review and implement a coordinated six-layer floorplan correction for
  the four HDMI pairs. Initial Top-capacitor trials collide with existing
  power/control geometry and are discarded. Candidate U60/C423 relocation,
  ground-guard changes and main5V transfer positions require explicit owned
  deltas, connectivity/return/current proofs and native review. Suggested rigid
  power-field translations and flip-in-place U60 have concrete conflicts;
  select native-clear placements before routing.
- [ ] Close HDMI1 controls/PHY allocation, metadata and all release gates;
  root manufacturing and final PDF remain HOLD.

### 2026-10-16 — retain HDMI1 corridor candidate for review

- [x] Preserve paired `hdmi1-corridor-candidate`, Source359e1248 to f84a68ea:
  native0physicalerrors/ERC0,8processor-side opens/16unfinishedviawarnings;
  all4312accepted-source contacts retained/noSMDviaoverlap. Explicit owned
  auxiliary/I2C, Topcoupling/ESD, shortpowerfeed and resetcontrol changes.
- [x] Complete independent implementation review on 17 October. Resumed
  review of exact frozen Source359e1248/targetf84a68ea found no actionable
  bounded-contract failure; native topology, partial/full contact and retained
  reference probes are archived under `checks/independent/`. The initial quota
  failure is retained in review status. Operating/SI/current/release gates stay open.
- [ ] Complete processor-side coupled paths and reference checks, then
  HDMI1controls/PHYrails, metadata and fabrication prerequisites. Root/PDF HOLD.


### 2026-10-17 — complete four-lane connectivity checkpoint

- [x] Freeze paired `hdmi1-four-lane-candidate` dd6fa3f7…4b535: native0DRC/0opens,
  all4353 source contacts retained/noSMDoverlap;30SC/metadata unchanged.
  Native guards, geometry lengths, reference probes and independent data-core
  outputs retained; parent reviewer statements explicitly distinguish unsaved
  transcript evidence from replayable artifacts.
- [ ] Optimize nominal P/N lengths and inherited terminal spacing/return paths.
  CPUskew1.814/4.339/1.271/0.918mm and0.45/0.65mm terminal interpair gaps remain.
- [ ] Complete HDMI1controls/PHYrails/metadata and supplier/SI/current/DDR/DFM/
  pilot release gates; root and final manufacturing PDF HOLD.

### 2026-10-18 — retain nominal HDMI1 matching candidate

- [x] Preserve paired `hdmi1-nominal-routing`, dd6fa3f7 source to 6f29a1f6 target:
  native physical DRC/ERC/opens zero, all 4,361 source full contacts retained,
  no moved-via/SMD overlap, source Port routing and all 30 schematics unchanged.
  Nominal CPU/Port P/N differences are below 0.000501 mm; new long-core unrelated
  pair clearance is at least 0.769759 mm outside declared terminal/launch regions.
- [x] Resolve independent findings: Core15 new 0.3388/0.700 mm core gaps and
  Core17 four short-connector compensation overlaps. Fresh Core19 review finds
  no further bounded failure; continuous reference checks and replayable evidence
  retained. Nominal centerline matching is not SI/timing qualification.
- [ ] Qualify explicit terminal coupling, D1N hairpin self-proximity and return,
  inherited launch exceptions and meander delay against the supplier stack.
- [ ] Finish DDC/HPD/CEC/TMDS support and PHY rails. Scratch DDC/HPD schematic
  now restores selected population and adds SDA gate 1k/100pF C0G timing network;
  native ERC and exact SDA/HPD net assertions pass. PCB work remains in progress.
- [ ] Reconcile metadata, close all remaining release gates and regenerate the
  final manufacturing package/PDF. Root manufacturing status remains HOLD.

### HDMI1 control/calibration continuation — 18 October

- [x] Restore and independently check the DDC/HPD schematic, SDA 1 kΩ/100 pF
  gate network and R170 population; ERC 0. Preserve the other 29 sheets.
- [x] Route R170 and relocate/restore HDMI0 R34 calibration without changing
  matched HDMI traces; native physical DRC 0, all 4,361 prior full contacts
  retained, independent actual-fill review finds no bounded contract failure.
  Save the paired `hdmi1-control-calibration` checkpoint with 30 opens/HOLD.
- [x] Complete the local control layout and CPU/connector links. Early local
  experiments exposed placement/courtyard conflicts; none is accepted solely
  because routing exists. Fit actual native copper/holes/courts and recheck.
- [ ] Obtain supplier approval for the fifth filled/capped AN1 via, including
  the 7.071 µm offset and combined 0.35 mm via/0.30 mm BGA land geometry.
- [ ] Complete remaining CEC/TMDS/PHY/metadata/qualification and final drawing
  presentation before promoting CAD or issuing a manufacturing PDF.

- [x] Retain independently reviewed local DDC/HPD routing (`7ee49001…`): ten
  local groups connected, native physical DRC 0, 11 external links open. Nine
  support placements/orientations refined; actual Source Ground connectivity
  and full-width reference coverage retained. Native archived regression passes.
- [x] Connect both supply feeds and connector/ESD/cell controls in `a556b55d…`.
  Reject the first SIG1 feed because it split VCC_1V8_S3; the reviewed replacement
  keeps that filled plane unchanged. Fresh independent native refill confirms
  physical DRC 0, three CPU opens, no retained Ground/power split or Source
  contact loss. Protected HDMI1 5 V detour retains width and bypass connections.
- [x] Complete and independently verify three CPU control escapes/links in
  `7452ca31…`: native DRC/ERC/opens 0, all 4,361 nominal-Source full contacts
  retained. Resolve the first review's close HPD/DDR corridor and the second
  review's two SIG1 reference gaps. Third review finds no remaining scoped
  contract violation; all 985 Source components and applicable contacts survive.
  Record fifteen edge Ground-via edits and one shifted Ground segment, including
  intentional annulus/barrel reductions, remaining SCL coupling and 0.0365 mm
  HPD reference margin. Extend portable reference guard to SIG1. SI/current,
  functional support, supplier and release gates stay open; root/PDF HOLD.

### 2026-10-19 — dual-PHY lifecycle and supply acceptance

- [x] Record the enclosing 882-mA/400-mA provisional PHY loads and exact shared
  I/O-domain separation requirements in
  `hardware/kernel3-rk3588-min-6l/design-work/hdmi-phy-power-contract/README.md`.
- [x] Review the LT8616/LT3072 retained-S3 proposal before implementation. Reject
  output-only fault supervision and an enable-only restart chain: source collapse
  can precede PMIC reset, and residual 1.8-V charge defeats cold-start ordering.
  Preserve the read-only findings; no new regulator architecture or CAD accepted.
- [ ] Close early-warning/hold-up, all-rails rearm, exact component/headroom,
  reset/S3, hot copper/thermal and whole-board power budgets before PHY CAD promotion.
  Continue other independent assembly/layout work while these remain open.

### 2026-10-19 — native assembly values and placement exclusions

- [x] Create paired `design-work/assembly-metadata` from CPU42 with identical
  physical copper/pads/zones, 585 corrected PCB Values, 53 filled blank schematic
  symbol units and intended R33 DNP/four mounting-hole exclusions. Native export
  contains 700 component positions, with every onboard DNP and mounting hole absent.
- [x] Verify native DRC0/ERC0/opens0, exact 954-net/3,662-node Source preservation,
  zero graph differences with the same 14 waivers, exact replay, bounded independent
  reviews and preservation-checker regression mutations. Bind all Source project
  files and complete metadata-change report contents.
- [ ] Finish purchasing-field conflict resolution and generated net-name parity.
  The 398 remaining native parity entries are capped field/net categories, not
  a claim that the whole remaining inventory has been enumerated.
- [ ] Complete PHY/CEC/TMDS and all supplier/electrical/physical qualification
  gates before promoting root CAD or manufacturing/PDF outputs.

### 2026-10-19 — selected-part purchasing metadata

- [x] Create paired `design-work/purchasing-metadata` from frozen assembly Source.
  Refresh 643 exact selected-part records (108 catalogue identities), including 49
  added supplier numbers; no order-code substitutions. Correct stale descriptions
  and datasheet links and mirror all schematic user fields to PCB.
- [x] Verify zero physical DRC/ERC/opens/field-parity findings; exact copper,
  filled zones, geometry and 954-net/3,662-node schematic graph preservation.
  700 native placement rows are byte-identical to Source. Native-file/report replay
  is exact. Bounded review's duplicate-property guard omission fixed and fixture
  rejected; no actual scoped CAD defect found.
- [ ] Resolve the remaining 55 missing supplier numbers (34 groups), H1 identity
  and USB2 current sourcing; catalogue identity does not certify electrical ratings
  under load, fit, thermal behavior or production availability.
- [ ] Reconcile generated net aliases and isolated unused-pin net metadata,
  then continue PHY/CEC/TMDS and qualification; root/fab/final PDF remain HOLD.

### 2026-10-19 — native net names and isolated unused pins

- [x] Reconcile 86 imported aliases and 43 slash-escaped names through 1,736
  Source net-name occurrences, retaining all connected groups, geometry, filled
  zones and netclass pattern matches. Use native KiCad netlist evidence because
  legacy XML removes escaping. Assign native explicit no-connect metadata to
  517 physical pads; preserve all other CAD and all schematic/rule bytes.
- [x] Native physical DRC/ERC/opens remain zero; native parity is now exactly
  the same 14 omitted U41 lands listed in the existing eMMC graph waivers.
  Repository graph comparison has zero differences using those same exceptions.
  Native CPL700 is byte-identical to Source; optimized replay and full parsed
  preservation proof pass. Independent bounded review finds no scoped violation.
- [ ] Resolve U41 package-land omissions against selected Samsung mechanical
  data and actual surrounding copper; inherited waivers are not manufacturing
  acceptance. Continue sourcing, PHY/CEC/TMDS, electrical and supplier/pilot
  qualification before root CAD promotion, fabrication or final PDF release.


### 2026-10-19 — eMMC full153 engineering checkpoint

- [x] Restore14 actual package lands, explicitly isolate NC/RFU and select the
  local full153 library in both schematic units. Remove duplicate paste graphics.
- [x] Resolve local electrical clearances with bounded escape changes and two
  passive moves. Add10U41 VIPPO sites; supplier filling/capping remains required.
  Remove the redundant D4 transition and shorten D0 pull-up wiring.
- [x] Persist native fills and verify0DRC/ERC/opens/native parity plus unwaived
  graph parity; preserve4,998 full contacts,6,990 anchors and475 anchored plane
  components. Native CPL700 changes only two placements and U41 footprint name.
- [x] Measure nominal fast-bus paths against Rockchip Table3-23: at most two vias,
  maximum clock/data mismatch1.914745mm<3.048mm. Actual timing/impedance remain open.
- [x] Complete bounded review, exact36-file replay and Source/library proofs.
  Add `hardware/CURRENT-ENGINEERING`; open the current board and visually verify
  lower HDMI1 so the older root project is not mistaken for the continuation.
- [ ] Qualify the ten eMMC filled/capped vias, mask/paste/stencil, remaining return
  distances and small terminal reference gaps with the selected stack/assembler.
  Resolve whole-board PHY/reset, CEC/TMDS, sourcing, electrical/DDR/SI/pilot gates
  before root promotion, final fabrication exports or manufacturing PDF release.
- Deviation: a proposed Bottom D7 route crossed existing CLK/CMD and was discarded.
  A GND1 window supports its legal SIG1 route instead. D6 remains2.025mm shorter
  than Source copper but still meets the guide's nominal clock/data limit; no
  unqualified meander was added merely to reproduce the original copper length.


### 2026-10-19 — Kernal 3 / Nexiq Board English project

- [x] Create `hardware/nexiq-board/Kernal3-Nexiq-Board.kicad_pro` from the accepted
  full153 eMMC checkpoint. Translate active CAD wording and bundled custom
  libraries into English; rename project instances and the notes sheet together.
  Retain technical warnings, original attribution and GPL-3.0 provenance in English.
- [x] Apply Kernal 3 / Nexiq Board native titles and visible PCB text; retain logos.
  Inspect the front silkscreen and translated notes; native editor shows the new
  project title and the lower HDMI1. Move CURRENT-ENGINEERING to the new project.
- [x] Bind 127 source files, 125 final native/library files and native reports.
  Exact reconstruction under Python -O, source connectivity and selected-part
  identity checks pass. Preserve all 13,656 segments, 1,961 vias, 416 filled zones
  and 712 footprint geometries/positions; DRC/ERC/opens/parity and graph differences
  remain zero. Three isolated NC descriptions use native-compatible English names.
- [ ] Continue existing electrical/stack/SI/assembly/sourcing/pilot qualification
  before manufacturing release. Branding does not qualify the hardware.
- Scope: original archives, frozen engineering checkpoints and the historical
  quotation packet retain their original identities; current CAD is English-only.


### 2026-10-19 — full-board manufacturing geometry and mounting drills

- [x] Inventory all2,057 physical drilled holes and1,961 vias from current native
  CAD; check slot rotation and full shape collisions independently. Record527
  via-land/SMD candidate sites,483 drill intersections and115nominal0.15mm vias.
- [x] Correct32 peripheral mounting drills0.7→0.4mm and the matching local module.
  Preserve all4 central3.2mm holes and exact remaining native CAD. Retain mounting
  islands' isolation; disclose reduced satellite barrel conductance. NativeDRC,
  opens and schematic parity remain0; exact source-bound reconstruction passes.
- [x] Resolve the fresh review's inaccurate Ground wording. Independent full-native
  diff, isolated-island connectivity,16slot shapes and unpruned collisions agree.
  Provisional nominal via/via and pad/pad screens now have0failures; mixed-spacing
  interpretation, tolerances and actual supplier process acceptance remain open.
- [ ] Approve actual stack/impedance, fill/cap/mask/stencil requirements for the
  whole board, not only new eMMC sites. Finish electrical design before prototype
  release, then powered pilot measurements before production qualification.


### 2026-10-19 — retained power-source allocation review

- [x] Independently trace both3A PMIC source channels, retained PLDO branches and
  the Ethernet LAN_CORE converter input. Preserve primary document hashes/pages
  and actual net memberships in the current qualification record.
- [x] Establish that nominal2.0V-to1.8V does not meet the strict>0.2V headroom /
  VCC11≥2.0V conditions for the headline PLDO ratings; the provisional PLDO1
  enclosure is510mA before pullup loads. Retained PLDO2 IO and BUCK8 allocations
  remain unclosed. No new supply or reset circuit is accepted on that basis.
- [ ] Close the complete selected-regulator/source-current/sequence/reset/rearm
  design and implement it with native CAD validation. Confirm the performance
  envelope for the5V5A / USB3A input budgets; an async user question is pending.

### 2026-10-19 — exposed-pad paste correction

- [x] Replace inherited full-pad paste on U19 pad49 and U40 pad69 with nine
  separated openings each, approximately64% area and0.3mm stencil webs. Update
  matching local footprints. Preserve all copper/mask/routing/positions/nets and
  remaining apertures;122 of125 native files are byte-identical.
- [x] Native DRC/opens/parity0; inspect native F.Paste detail plots. Independently
  review actual CAD and exact-delta proof. Fix two actionable checker bypasses
  (duplicate refs/UUIDs and crossed polygon ordering); positive pair and four
  adversarial mutants pass/reject as expected. Second review has no new finding.
- [ ] Approve stencil thickness, aperture release and treatment of49PMIC/9LAN
  thermal vias, reflow and package-specific X-ray acceptance with the assembler.
  The correction is not supplier approval or fabrication release.

### 2026-10-19 — UART header selection and connector fit review

- [x] Resolve H1's existingC2937625 identity as XFCN PZ254V-11-03P from the linked
  manufacturer drawing. Apply matched PCB/SC purchasing fields, three1.02mm holes
  and an8.5×3.2mm courtyard accounting for the housing tolerance. Retain pad copper,
  centres, nets and UART/GND pinout. Fresh nativeDRC/ERC/opens/parity0 and full
  connected-group/pad preservation; independent review found no concrete issue.
- [x] Resolve USB2C456018 catalogue degree-sign alias against the manufacturer's
  model. Independently verify actual2.71vs2.4mm row discrepancy and2.3vs2.1mm
  shield-hole nominal difference; horizontal shield-hole pitch is undimensioned.
  Document terminal-iron test limits without assuming whole-board reflow approval.
- [ ] Close USB2 complete mechanical/soldering-process acceptance or select a
  fully specified supported replacement before fabrication. H1 still needs actual
  finished-hole acceptance, insertion, mating-envelope and assembly checks.

### Confirmed operating requirement — always-on signage

- [x] User selected always-on signage with shutdown/reboot; suspend-to-RAM is
  not required. Record in current power allocation/review. No circuit change or
  power qualification follows from this requirement decision.
- [ ] Use this requirement to close cold-start, brownout, powered-cable backfeed,
  shutdown and residual-charge restart in the replacement rail/reset design.

### 2026-10-23 — USB2 replacement and assembly clearance

- [x] Select fully dimensioned Same Sky UJ2-A-HR-G-TH. Update PCB/schematic/library
  identity, body/courtyard and two outside shield lands; retain holes/pinout and
  inner lands. Move C444/C446, correct seven local segments and add seven bridges;
  no new vias or differential routing changes.121of125 native files unchanged.
- [x] Preserve5018 Source full via-plane contacts and map7010 centre anchors /
  478 anchored components without loss/split, explicitly recording C444's new
  five-trace attachment to the same Source GND component through an unchanged via.
- [x] Native DRC/ERC/opens/parity0. Independent review: fix arbitrary final-fill
  bypass, bridge geometry/width association and failure exit status; three mutant
  probes reject. Final bounded C444 attachment review has no concrete finding.
- [ ] Obtain finished-hole, insertion, selective/wave solder, underside pallet and
  enclosure/mating acceptance. Part wave rating does not approve board IR reflow.
  Complete retained rail/PHY power redesign and all existing release gates.

### 2026-10-23 — native save identity repair

- [x] Repair only the second duplicate TX1/2 segment UUID; retain both copper
  records and every other PCB byte /124other nativefiles. Applied candidate682447…e333.
- [x] Native SaveBoard succeeds with assertions enabled. Full saved roundtrip
  preserves every root record and footprint physical data/field effects after
  declared writer normalizations; candidate and paired saved DRC/opens/parity0.
- [x] Fix three actionable guard findings: byte-newline normalization, omitted
  field effects and omitted root silkscreen. All three mutant probes reject;
  second independent review finds no remaining concrete issue.
- [ ] Continue remaining rail/current/reset design and manufacturing qualification;
  the identity correction repairs editability and does not release the board.

### 2026-10-23 - isolated PHY voltage-stage candidate

- [x] Build25-part dual MAX38908ATD+ candidate for0.75/1.8 V in a separate native
  project. Verify14-TDFN pin maps, dividers, BYP-to-OUT capacitors, minimum-load
  bleeders and conditional headroom with native ERC0 and exported-netlist checks.
- [x] Correct four actionable review findings (EN absolute limit, virtual interface
  and flags, resistor annotations, BIAS-bypass value). Nine regression checks pass;
  second fresh-context review finds no remaining bounded issue. Exact native replay.
- [ ] Complete preregulators, sequencing/reset/hold-up/rearm and retained PMIC
  branch migrations, then integrate and route. The isolated voltage stage is a
  candidate only; the accepted working PCB remains unchanged by this increment.

### 2026-10-23 — preregulators connected to PHY voltage stages

- [x] Implement two TPS62813QWRWYRQ1 preregulators at1.200/2.298V nominal and
  connect the reviewed MAX38908 cell through a native three-sheet hierarchy.
  Total51 physical parts; source-bound LDO comparison explicitly mapsC468→C501
  to avoid the existing HDMI1 capacitor reference. Working PCB unchanged.
- [x] Build local TI RWY9 copper/mask/split-paste land and select XEL4020-561MEC
  with matching manufacturer land. Native geometry/paste association checks pass;
  provisional process status retained. Correct actionable stencil-guard finding.
- [x] Native ERC0;56 components/157 pin memberships;13 netlist and4 native footprint
  mutation probes reject;17 native files regenerate exactly. Independent second
  review finds no bounded issue. Inspect three native sheets and land/paste view.
- [ ] Complete reset/sequencing/hold-up/rearm, PMIC branch migrations and actual
  capacitor/inductor/source budgets before paired working-board integration and
  power routing. This partial circuit integration does not release fabrication.

### 2026-10-23 — processor reset switch connected in power-tree candidate

- [x] Add protected TMUX1574PWR switch, default-low release pulldown,100Ohm
  current limiter and1nF endpoint filter. At valid supplies, default selects GND
  for NPOR; healthy selection passes the existing PMIC reset waveform. Future
  migration keeps PMIC/TSADC/button/110nF on RESET_L and moves only NPOR.
- [x] Build TI PW16 manufacturer land and inspect native schematic/land/paste.
  Native ERC0;62 components/185pins;19 connection and6 footprint mutants reject;
  exact19-native-file replay. Fresh independent review has no bounded issue.
- [ ] Implement the external release driver and sequencer, quantify input warning
  and hold-up/rearm, then perform paired main-board migration/routing and all
  retained source/current/DFM/stack/powered qualification. Working PCB unchanged.
