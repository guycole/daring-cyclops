# Feature Specification: Acheron NPC

**Status** NPC lifecycle, tactics, combat and radio contact are implemented.

The Acheron gives solo players an opponent and threatens both sides in
multiplayer games. The server controls one independent hostile ship per
enabled game, subject to the population rules below.

This draft draws on the MegaWars manual (game options, enemy descriptions,
and section 8.3), [game sessions](../002-game-session/spec.md), the
[simulation engine](../003-simulation-engine/spec.md), and the
[galaxy model](../004-galaxy-model/spec.md).

## User scenarios and testing

### 1. Start a solo game (P1)

Create a regular game with default options. The lobby reports Acheron enabled.
Activate the first ship at tick 0. Verify no Acheron or appearance warning
through tick 14. At tick 15 one Acheron appears without occupying a team
slot. Repeat with `--acheron=false`.
No Acheron appears, even when only one player participates.

### 2. Encounter a cloaked opponent (P1)

Place a cloaked Acheron within attack range of a Federation ship. A scan
omits it and phasers cannot lock on. A torpedo crossing its sector can hit.
Repeat with an Empire base as the target. The Acheron attacks either side.
Firing [breaks cloak](../009-ship-systems/spec.md#acheron-cloaking).
Ordinary detection and targeting rules then apply.

### 3. Destroy the Acheron (P1)

With three players, destroy the Acheron at tick 100. Using defaults,
verify no attempt before tick 190. Force a failed roll at 190 and a
successful roll at 195. Exactly one replacement appears with a new
device. Verify it can cloak, enter the Void and detect Void contents
within ordinary sensor limits.

### 4. Explore the Void (P2)

The initial Acheron can enter the Void and detect its contents within
sensor range. It avoids stargates even when equipped. Destroying it leaves
the hidden planetary supply unchanged.

## Functional requirements

- **FR-001** The server MUST honor each session's Acheron option. Omission
  enables it. Disabled sessions never spawn or schedule an Acheron.
  The setting describes permission to spawn, regardless of current survival.
- **FR-002** At most one Acheron may exist per session. It occupies no
  Federation or Empire slot and does not count toward side balance, player
  population, team victory, or the player kill queue.
- **FR-003** When the first successful ACTIVATE starts an enabled session
  at tick T, schedule one initial spawn check for T +
  `acheron.initial_spawn_delay_ticks` (default 15). Later activations and
  population changes do not reset this deadline. At the deadline, spawn
  one Acheron without a probability roll if the session is still ACTIVE
  with one to three players. Otherwise skip the spawn. Never spawn in
  WAITING or ENDED.
- **FR-004** Roam when no eligible ship or starbase exists.
  Attack a suitable target as soon as combat rules allow. The Acheron has
  unlimited ship energy and photon torpedoes. Neither requires resupply. It MUST avoid stargate travel.
- **FR-005** While cloaked, omit the Acheron from scans and prevent phaser
  locks. Resolve photon torpedo collisions normally. The installed device is
  [immune to subsystem damage](../009-ship-systems/spec.md#subsystem-damage).
  Cloaking confers no damage resistance, including against novas.
- **FR-006** Equip every Acheron at spawn, including each replacement,
  with a new device independent of planetary distribution. Every Acheron
  can cloak, enter the Void and see its contents under normal sensor rules.
  Destroy its device permanently with the ship.
- **FR-007** On destruction with one to three players, schedule at most one
  replacement after a positive delay in simulation ticks. Four or more
  players prevent replacement. A fourth arrival leaves a living Acheron
  in play. Recheck eligibility before executing a pending spawn.
- **FR-008** Keep NPC decisions, timers, and random choices local to each
  session. Use deterministic event ordering and seeded tournament randomness.
  Discard pending NPC events on session end.

## Acheron contact

- **FR-009** On each successful [direct TELL](../015-radio/spec.md#acheron-contact),
  roll once using session randomness for a 25% chance to relocate the
  existing Acheron near the sender. Use the sender's sector internally
  even when cloaked. Contact grants no sensor detection or targeting lock.
  Preserve the NPC's device, cloak and combat state.
- **FR-010** Follow DECWAR TELL.FOR's search order. Draw one integer
  uniformly from −4 through 5. Starting at that value on both axes,
  iterate x offsets through 10 and, for each x, y offsets through 10.
  Take the first vacant, legal in-bounds sector relative to the sender.
  Respect reservations and Void access. Never use a stargate. If no
  candidate qualifies, leave the NPC in place.

## Respawn timing

- **FR-011** In an enabled ACTIVE session, start one countdown when the
  Acheron dies with one to three players present. Count humans and
  [automated players](../006-automated-players/spec.md) equally across
  the lobby, active ships and kill queue. At tick T with N players,
  schedule the first attempt for T + N × `acheron.respawn_ticks_per_player`
  (default 30). Changes within the eligible range keep the scheduled tick.
- **FR-012** After the initial grace period, cancel pending respawn
  attempts when the population leaves the
  one-to-three range. Leave a living Acheron in play. When population
  returns to that range and the NPC is absent, start a fresh countdown
  using the new count. Never resume a cancelled countdown.
- **FR-013** Before each attempt, verify the event is current, the game
  is enabled and ACTIVE, the NPC is absent and population is eligible.
  Roll once using session randomness with `acheron.respawn_probability_percent`
  (default 80%). On success spawn one replacement under FR-003 and FR-006.
  On failure retry after `acheron.respawn_retry_ticks` (default 5). Apply
  these rolls only to respawn attempts, never to the initial spawn check.

## Spawn placement and warning

- **FR-014** For initial and replacement spawns, use session randomness
  to select uniformly from vacant, unreserved sectors across the entire
  galaxy, including the Void. Exclude occupied sectors, mines, black holes,
  stargates and reserved movement destinations. No minimum separation
  applies, even beside ships, planets, bases or gates. Spawn cloaked with
  shields down. If no sector qualifies, retry after the configured retry
  interval without placing a ship or issuing a warning.
- **FR-015** On each successful spawn, send one private activity warning
  to each player whose ship is within `acheron.spawn_warning_radius`
  (default 10 sectors). Use the larger absolute coordinate difference,
  inclusive. For a spawn inside the Void, only equipped ships qualify.
  This one-time warning applies despite the cloak. It creates no SCAN
  contact, LIST entry or targeting lock. Omit coordinates, bearing, exact
  distance and Void status from both the typed event and CLI message.
  Movement and TELL relocation do not trigger spawn warnings.

  Example CLI message: `WARNING: Acheron activity detected in your vicinity.`

## Target selection

- **FR-016** Search the whole galaxy for active Federation and Empire
  ships and surviving starbases, including those in the Void. Exclude
  cloaked ships and ships in MOVE or GATE transit. Ignore planets until
  they become starbases. Galaxy-wide knowledge guides pursuit only.
- **FR-017** Select the nearest eligible target by squared Euclidean
  distance (dx² + dy²). Break ties uniformly across all equally near
  targets using session randomness. Give no preference to a team, ship
  class, target type or damage level. Reevaluate after every NPC move
  and recheck eligibility before firing.
- **FR-018** When firing a torpedo, aim at a star adjacent to the chosen
  target, including diagonals, if one is available to attack. Resolve
  [flight, interception and novas](../011-combat-weapons/spec.md) normally.

## Combat resources

- **FR-019** The Acheron never docks or carries mines. Unlimited ship
  energy and torpedoes do not bypass ordinary weapon cooldowns or reload
  delays. Apply normal [ship damage and automatic repairs](../009-ship-systems/spec.md)
  to its finite hull, shields and subsystems.
- **FR-020** Each simulation tick, replenish the living Acheron's shield
  reserve by `acheron.shield_regeneration_per_tick` (playtest default 10
  energy units), capped at shield capacity. Recharge even with shields
  down or cloak active. Recharging never raises shields, breaks cloak
  or repairs hull damage. Player ships gain no regeneration from a device.
- **FR-021** Use `acheron.hull_capacity` (2,500 damage points) and
  `acheron.shield_capacity` (2,500 energy units) for every Acheron.
  These defaults match the Fighter but are independently configurable.
  Destroy the NPC when accumulated hull damage reaches its capacity.
- **FR-022** Limit each ordinary pursuit or roaming move to
  `acheron.max_move_sectors` (default 4). Count diagonal steps as one
  sector under [movement FR-002](../008-ship-movement/spec.md).
  The separate TELL relocation rule remains unchanged.

## Attack cadence and weapon selection

- **FR-023** Attack an eligible target within `acheron.attack_range`
  (10 sectors inclusive, measured by the larger absolute coordinate
  difference). Require local detection under FR-031 and apply each
  weapon's own limits. Allow at least
  `acheron.attack_interval_ticks` (2 ticks) between attack starts.
  Measure from phaser discharge or the first launch of a burst. A burst
  is one command. Never interrupt another command or a blocking reload.
- **FR-024** When both weapons can fire, draw once from 1 through 100
  using session randomness. At or below `acheron.phaser_selection_percent`
  (50), fire phasers at `acheron.phaser_energy` (200 units). Otherwise
  launch torpedoes. If only one weapon can fire, use it without a selection
  roll. If neither can fire, wait without starting the attack interval.
  Apply [shared weapon rules](../011-combat-weapons/spec.md) for bank
  cooldowns, overheating, subsystem damage, misfires, flight and reload.
- **FR-025** Fire up to `acheron.torpedo_burst_size` rounds (3) at the
  shared burst interval. Before each subsequent launch, select the nearest
  eligible target in attack range again and reconsider adjacent stars
  under FR-018. Never redirect rounds already in flight. If no target
  remains, end the burst and reload for the rounds actually launched.

## Hunting and combat tactics

- **FR-026** Hunt with shields down and cloak active. Stay concealed
  until the opening shot breaks cloak under the [ship cloak rules](../009-ship-systems/spec.md#acheron-cloaking).
  A failed attempt that launches no weapon preserves concealment.
- **FR-027** If an eligible target remains in attack range after firing,
  raise shields at the next available command opportunity. Respect burst
  and reload blocking. Continue attacking even with depleted shields,
  inoperative shield control or critical hull damage. Never deliberately
  retreat or wait for shield regeneration before attacking.
- **FR-028** When a target escapes, becomes ineligible or is destroyed,
  immediately check for another eligible target in attack range. If one
  exists, continue fighting without cycling shields or cloak. Otherwise
  resume hunting, lower shields and explicitly reactivate cloak when the
  firing cooldown permits. Recheck targets before each action. Weapon
  cooldown alone does not end an engagement.

## Movement timing

- **FR-029** Share one minimum interval between MOVE and IMPULSE starts.
  If travel begins at tick T, the next move may start no earlier than
  T + `acheron.move_interval_ticks` (default 4). Wait for any active
  command, including reload, to finish. The interval limits movement only.
  An obstructed trip counts as a move. Rejection or engine failure before
  travel begins does not start the interval.
- **FR-030** Use [ordinary ship movement](../008-ship-movement/spec.md)
  for pursuit and roaming. Apply engine damage to the NPC warp limit,
  check obstructions and resolve hazards at the actual arrival sector.
  Inherit `movement.duration_ticks.move` and `movement.duration_ticks.impulse`
  (both default to 2). MOVE grants warp immunity until completion.
  Allow IMPULSE for one-sector adjustments with normal vulnerability at
  the origin. Update position only on completion. If the Acheron survives
  arrival, reassess targets and allow an eligible attack that same tick.

## Tactical sensors

- **FR-031** Use the [ordinary ship sensor rules](../013-scan/spec.md#sensor-damage-and-passive-warnings)
  and shared `sensors` settings for local contacts, mine detection and
  passive torpedo warnings. Apply normal sensor damage, computer reliability,
  repairs and visibility restrictions. Use the same rules in the Void.
- **FR-032** Sensor damage leaves strategic pursuit intact. For attacks,
  select among locally detected eligible targets, including when retargeting
  a burst. An adjacent star must also be locally detected to be chosen as
  an aim point. Losing detection cannot redirect a torpedo already in flight.

## Key entities

- **Acheron ship** holds position, combat state, target, device possession,
  and cloak activity. Possession and active concealment are separate states.
- **Replacement event** records the due tick and countdown identity. A stale event cannot create a duplicate ship.

## Success criteria

- **SC-001** In concurrent enabled and disabled sessions, only the enabled
  session produces an NPC. Neither session loses team capacity.
- **SC-002** Verify targeting against both teams' ships and bases. Cover
  cloaked and visible scans, phaser locks, and a torpedo collision.
- **SC-003** Test destruction with three and four players, a fourth arrival
  during the delay, repeated delivery of a spawn event, and session end.
  Each replacement has a new device. Verify the planetary supply is unchanged.
- **SC-004** Replay identical tournament inputs twice. Spawn coordinates,
  target choices, attack ticks, and replacement outcomes match.
- **SC-005** Verify first attempts after 30, 60 and 90 ticks for one,
  two and three players respectively. Add a fourth player during a retry
  delay and verify cancellation. Return to three players at tick 200.
  Verify the stale retry produces no roll and the next attempt is at 290,
  even if one player leaves at 220.
- **SC-006** Force the only legal sector to be inside the Void beside a
  gate and a player ship. Verify both initial and replacement spawns use
  it with cloak active and shields down. Reserve that sector and verify
  no spawn or warning until a legal placement succeeds.
- **SC-007** For a spawn at (30, 30), verify one warning at (40, 40)
  and none at (41, 30). Repeat inside the Void with equipped and
  unequipped observers. Verify no position leaks in either client output
  or typed events and no warning repeats on subsequent scans.
- **SC-008** Place a distant Void base beyond local sensors, a nearer
  planet, a cloaked ship and ships in MOVE and GATE transit. Verify the
  Acheron pursues the base. After movement, expose a closer ship beside
  a star. Verify the Acheron switches targets and aims its torpedo at
  the star. An intervening object must still intercept the round.
- **SC-009** Tie two ships and one base at equal distance. Verify each
  has a one-third selection probability and replay reproduces the choice.
- **SC-010** Start a cloaked Acheron 15 shield units below capacity.
  After one tick verify a deficit of 5, then a full reserve after two.
  Verify shields stay down, cloak stays active and hull damage is unchanged.
  Repeat with raised shields and a rate of 5. Verify full charge after
  three ticks and no recharge on a similarly equipped player ship.
- **SC-011** Fire repeatedly without docking. Verify weapon cooldowns
  and reload delays still apply and ammunition never runs out.
- **SC-012** Verify survival at 2,499 hull damage and destruction at
  2,500. Verify shield regeneration stops at 2,500. On a clear route,
  allow a four-sector diagonal move and prevent a five-sector move.
- **SC-013** Override only the NPC capacities and move limit to 3,000
  hull, 2,000 shields and 3 sectors. Verify those limits on initial and
  replacement spawns. Fighter values and player movement remain unchanged.
- **SC-014** With healthy systems and both weapons ready, force a roll
  of 50 at tick 0 and 51 at tick 2. Verify a 200-unit phaser shot, no
  attack at tick 1, then launches at ticks 2, 3 and 4. With no misfire,
  reload blocks all commands until tick 13. Repeat with only one weapon
  ready and verify no weapon selection draw.
- **SC-015** After the first launch, cloak the target and expose a new
  target next to a star. Verify only the second round aims at the star.
  Remove all eligible targets before the third launch. Verify two healthy
  launches incur six ticks of reload beginning at burst cancellation.
- **SC-016** Start cloaked and launch a healthy three-round burst at
  ticks 0, 1 and 2. Verify cloak drops at tick 0 and shields stay down
  through tick 10. With a target still in range, verify the next command
  at tick 11 raises shields. Repeat with depleted shields and critical
  hull damage and verify the NPC keeps fighting without retreating.
- **SC-017** Fire phasers at tick 20 and destroy the only nearby target.
  Verify the NPC resumes hunting and cannot recloak before tick 23 at
  default settings. Repeat with raised shields and verify they are lowered
  before recloaking. With another eligible target in range, verify the NPC
  stays engaged instead.
- **SC-018** Begin MOVE at tick 0. Verify warp immunity until arrival at
  tick 2 and allow phaser fire on arrival. Neither MOVE nor IMPULSE may
  start at tick 3. With the queue free, start IMPULSE at tick 4 and verify
  vulnerability at the origin until arrival at tick 6.
- **SC-019** Repeat with a healthy three-round burst starting at tick 2.
  Verify reload prevents movement until tick 13. In a separate trial
  override the interval to 6 ticks and MOVE duration to 3. Verify arrival
  at tick 3 and the earliest next move at tick 6.
- **SC-020** Activate at tick 100 and again at 110. Verify a single
  initial spawn at 115 even with respawn probability set to zero.
  Override the delay to 5 and verify the first spawn at 105. End a
  separate session during the grace period and verify no spawn or warning.
- **SC-021** With four players at the initial deadline, verify no spawn.
  Drop to three players at tick 120. Verify the first population-based
  attempt at tick 210 with default settings.
- **SC-022** With automatic repairs disabled and default sensor settings,
  compare an Acheron and an equally equipped player ship. Verify maximum
  scan range is ten sectors when healthy and five at 150 sensor damage.
  The NPC still pursues a ship six sectors away but cannot select it for
  attack until detected. At 300 damage verify no local scans or passive
  warnings. Restore sensors and disable the computer. Verify local scans
  resume while passive warnings remain suppressed.

No NPC control RPC is proposed.

## Session option migration

Use `cyclops session create --player Alice --acheron=false` to disable the
NPC. Update scripts to use `--acheron` and JSON clients to use
`acheronEnabled`. Rebuild generated clients against the updated v1 schema.
Go callers use `SessionConfig.AcheronEnabled` (optional boolean pointer)
and `JoinSessionResponse.AcheronEnabled` (boolean).

The binary protobuf field numbers remain 3 and 4 respectively, both using
the boolean wire encoding. Older clients that omit false receive the enabled
default. Upgrade the server before clients to honor explicit disable requests.
The CLI flag, generated source names, and JSON keys change in this release.

## Runtime integration

NPC decisions and lifecycle are server-owned. SCAN omits the cloaked or
warping ship. The private, coordinate-free announcement uses the existing
combat feed and can be read with `session combat`. The first tactical
action can occur on the tick after spawn. Ordinary weapon hits,
installation defenses and hazards apply through the same simulation as
player combat. The scoreboard gives Acheron a separate session total.

The event and score fields are additive to v1. Older clients can keep
their current version. TELL relocation uses the live radio channel. A pending movement keeps
its timing and displacement relative to the new sector. No NPC control
RPC is required.
