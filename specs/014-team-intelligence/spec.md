# LIST and shared team intelligence

**Status** LIST, SUMMARY, and DISTRESS are implemented.

## Known planets

- **FR-001** Retain [discoveries](../013-scan/spec.md#shared-team-intelligence)
  for the discovering team within its game. When LIST includes a known
  planet, return its coordinates, current allegiance (including neutral)
  and current BUILD count at command execution. Apply requested filters
  to those current values. No friendly ship needs to remain in range.
- **FR-002** Use one consistent session snapshot. Reflect completed
  captures, construction and fortification damage on the next query.
  Do not reveal pending commands, nearby ships or hidden planetary devices
  through the planet record. Keep device discoveries private to the
  capturing player even after the team learns of the ownership change.
- **FR-003** Remove destroyed planets from current listings. On
  [starbase conversion](../012-planet-capture/spec.md#build), retain
  the location for teams that knew the planet. Replace the planet entry
  with the base in applicable listings. Never return both at that location.
- **FR-004** Enforce [Void visibility](../004-galaxy-model/spec.md)
  for each recipient at query time, even after prior discovery. Apply
  identical rules to CLI and [automated clients](../006-automated-players/spec.md).
  Provide structured coordinates, allegiance and BUILD count, including
  zero, without requiring clients to parse display text.

## Friendly ship reports

- **FR-007** LIST shows the current position and shield percentage of a
  friendly ship detected by local sensors even if either radio is down.
  Outside effective sensor range, require a successful report from the
  friendly ship's transmitter to the requesting ship's receiver. Apply
  Void and cloak visibility restrictions before either reporting path.
- **FR-008** Apply [radio reliability](../009-ship-systems/spec.md#subsystem-degradation)
  once per eligible remote ship report. With [RADIO OFF](../015-radio/spec.md)
  on the requesting ship, mark remote reports unavailable without rolling.
  GAG does not filter LIST. An inoperative radio at either end prevents
  delivery. For degraded radios check transmission first, then reception.
  On failure, retain the permitted ship name and mark the report unavailable.
  Omit coordinates and shield percentage, including from distance filters
  and closest-ship selection. Never substitute stale values or zero.
  Radio failure does not change SUMMARY counts or mandatory announcements.

## DISTRESS

- **FR-009** DISTRESS takes no arguments. A captain may request assistance
  from other active friendly ships anywhere in the same session, including
  when the sender has zero energy. Process it in normal command order.
  It consumes no energy or simulation ticks and never fires automatically.
- **FR-010** At execution, take one server-side snapshot of the sender's
  ship name, coordinates, current and maximum ship energy, hull damage
  and capacity, shield percentage and raised state, warp engine condition,
  and remaining emergency life-support ticks when the countdown is active.
  Include the simulation tick. The report grants no continuing access to
  private STATUS or DAMAGE data. LIST retains its existing field limits.
- **FR-011** Apply [radio reliability](../009-ship-systems/spec.md#subsystem-degradation)
  once for transmission and independently for each eligible receiver.
  A failed transmission returns a private failure and sends nothing.
  Skip disconnected receivers and receivers with radios off or inoperative.
  [Reconnect never replays DISTRESS](../015-radio/spec.md#message-delivery-on-reconnect).
  GAG does not suppress eligible friendly DISTRESS calls. A successful transmission
  does not guarantee reception. Do not expose recipient identities or
  delivery counts. Send no report to enemies, lobby players or other games.
  Suppress the report for recipients barred from seeing the sender by
  Void or cloak rules. Never include the call in global combat reports.

Example CLI message at the default Fighter capacities

```text
DISTRESS  Viper  (12, 24)  Tick 105
Energy 0/5000   Hull damage 1850/2500   Shields 12% down
Warp engines inoperative   Life support 3 ticks remaining
Assistance requested.
```

## SUMMARY

- **FR-005** SUMMARY reports current galaxy-wide counts of active ships,
  operational starbases and planets by allegiance, including neutral
  planets. Count enemy forces beyond sensor range and installations the
  team has never discovered. Apply Void and cloak restrictions before
  counting. Use one session snapshot at command execution.
- **FR-006** Return typed counts by category and allegiance, including
  zero. A count grants no discovery. Do not expose undiscovered objects
  through identifiers, coordinates or individual records. LIST SUMMARY
  uses the same snapshot for aggregate totals and permitted LIST entries.

## Acceptance checks

1. A Federation Scout discovers a neutral planet and leaves. With all
   Federation ships out of range, the Empire captures it and completes
   two BUILDs. A distant Federation teammate sees Empire ownership and
   two BUILDs in LIST. A neutral-only query no longer includes it.
2. Remove one BUILD through combat. Verify the next LIST shows one.
   Complete construction with an open base slot. Verify the location
   remains known as a base and disappears from planet listings. Repeat
   with destruction instead of conversion and verify no planet remains.
3. Discover a Void planet with an equipped ship. An unequipped teammate
   cannot retrieve it even by exact coordinates. Verify identical results
   for automated players and no discovery in a separate session.
4. With four enemy ships, eight enemy bases and six enemy planets in
   ordinary space, place all outside sensor range. With only three bases
   and two planets discovered, verify SUMMARY reports 4, 8 and 6.
   LIST SUMMARY still exposes only the three known base locations and
   two known planet locations. Repeating LIST reveals no new locations.
5. Convert one enemy planet to a base. Verify the next SUMMARY reports
   nine bases and five planets. Repeat with a hidden Void planet and
   verify its conversion cannot be inferred from an unequipped player's
   totals. Compare typed and CLI results for the same observation tick.
6. Place a visible teammate outside sensor range with 0% shields.
   With healthy radios verify coordinates and an explicit 0% reading.
   Disable each radio separately and verify both fields are absent and
   SUMMARY is unchanged. Move the teammate into sensor range and verify
   the current readings return without repairing either radio.
7. At 150 radio damage on both ships, force transmission success and
   reception failure. Verify no remote position leaks through CLOSEST.
   Repeat with both checks successful, then with a teammate hidden in
   the Void. Successful radio checks cannot reveal hidden locations.
8. Queue DISTRESS behind REPAIR on a zero-energy ship. Verify the report
   reflects completed repairs and the current countdown. A distant teammate
   receives it while an enemy and a teammate in the lobby receive nothing.
   Verify the next LIST omits energy and hull damage.
9. Force transmitter failure, then successful transmission with one failed
   receiver and one successful receiver. Verify only the successful receiver
   gets the report. Repeat with a sender in the Void and verify unequipped
   teammates receive nothing. Retry the same request within the retry
   window and verify there is no second broadcast or new radio roll.

## Runtime interface

GetTeamIntelligence is an additive v1 read at the head of the active
ship's command queue. Each request takes a fresh snapshot. A retry may
observe a later tick and makes its own radio reliability checks. A
standalone SUMMARY makes no radio checks. Older clients can keep
using the public session roster. Older servers reply UNIMPLEMENTED.

LIST with no sections lists known planets, known starbases and other
friendly ships. Planet and base filters use live allegiance and
coordinates. Distances are measured in sectors including diagonals.
CLOSEST considers only friendly ships with a successful position report.
Remote ship reports use the in-game radios independently of the live
TELL and DISTRESS listener. Switching either radio off disables the
remote report, while a local sensor report remains available.

SUMMARY counts visible active players on both teams, including ships in
transit, and surviving installations. It counts the requester's own ship
even while cloaked. The Acheron is outside the two teams. Ship LIST entries
require normal space. Combined SUMMARY and LIST use the same tick and
aggregate totals remain independent of LIST filters.
