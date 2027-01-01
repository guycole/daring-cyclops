# Feature Specification: Galaxy Model

**Status** Draft. Dimensions, coordinate convention, and stargate locations confirmed.

## User scenarios and testing

### 1. Locate a sector (P1)

A player and the server use the same coordinates for every sector. On a
full map, the top row runs from (0, 74) to (74, 74) and the bottom row runs
from (0, 0) to (74, 0). Moving one sector north from the origin reaches
(0, 1). Moving east reaches (1, 0).

### 2. Identify stargates (P1)

Given a test layout with gates at (5, 10) and (40, 10), a player viewing
those sectors sees X at both positions. A gate lookup returns both distinct
locations. Changing one gate's energy in one game leaves the other gate and
all other games unchanged.

### 3. Respect the Void (P1)

Given a test layout with Void sectors (8, 8), (8, 9), and (9, 8), a player
without an Acheron cloaking device cannot spawn or enter any of those sectors. The unmarked sector (9, 9)
remains ordinary space. Turning off optional black holes leaves the Void
intact. These example coordinates are test data only.

### 4. Discover and use a Void gate (P1)

A gate inside the Void starts hidden. Test both departure and arrival with
all ordinary gate conditions satisfied.

| Discovered | Ship carries Acheron cloaking device | Visible | Gate use |
| --- | --- | --- | --- |
| No | No | No | Denied |
| No | Yes | No | Denied |
| Yes | No | No | Denied |
| Yes | Yes | Yes | Allowed |

### 5. Find a device and explore the Void (P1)

Capture a planet containing a hidden Acheron cloaking device. The capturing
ship can now cross the Void boundary and detect its contents within normal
sensor limits. A teammate without a device still sees no contents. Capture a
Void planet and build it into a base using the same commands, costs, and
conditions as an ordinary planet. The unequipped teammate still cannot see
the base, even after it joins their side.

## Functional requirements

- **FR-001** Each session MUST have a 75 × 75 grid of 5,625 sectors. Both
  coordinates are integers from 0 through 74 inclusive. The origin is at
  the lower left. X increases east and Y increases north.
- **FR-002** Reject out-of-bounds coordinates without wrapping or clamping.
  Use zero-based positions in layouts, server logic, commands, and displays.
  When importing a one-based reference, subtract one from each axis once.
- **FR-003** Represent ordinary space, stars, planets, bases, stargates, optional black holes,
  and Void membership explicitly. A blank scan symbol alone cannot determine
  whether a sector is safe. Keep moving ships separate from the layout.
