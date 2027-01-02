# Combat and weapons

**Status** Requirements draft covering phasers, torpedoes, mines and novas.

Phaser discharge and torpedo launch [break cloak](../009-ship-systems/spec.md#acheron-cloaking).
Laying a mine preserves cloak.

Preserve [scoring attribution](../016-scoring/spec.md#attribution-and-totals)
on delayed weapon impacts, mines and nova chains.

## Phaser targeting

- **FR-001** Phasers cannot lock onto friendly ships, bases or planets.
  Apply this rule to human and automated players, including when
  targeting by coordinates.
  A disabled teammate remains friendly.
- **FR-002** Resolve the target and its current allegiance when the command
  reaches the front of the [command queue](../003-simulation-engine/spec.md).
  Recheck before firing if execution waits for a weapon bank. Respect Void
  and cloak visibility when reporting a rejected lock.
- **FR-003** Reject a friendly lock before spending energy or starting a
  weapon cooldown. No shot occurs, so no damage or [combat announcement](../009-ship-systems/spec.md#ship-combat-announcements)
  results. Return the rejection only to the acting player.

[Planets and starbases](../009-ship-systems/spec.md#planet-and-starbase-defenses)
use phasers exclusively for defense. They [manufacture torpedoes](../009-ship-systems/spec.md#torpedo-manufacture)
for docked ships using their regenerating energy reserves.

## Ship phasers

- **FR-028** Select one eligible ship, starbase or planet per shot. Range
  is 1 through 10 sectors inclusive, measured as max(|Δx|, |Δy|).
  Intervening objects neither block the shot nor take damage.
- **FR-029** Accept 50–500 whole units of firing energy E, default 200.
  Charge E from ship energy plus 200 if shields are raised. The surcharge
  covers temporarily lowering and restoring shields during the shot.
  Preserve shield energy and charge no separate raising fee. Only E
  contributes to power and overheating. Reject invalid power, insufficient
  energy, invalid targets and critical phaser control damage before firing,
  without cost, cooldown, random draws or a public shot report.
- **FR-030** Two banks share one phaser control. Use a ready bank or wait
  at the head of the command queue until the first bank is ready. Recheck
  eligibility and energy before firing. Each bank cools independently for four
  ticks plus one tick per complete 100 points of phaser control damage,
  including overheating from this shot.
- **FR-031** When overheating is enabled, draw an integer uniformly from
  1 through 100 per fired shot. If roll × E exceeds 18,900, damage the
  firing ship's phaser control. Higher power increases potential damage.
  The shot still resolves. Use the session random generator for all rolls.
- **FR-032** For ship and base targets, E firing energy units give E initial
  damage points. Draw one uniform attenuation factor A from 0.90 to 0.92
  per shot. Damage at distance d is E × Aᵈ before modifiers. Apply 80% effectiveness once if the
  firing ship's computer, phaser control or both are damaged. Apply the
  Trainer damage percentage (default 50%) independently. Double damage
  against ships with shields down. For raised ship shields, apply
  [shield absorption](#ship-damage) to the modified hit. Resolve penetrating damage under
  [subsystem damage](../009-ship-systems/spec.md#subsystem-damage).
- **FR-033** Phasers can destroy enemy starbases. On a successful attack
  against planetary installations, remove at most one BUILD, stopping at
  zero. Phasers cannot destroy the planet.

Use the [balance settings](../010-gameplay-balance/spec.md) for these defaults.

## Photon torpedoes

- **FR-036** Launch a burst sequentially in the specified order. If the
  first torpedo launches at tick T, launch each subsequent torpedo
  `torpedoes.burst_interval_ticks` after the preceding launch (default
  one tick). Each torpedo advances independently. Earlier torpedoes
  can still be in flight when later ones launch. The [Acheron NPC](../005-acheron-npc/spec.md#attack-cadence-and-weapon-selection)
  selects a fresh aim point before each launch under the same timing rules.
- **FR-037** Automatic tube reload is part of the firing command. It
  leaves the [Flagship fleet reserve](../009-ship-systems/spec.md#flagship-ammunition)
  untouched. Begin reloading after
  the last launch or when a partial burst stops. Until reload completes,
  hold every subsequent gameplay command from the firing player in order,
  including SCAN, STATUS and radio calls. Apply [simulation FR-013](../003-simulation-engine/spec.md#functional-requirements)
  to validation and execution. Other players and torpedoes already in
  flight continue independently. Impacts neither shorten nor extend reload.
- **FR-038** At reload start, count the torpedoes actually launched (N)
  and read current tube damage (D). Schedule completion after
  N × (3 + floor(D / 100)) ticks using the [configured reload values](../010-gameplay-balance/spec.md).
  Each complete 100 points adds one tick per launched torpedo. Later
  repairs or damage do not change that deadline. No launch means no reload.
- **FR-034** Launch creates an in-flight torpedo in the firing session.
  Track its trajectory, progress and remaining range independently of
  the target. A launch at tick T first advances at T + 1. Schedule each
  subsequent advance one tick later. Each advance covers up to
  `torpedoes.sectors_per_tick` sectors (default 2). Stop immediately on
  interception, range exhaustion or map exit. Follow [simulation FR-004 and FR-005](../003-simulation-engine/spec.md#functional-requirements)
  for same-tick ordering and session termination.
- **FR-035** Check every sector crossed in order at the time of each
  advance, including the last sector of range. A target that leaves the
  path can evade the shot. A new occupant can intercept it. Use shield
  state at contact and resolve damage and any triggered effects from
  the impact tick. Never skip intervening sectors or retarget in flight.
  Expose current position and heading under [scan visibility rules](../013-scan/spec.md#torpedoes-in-flight).
- **FR-004** Trace each photon torpedo from the first sector beyond the
  launcher in travel order. End the flight at the first object encountered.
  Unless absorbed or deflected, detonate once and resolve normal impact
  damage regardless of team.
  Friendly ships, planets, and starbases can intercept a shot intended for
  an enemy. Stars and stargates also intercept torpedoes.
- **FR-005** Resolve impacts using actual sector contents, including cloaked
  ships and hidden objects. Follow [galaxy FR-015 and FR-016](../004-galaxy-model/spec.md).
  Empty Void sectors allow passage. A black hole absorbs the torpedo
  without detonation. Ships in [MOVE or GATE transit](../008-ship-movement/spec.md#transit-and-command-sequencing)
  are outside normal space and cannot intercept a torpedo.
- **FR-006** Report the actual impact rather than the intended target.
  Apply the existing per-recipient visibility rules to combat reports.

- **FR-007** When a photon torpedo destroys a star, trigger one nova.
  Resolve the nova's damage to nearby ships, planets, and starbases before
  forming a permanent black hole at the star's coordinates under
  [galaxy FR-020](../004-galaxy-model/spec.md). The triggering torpedo
  detonates on the star. The resulting black hole absorbs subsequent shots.
- **FR-008** A nova can trigger stars in any of the eight adjacent sectors,
  including diagonals. Each triggered star undergoes its own nova, can
  propagate the chain, and leaves a permanent black hole after its blast.
  Mark a star as triggered before scheduling its nova so overlapping blasts
  cannot trigger it twice. Use deterministic session event ordering.
- **FR-009** For each nova, roll once independently for each adjacent
  untriggered star in ascending [x, y] order using the session's seeded
  random generator. Ignite on a roll from 1 through 100 at or below
  `novas.ignition_percent` (initial default 50). A failed roll leaves the
  star eligible for a later blast from a different neighbor.

- **FR-017** Nova chains advance one simulation tick per generation by
  default. A nova at tick T schedules all successfully triggered stars
  for T + `novas.cascade_delay_ticks`. Those stars propagate the chain
  only when they go nova.

## Torpedo accuracy and misfires

- **FR-039** At each actual launch, use current firing ship conditions
  before any self-damage. Roll independently for a misfire with the
  session generator (4% by default regardless of damage). Use a uniform
  integer from 1 to 100 and succeed on a roll at or below the configured
  percentage for both misfire and subsequent tube damage checks.
- **FR-040** After resolving the aim point, sum independent uniform signed
  deviations drawn from the following bounds. Use the session generator
  once per applicable component per launch. The defaults are in
  [torpedo balance settings](../010-gameplay-balance/spec.md).
  - Normal spread is ±10%.
  - Equipment adds up to ±5% multiplied by the greater of computer and
    torpedo tube damage divided by the inoperative threshold, capped at
    full penalty. Count this component once even if both devices are damaged.
  - Raised firing ship shields add up to ±5% multiplied by their effective
    strength. Lowered shields add zero.
  - A misfire adds ±10%.
- **FR-041** Apply the summed percentage as lateral drift per sector along
  the dominant axis. For example, +5% adds 0.05 sectors to the transverse
  step. Preserve fractional progress across ticks. Keep the launch course
  fixed even if the ship repairs or changes shields. Check actual contacts
  under FR-035. Target shield deflection is a separate check at impact.
- **FR-042** A misfired round consumes ammunition, travels normally along
  its altered course and counts toward reload. On misfire, roll once for
  tube damage (20% default). On success add a uniform integer from 50 to
  350 damage points inclusive before calculating reload. By default cancel
  all remaining launches in the burst. If `abort_remaining_burst` is false,
  continue subject to tube readiness. Inoperative tubes prevent further
  launches. Cancelled rounds consume no ammunition or reload time.

## Torpedo deflection

- **FR-025** Before detonation, check the actual target regardless of team.
  Only ships with raised, charged shields and starbases with positive shields
  qualify. Skip this check when `torpedoes.deflection.enabled` is false.
  Mine blasts never qualify, even when measured in torpedo equivalents.
- **FR-026** For ships use [effective shield strength](../009-ship-systems/spec.md#subsystem-degradation)
  as S. For bases use current shields divided by maximum shields.
  Draw U then V independently and uniformly from [0, 1) using the session
  random generator. Deflect if V + offset ≤ S × U. Divide the configured
  percentage values by 100 to obtain offset (default 0.10) and loss scale
  (default 0.05). Otherwise resolve the ordinary hit once.
- **FR-027** On success, consume the torpedo and report a deflection under
  FR-006. Deduct only maximum shields × loss scale × V, reusing the same V.
  Clamp at zero and lower depleted ship shields. Apply no ordinary impact,
  hull or subsystem damage. The torpedo cannot strike a second object.

## Stargate damage

- **FR-043** A direct photon torpedo hit detonates once and removes
  100–200 gate integrity. Phasers cannot damage gates. Mines may be
  placed adjacent to gates, including diagonally. Each adjacent mine
  detonation, including a cascade, removes 100–200 integrity points.
  A torpedo that detonates a mine stops there. Only the mine damages
  the adjacent gate.
- **FR-044** A nova within blast range removes 750–1,000 integrity at
  one sector or 500–750 at two sectors. Use FR-021 distance. For each
  affected gate and explosion, draw once from the corresponding inclusive
  integer range using the session generator. Apply [gate integrity and
  announcement rules](../008-ship-movement/spec.md#gate-integrity-and-announcements).

**Acceptance checks** From 1,000 integrity, four direct 150-point hits
without intervening recovery leave 400. From 750, trigger two adjacent
mines with a torpedo and force a one-tick cascade. With 150 damage per
blast and one recovery tick, verify 475 remaining and one outage alert.
A two-sector nova dealing exactly 500 to a full gate leaves it operational.

## Photon mines

[Mine manufacture](../009-ship-systems/spec.md#mine-manufacture) occurs
only at planets and starbases. Flagships resupply Miners from inventory.

- **FR-010** Preserve [warp immunity](../008-ship-movement/spec.md#transit-and-command-sequencing)
  when MOVE crosses a mine in an intermediate sector. The mine remains
  armed, the ship takes no mine damage, and no detonation is announced.
  This applies to both teams and to Miners. Revisit after playtesting.
- **FR-011** When a non-Miner returns to normal space after MOVE or GATE,
  transit immunity ends and an armed mine at the actual arrival sector
  detonates once. Remove the mine and resolve the blast before the next
  queued command. Use the final sector even if an obstruction or
  [navigation error](../008-ship-movement/spec.md#transit-and-command-sequencing)
  changed the arrival point. A ship emerging from a gate still has its shields down.
- **FR-012** Miners never trigger mines or take mine damage, regardless
  of who deployed the mine, shield state, or inventory capacity. On contact
  in normal space, including IMPULSE, towing, forced displacement, and
  MOVE or GATE arrival, a Miner automatically disarms the mine and takes
  it aboard when space is available. With full storage, the Miner deactivates
  and discards the mine. Remove it from the map without detonation or any
  inventory change. FR-010 still applies during warp.

- **FR-013** A photon torpedo that encounters an armed mine detonates it
  regardless of ownership. Remove both the mine and the torpedo. The
  torpedo cannot continue beyond that sector.
- **FR-014** A mine blast deals one photon torpedo equivalent of damage
  to each susceptible ship in its sector and within one sector, including
  diagonals. Apply normal defenses and transit immunity. Miners remain
  immune to every blast, including secondary detonations.
- **FR-015** Each explosion independently gives every adjacent armed mine
  a 50% chance to detonate, including diagonals. Use the session's seeded
  random generator in ascending [x, y] order. Mark a mine as triggered
  before scheduling its explosion so overlapping blasts cannot trigger it
  twice. A failed roll leaves the mine armed for a later blast. Changing
  damage radius does not change adjacency. See [balance settings](../010-gameplay-balance/spec.md).
- **FR-016** Mine cascades advance one simulation tick per generation by
  default. A blast at tick T schedules all mines it successfully triggers
  for T + `mines.cascade_delay_ticks`. Those mines propagate the chain only
  when they detonate. Mines in the same generation share a detonation tick.

## Ship damage

Resolve ordinary weapon hits and nova shield loss under
[ship shield damage](../009-ship-systems/spec.md#ship-shield-damage).
Resolve immunity first. Use the separate fortification rules below for bases.

## Nova effects

- **FR-018** A nova can detonate armed mines within its blast radius.
  Triggered mines follow normal blast and cascade rules. Multiple triggers
  cannot detonate the same mine twice.
- **FR-019** Ships in MOVE transit are immune to nova damage. IMPULSE
  leaves ships exposed. Cloaking devices grant invisibility and Void access
  only. An exposed ship takes normal nova damage even while invisible.
- **FR-020** A nova can damage and temporarily disable a stargate.
  It remains in place and regenerates over simulation ticks under
  [stargate operation](../008-ship-movement/spec.md#stargate-operation).
- **FR-021** The default nova radius is two sectors. Include sectors where
  max(|Δx|, |Δy|) is at most the radius. Only adjacent stars can ignite
  under FR-008, regardless of blast radius.
- **FR-022** Each nova subtracts three builds from every planet in range
  by default. Destroy the planet only if the result is negative. A planet
  with exactly zero builds after damage survives.
- **FR-023** Starbases start with full shields (1,000 points by default).
  For each base in range, draw an integer uniformly from 200 through 299
  inclusive using the session random generator and subtract it from shields.
  Destroy the base at zero or below. Surviving bases stay in place.
- **FR-024** Apply fortification damage once per nova at either distance,
  regardless of ownership. Remove destroyed installations from the map
  without creating black holes. Use the [balance profile](../010-gameplay-balance/spec.md)
  for the radius, build loss, shield capacity and damage bounds.

## Acceptance checks

For flight tests that require a straight shot, force zero drift and no
misfire unless the scenario specifies otherwise.

1. Aim at an adjacent friendly ship. Verify no lock, energy loss, cooldown,
   damage, or public report. Repeat with a disabled teammate.
2. Queue a shot at coordinates occupied by an enemy. Before processing,
   replace the enemy with a teammate. Verify the server rejects the shot.
3. Repeat through an automated client and verify the same result without
   parsing CLI text.
4. Fire east from (10, 10) toward an enemy at (15, 10) with a teammate
   at (12, 10). Force any deflection check to fail. Verify one detonation
   at (12, 10), normal damage and no onward flight. Repeat with a friendly base,
   neutral planet, and cloaked Acheron as the first object.
5. Repeat with a black hole at (12, 10) and verify absorption. With an
   empty Void sector there instead, verify impact at (15, 10).

6. Destroy a star with a torpedo. Verify one nova, damage to eligible
   objects inside the blast radius, and no damage outside it. Verify that
   the black hole forms only after damage resolves. Fire another torpedo
   through that sector and verify absorption without a second nova.
7. Place stars at (10, 10), (11, 10), (11, 11), and (12, 11). With
   successful triggers, destroy the first star. Verify the two adjacent
   stars can both ignite and the fourth can ignite only through a neighbor.
   Despite overlapping blasts, verify exactly four novas and four black
   holes. An isolated star at (15, 11) cannot join this chain.

8. At 50%, a nova at (10, 10) rolls 72 for (9, 10) and 31 for (11, 10).
   The western star survives. The eastern star goes nova and rolls 54 for
   (12, 10), ending the chain. Verify two black holes and two surviving
   stars. Repeat with the same seed and inputs to verify replay.

9. MOVE from (10, 10) to (14, 10) across a mine at (12, 10). Verify
   normal arrival, no damage, no mine event, and an unchanged armed mine.
   Repeat with a Miner and verify its inventory is unchanged.
10. Repeat the MOVE in a Fighter with a star at (13, 10). The ship emerges at (12, 10).
    Verify one detonation there and no remaining mine. Repeat with a clear
    path and a mine at the requested destination.
11. Place a mine at a GATE exit and queue SHIELDS UP after GATE in a Fighter. Verify
    the transfer succeeds and the mine detonates before shields can rise.
12. Repeat both arrivals in a Miner with room for one mine. For friendly
    and enemy mines, verify no detonation or damage, removal of the mine
    from the map, and an inventory increase of one. With full storage,
    verify the mine disappears without detonating, the Miner takes no
    damage, and inventory remains unchanged at capacity.

13. Fire through a mine at (12, 10) toward a target at (15, 10). Verify
    the mine detonates once and the torpedo ends at (12, 10). Repeat
    with friendly and enemy mines.
14. At the default radius, verify a diagonal neighbor receives one
    torpedo-equivalent hit, a ship two sectors away receives none, and
    a Miner takes no damage. Repeat with a secondary detonation.
15. Trigger one corner of a two-by-two square of mines. At 100% verify
    exactly four detonations. At 0% verify one detonation and three armed
    mines. At 50% replay the same seed and verify identical outcomes.
16. With 100% cascade chance and a one-tick delay, detonate (10, 10)
    at tick 20. Mines at (11, 9) and (11, 11) both detonate at tick 21.
    Both blasts reach (12, 10), which detonates only once at tick 22.

17. With 100% ignition and the default delay, trigger (10, 10) at tick 20.
    Stars at (11, 9) and (11, 11) both go nova at tick 21. Their shared
    neighbor at (12, 10) goes nova exactly once at tick 22.

18. Resolve a nova during MOVE and verify no damage. Repeat during IMPULSE
    with and without an active cloak. Given identical defenses and damage
    rolls, both exposed ships take equal damage.
19. Trigger a mine with a nova and verify it can start a normal mine chain.
    Force 750 nova damage to disable a full gate two sectors away.
    Verify incoming and outgoing transfers fail until recovery, then
    succeed when the gate has enough energy.

20. With default settings, expose planets with two, three and four builds
    to a nova. Verify removal, survival at zero and survival at one,
    respectively. Repeat at diagonal offset (2, 2). At (3, 0) verify no damage.
21. With a damage roll of 250, verify a base with 250 shields disappears
    and one with 251 remains in place with one shield. Verify neither
    installation site becomes a black hole.

22. At full strength with default settings, U = 0.75 and V = 0.40
    deflect the shot. Verify a friendly Fighter loses 50 of 2,500 shield
    units and a hostile starbase loses 20 of 1,000 in separate trials.
    Reverse allegiances and verify identical results and no onward flight.
23. At half strength the same draws fail. Verify normal damage once.
    Repeat at full strength with deflection disabled and with shields down.
    Set the offset to 25% and use U = 0.75, V = 0.50 at full strength.
    Verify equality succeeds. With zero loss scale, verify no shield cost.

24. Fire from (1, 1) at (11, 11) through an occupied sector. Verify only
    the target is hit. Reject (12, 11), friendly bases and friendly planets.
25. Verify default shots cost 200 with shields down and 400 with shields up.
    Preserve shield state and energy. Accept 50 and 500. Reject 49, 501
    and a shielded default shot with only 399 ship energy.
26. Fire undamaged banks at ticks 10 and 11 without overheating. Verify
    readiness at 14 and 15. Queue a third shot and a scan. Change the
    target to friendly before tick 14. Reject the shot at 14 without cost,
    then process the scan. With 200 control damage, verify six ticks to cool.
27. At E = 300, roll 63 to avoid overheating and 64 to trigger it. Repeat
    with shields raised. Disable overheating and verify neither roll causes
    self-damage. Critical phaser control damage blocks both banks.
28. At two sectors with factor 0.91, verify 82.81% of base damage before
    modifiers. With both systems damaged and a Trainer firing at a ship
    with shields down, verify 66.248%. Verify a planet at zero BUILDs
    survives and a successful shot at two BUILDs leaves at least one.

29. Fire a default shot from an undamaged standard Fighter at a ship
    two sectors away with raised shields at 50%. With A = 0.90, verify
    200 × 0.90² = 162 damage reaches the target. Shields absorb 81 and
    81 reaches the hull. Repeat with the firing ship's shields raised.
    Energy cost rises to 400 and hull damage remains 81.

30. Override `torpedoes.sectors_per_tick` to 1 and fire east
    from (10, 10) at tick 20. Verify no impact on launch, traversal of
    (11, 10) at tick 21 and interception at (13, 10) at tick 23 if the
    target stays. Repeat with the target entering MOVE at tick 22. Verify
    the shot continues east. Repeat with a teammate entering (12, 10)
    before tick 22 and verify interception there instead.
31. Schedule an IMPULSE arrival into an empty sector and a torpedo crossing
    that sector on the same tick. If arrival executes first, verify a hit.
    Reverse the event sequence and verify the shot passes through. Repeat
    with two sessions to verify independent flight and impact resolution.

32. With default speed, fire east from (10, 10) at tick 20. Check (11, 10)
    then (12, 10) at tick 21. An object at (11, 10) intercepts the shot
    before it reaches (12, 10). On a clear path, a ten-sector flight ends
    at (20, 10) on tick 25. With nine sectors of range, check only (19, 10)
    on tick 25. Reject zero, negative and fractional speeds at startup.

33. Start a three-torpedo burst at tick 20 toward a stationary target
    six clear sectors away. With defaults, verify launches at 20, 21 and
    22, first advances at 21, 22 and 23, and impacts at 23, 24 and 25
    if the target remains intact. Repeat with the target entering MOVE
    after the first hit and before the second. Both later shots pass
    through its former sector. With a two-tick interval and a stationary
    target, verify launches at 20, 22 and 24 and impacts at 23, 25 and 27.

34. Queue a burst, SCAN, STATUS and an invalid MOVE in that order. With
    launches at ticks 20–22 and healthy tubes (nine reload ticks), verify no
    later command executes or reports an error before tick 31. Let another
    player move during reload. After completion, SCAN uses current positions,
    STATUS follows and only then does MOVE report its error. Repeat with
    an automated player and verify the same order.

35. For three launches with 99, 100 and 200 points of tube damage at
    reload start, verify delays of 9, 12 and 15 ticks respectively, even
    as automatic repairs continue. Stop a burst after two launches with
    100 damage and verify eight ticks. Override the base to two ticks
    and the damage increment to 50 points. At 100 damage, two launches
    then require eight ticks and three require twelve.

36. With computer damage 150, tube damage 75 and 80% effective shields,
    verify bounds of ±2.5% for equipment and ±4% for shields. Swap the
    damage values and verify identical bounds. Force +5% total drift and
    verify 0.5 lateral sectors after ten steps before grid rounding, even
    if the shooter lowers shields after launch.
37. Start with healthy tubes and three rounds. Roll 5 then 4 on the
    first two launches. On the second launch roll 20 for tube damage
    and force 100 damage. Verify two rounds fly, one remains, and reload
    takes eight ticks. Repeat with 21 for tube damage and verify six ticks.
    With burst cancellation disabled and operational tubes, verify the
    third round launches. Repeat the original burst with the same seed
    and inputs to verify reproducible paths and outcomes.

## DECWAR reference

DECWAR TORP.FOR lines 100–118 and 240–250 supply the launch deviations
and misfire behavior. Cyclops scales the equipment penalty with damage.


MegaWars §7.19 and DECWAR PHACON.FOR describe power, protection of friendly
targets and overheating. TORDAM.FOR (PHADAM) supplies distance attenuation
and damage modifiers. Cyclops uses a fixed base cooldown in simulation ticks.


TORDAM.FOR lines 153–165 use the second random draw for both deflection
and shield loss. For S above the offset, the success probability is
(S − offset)² / (2 × S). Otherwise it is zero. Default chances are 40.5%
at full strength, 16% at half strength and zero at 10% or less.

In the local DECWAR distribution, SNOVA.FOR lines 37–59 check the eight
neighboring sectors. NOVA.FOR lines 158–178 subtract three planet builds
and remove the planet only below zero. Lines 101–138 subtract 200–299
base shield points and destroy the base at zero. Cyclops omits
DECWAR's displacement of surviving bases.

## Open decisions

Choose the torpedo range distribution.

Decide mine trigger probability
and timing, and nova exposure during GATE transit.

Determine what makes a hit destructive, the nova's duration,
and ship damage by distance.

Set overheating damage severity and the chance of removing a planetary BUILD.

## Ship phaser runtime

FirePhaser supports player ships by name or coordinates. The server
resolves visibility, allegiance, range, power and reserve energy at
execution and again when a bank becomes available. Damage and shield
loss round to whole points at application. For playtesting, overheating
adds one phaser-control damage point per 100 excess points in the roll ×
energy product, rounded up. Set the divisor under `phasers.overheating`
in YAML. Installation and Acheron phaser targets and scoring remain separate work.

FirePhaser shares the per-player request history with MOVE, DOCK and
ENERGY. Clients that retry an accepted request with the same ID receive
its original result within the history window. Current v1 clients
require no migration. Older servers return UNIMPLEMENTED.

ListCombatEvents provides a bounded polling feed for session members,
including lobby players and players awaiting respawn. The server
records the last 128 events and filters each recipient's view at the
time of the shot. Poll after the last seen ID. A typed flag indicates
when part of the requested history expired. Feed reads use the same
username trust model as other session commands.

### Photon torpedo and shield runtime

SetShields accepts UP, DOWN, and signed TRANSFER. Raising charges
the configured energy cost only when the shields successfully rise.
Lowering preserves the reserve. A critical shield-control failure or
empty reserve prevents raising. Successful raising drops cloak.

FireTorpedoes accepts an ordered list of x/y aim points. Each round
uses its own launch course and deviates independently. Launches use
existing ready ammunition. The configured reload time holds the
launcher's queue. Both RPCs share the existing request ID history.
SCAN reads the live flight position and course. The combat feed carries
outcomes and private incoming warnings.

Use ten sectors of range and 400–800 whole damage points by default,
based on DECWAR's ten-sector range and internal 4,000–8,000-point
torpedo roll. Range is fixed for this playtest. Direct planet hits
remove one BUILD and destroy the planet if the result is negative.
Starbase hits consume shield points after deflection. For nova
playtesting, ships take 600 hull damage at one sector and 300 at two,
plus the configured shield loss if raised. The new values are editable
in YAML. Gate damage and regeneration emit threshold transitions.
Only recipients allowed to see a gate receive its status transitions.

DROP uses ordinary impulse propulsion and leaves a mine in the vacated
sector. It uses one charge only if the Miner leaves that sector. Apply
mine contact on actual arrival before publishing the movement result
or starting the next order. A mine committed to a scheduled cascade
keeps its first trigger. Its blast still ignores Miners and ships in warp.
Mine deployments use the existing per-player retry history.