- **FR-004** Track each gate's position, energy capacity, current energy,
  integrity, regeneration rates and operating state independently per session.
  Use X
  for a visible gate. Derive the gate list and map from the same data.
  See [stargate operation](../008-ship-movement/spec.md#stargate-operation).
- **FR-005** Represent the Void as a set of sectors of arbitrary shape.
  The server MUST require an Acheron cloaking device for ship entry into the
  Void, including normal movement and gate travel. Carrying the device
  suffices for ordinary transit. Gate use also requires discovery.
- **FR-006** Validate layouts before play. Reject duplicate gate coordinates
  and out-of-range features with an error identifying the offending sector.
  Keep mutable state isolated even when sessions share a starting layout.
- **FR-007** Hide undiscovered Void gates from maps, scans, and gate lists.
  Track discovery in the running game. Knowing coordinates or carrying a
  device alone cannot bypass discovery.
- **FR-008** Before transfer, the server MUST check each endpoint inside the
  Void for discovery and require an Acheron cloaking device on the traveling
  ship. Reject unauthorized transfers without moving the ship or consuming
  gate energy. Ordinary gates outside the Void retain their existing rules.
- **FR-009** At session creation, randomly place a small configured number
  of hidden devices on distinct planets. Use the session's seeded randomness
  for reproducible tournaments. Keep locations private to the server.
  Reserve at least one placement outside the Void so ordinary ships can
  acquire a device. Reject layouts that cannot satisfy the configured count.
- **FR-010** A ship may carry at most one Acheron device. If an equipped
  ship captures a planet, leave any unclaimed device hidden there and
  send no discovery notice. The first successful capture by an unequipped
  ship claims the device and equips it. Include discovery in the
  player's private, typed CAPTURE result and display it privately in the
  CLI. Omit discovery from team reports and global announcements.
  A failed capture leaves the device hidden.
  Claim it once per game. Recapture cannot generate another device.
- **FR-011** Every Acheron NPC spawns with its own new cloaking device,
  including on respawn. These devices are independent of the planetary supply.
- **FR-012** Without a device, a ship MUST receive no Void artifact data
  through maps, scans, lists, lookups, or command feedback. This includes
  stars, planets, bases, and even previously discovered gates. Apply the
  filter on the server. Equipped ships still follow normal detection and
  gate discovery rules. A hidden planetary device requires capture to reveal.
- **FR-013** Apply ordinary star behavior, planet capture, fortification,
  and base conversion rules inside the Void. Void membership remains in
  effect after ownership changes and base construction.
- **FR-014** An equipped device remains installed on that ship until
  destruction or removal. It cannot be removed separately, stored or
  transferred to another ship, including a Flagship. Ship destruction,
  [active QUIT or inactivity release](../002-game-session/spec.md#voluntary-departure)
  permanently destroys the installed device for that game. This includes
  the device aboard each destroyed Acheron NPC.
  Respawning, reconnecting, and recapturing the source planet MUST NOT
  restore it. Never redistribute a destroyed device or replenish the supply.
  Other unclaimed devices remain available.
- **FR-015** Torpedoes MUST follow their normal trajectory into and through
  the Void regardless of whether the firing ship has an Acheron device.
  Apply ordinary range and collision rules throughout the flight.
- **FR-016** A black hole MUST absorb every torpedo entering its sector,
  ending its flight immediately. It MUST destroy any ship that enters,
  including the Acheron, whether by movement or forced displacement.
  An Acheron device grants no protection and is destroyed with the ship
  under FR-014.
- **FR-017** Keep the configured stargates and Void fixed across games.
  Randomly place ten Federation bases, ten Empire bases, and 60 neutral
  planets in distinct sectors. Draw the star count uniformly from 100 to
  350 in increments of five. When enabled, draw 10 to 50 black holes
  uniformly in increments of one. Otherwise place none.
  Initialize every generated planet and starbase at its configured
  [energy capacity](../009-ship-systems/spec.md#planet-and-starbase-defenses).
- **FR-018** Sample free sectors without replacement. When a Void is configured,
  reserve one planet and one star inside it and a planet outside it.
  With an empty Void list, skip the Void reservations.
  Exclude gate sectors. Use a fresh seed for regular sessions and the
  derived tournament seed for named games. Generate black holes last.
- **FR-019** Never generate a star or planet in any of the eight sectors
  adjacent to a stargate, including diagonals. Apply this to every gate,
  including hidden gates, and to reserved Void placements. Reject a layout
  with insufficient eligible sectors instead of reducing counts. Other
  objects may remain adjacent under the existing placement rules.

- **FR-020** A star destroyed by a [photon torpedo or adjacent nova](../011-combat-weapons/spec.md#photon-torpedoes)
  goes nova once. Once its blast damage resolves, its sector
  becomes a black hole for the rest of that game. Preserve Void membership
  and apply FR-016 from the moment the black hole forms. The initial
  black-hole count in FR-017 is a generation setting. This draft allows
  combat to create black holes even when initial placement is disabled.

## Success criteria

- **SC-001** All 5,625 coordinates round-trip through map rendering and
  lookup without flipping either axis. Reject −1 and 75 on either axis.
- **SC-002** The gate and Void scenarios pass in two concurrent sessions
  with different black-hole settings and independent gate energy.
- **SC-003** Invalid layouts fail before any player enters the galaxy.
- **SC-004** All four discovery and equipment cases pass in both directions.
  Discovery in one game leaves the same gate hidden in another.
- **SC-005** Recreate a tournament with the same seed and layout. Verify
  identical device locations, the configured count, and an outside placement.
  Have an equipped ship capture a seeded planet. Verify ownership changes
  without a discovery notice. Have an unequipped opponent recapture it
  and verify only that player receives the device and notice. Further
  captures award nothing. The second game's supply remains unchanged.
- **SC-006** Compare equipped and unequipped views of the same Void sectors.
  Verify Acheron access on spawn and identical build outcomes for equivalent
  planets inside and outside the Void.
- **SC-007** Dock an equipped ship with an unequipped Flagship and
  transfer energy. Verify only the original ship retains the device.
  Destroy the equipped ship, respawn, and reconnect. Verify that
  Void access and visibility are lost, the source planet remains depleted,
  and the player receives no replacement device. Destroy the Acheron
  and verify an eligible NPC replacement has a new device and Void
  access without consuming or replenishing any planetary devices.
  A new game initializes its own supply.
- **SC-008** Fire a torpedo across an unobstructed Void region from a ship
  without a device. Verify it crosses the same sectors on the same ticks
  as an identical shot through ordinary space. Repeat with a target inside
  the Void and verify normal collision handling and visibility restrictions.
- **SC-009** Fire through a black hole toward a target within range. Verify
  the torpedo disappears at the black hole and the target takes no damage.
  Repeat with black holes disabled and verify the torpedo reaches the target.
- **SC-010** Move or displace an ordinary ship, a device-equipped ship,
  and the cloaked Acheron into a black hole in separate trials. Verify
  immediate destruction in every case and permanent loss of any device.
- **SC-011** Across 100 seeds, verify counts, fixed terrain, Void contents,
  and no collisions. Replay each seed with identical results. Disabling
  black holes must leave the other placements unchanged.
- **SC-012** Across the same seeds, check all eight neighbors of each gate
  for stars and planets. At (37, 37), exclude (36, 36) and (38, 37)
  while allowing (39, 37). Repeat with a Void gate and verify that an
  undersized Void with only adjacent sectors fails validation.

- **SC-013** Destroy a star in one of two identical games. Verify that
  only that game experiences the nova and subsequent black hole at the
  destroyed star's coordinates.
  A ship entering the sector is destroyed even with an Acheron device.

## Reference limits and open decisions

The MegaWars Galaxy Map (manual lines 70–150) contains only dots in the
available text. The [earlier research](../002-game-session/research.md)
mentions two visible gates, but this copy cannot establish their number
or positions. The GATE example illustrates travel rules on a local diagram.
It does not establish the standard layout.

The GATE section describes adjacency, lowered shields, directional routing,
a 35-sector range, and energy costs at both gates. Section 8.3 prohibits
ordinary entry into the Void and reports recovery of a working Acheron
device. The discovery and equipment rules for Void gates are specific to
Daring Cyclops. Gate discovery triggers and sharing of gate knowledge
remain open.

The proposed default for `galaxy.acheron_device_count` is two devices among
60 planets. The outside placement guarantee and single-use claims are draft
balance choices.

## Standard layout draft

The [server configuration](../../config/cyclops.example.yaml) selects
[galaxy.yaml](../../config/galaxy.yaml) through `galaxy.layout`, resolved
relative to the configuration file. The nine confirmed gates occupy every
combination of x and y in {11, 37, 66}. The standard layout has `void: []` pending
user-supplied boundaries. All nine gates are currently outside the Void.

Use the manual’s SCAN and GATE symbols in short-format maps. Show a star
as `*`, a neutral planet as `@`, a visible stargate as `X`, and empty space
as `.`. Use one space for a black hole or an unrevealed Void sector.
Visible objects inside the Void use their usual symbols. Preserve spaces
so every row represents exactly 75 sectors on a full map.

Read `stargates` as [x, y] pairs. Expand each Void row from `x_min` to
`x_max` inclusive. Reject duplicate gates, reversed or overlapping spans,
out-of-bounds coordinates, and counts exceeding available space. Void
membership is independent of sector contents.

The server currently embeds the layout at build time. Rebuild after editing
the YAML. Runtime selection through the common configuration is planned.
The [Orion example](../../dox/galaxy-all.txt) shows one tournament with
black holes enabled. The [standard view](../../dox/galaxy.txt) matches it until Void
sectors are configured. Both use the Federation perspective with short base symbols
(`$` friendly and `/` enemy).
