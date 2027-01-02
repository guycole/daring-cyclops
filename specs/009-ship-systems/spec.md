# Ship systems and energy management

**Status** Requirements draft. This first section covers energy. Class-based
management, energy and hull capacities, yellow alert thresholds and Flagship rules are confirmed.

Numerical balance values are defaults under the [gameplay balance configuration](../010-gameplay-balance/spec.md).

## Energy profiles

Use the [ship registry](../002-game-session/data-model.md#shiptype) to select
a profile at activation. A Cadet trainer is a Fighter variant. Track current
ship and shield energy independently for each vessel. Lowering shields
preserves their stored energy.

| Profile | Ship capacity | Shield capacity | Combined energy when full | Hull capacity |
| --- | ---: | ---: | ---: | ---: |
| Scout | 5,000 | 5,000 | 10,000 | 2,500 |
| Fighter | 5,000 | 2,500 | 7,500 | 2,500 |
| Trainer Fighter | 5,000 | 5,000 | 10,000 | 2,500 |
| Miner | 5,000 | 3,500 | 8,500 | 2,500 |
| Flagship | 10,000 | 5,000 | 15,000 | 5,000 |

Combined energy is descriptive only. An engine cannot draw shield energy
without a transfer. The [Acheron NPC](../005-acheron-npc/spec.md) has
unlimited ship energy. Acquiring its cloaking device does not grant that supply.

## Red Alert

- **FR-065** Start or refresh Red Alert on the firing ship at each actual
  phaser discharge or photon torpedo launch, including every round in a
  burst. Trigger it on a ship hit by either weapon, even when shields
  absorb the hit. Mine and nova damage to shields, hull or subsystems
  also triggers it. Rejected shots, misses against the target and
  exposure without mine or nova damage do not alert the target.
- **FR-066** For a qualifying event at tick T, set the ship's expiry to
  T + `alerts.red_alert_ticks` (default 15). Red Alert is active immediately
  and clears at the expiry tick unless refreshed. Replace the deadline
  on each event. Never stack durations or let an old deadline clear a
  newer alert. Track yellow alert independently. Apply the [QUIT and
  inactivity restrictions](../002-game-session/spec.md#inactivity-and-returning-players).

**Acceptance checks** Fire a burst at ticks 10, 11 and 12. Verify the
shooter stays on Red Alert through tick 26 and clears at 27. A target
missed by every round remains clear. A fully shielded phaser hit at 20,
mine damage at 30 and nova damage at 40 keep the recipient on alert
through 54. Override the duration to 5 and verify a lone hit at 20
clears at 25.

## Acheron cloaking

- **FR-058** Apply the same cloak rules to human ships, automated ships
  and the Acheron NPC. Activating, maintaining and dropping the cloak
  cost no energy. An equipped ship can toggle it at zero energy.
  [Void access and gate eligibility](../004-galaxy-model/spec.md) depend
  on carrying the device, even while the cloak is off.
- **FR-059** Hide cloaked ships from scans and prevent all phaser locks,
  including those by planets and bases. Cloaking provides no damage
  resistance. Taking damage does not break a surviving ship's cloak.
  MOVE, IMPULSE, GATE, mine laying and radio use preserve cloak state.
  Existing radio and sensor visibility rules still apply.
- **FR-060** Drop cloak when phasers discharge or the first torpedo
  actually launches, including a misfire. Resolve the state change
  before reporting the shot. Queuing, waiting for a weapon and rejecting
  a command without firing leave the cloak unchanged. Apply ordinary
  visibility rules after firing, including inside the Void.
- **FR-061** Require explicit decloaking before DOCK, CAPTURE or BUILD.
  Both ships must be uncloaked to establish and maintain a tractor link.
  Reject cloak activation while linked. Check these conditions at command
  execution and reject incompatible actions without changing cloak state.
- **FR-062** Each phaser discharge or torpedo launch at tick T prevents
  cloak activation until T + `cloaking.recloak_cooldown_ticks` (default 3).
  Restart the cooldown on every launch in a burst, including misfires.
  Rejected shots and mine laying do not start or extend it. Check at
  execution time and reject early activation without delaying the queue.
  Expiry permits activation but does not automatically cloak the ship.
- **FR-063** Require shields down to activate the cloak. Reject activation
  with shields up and leave them raised. A successful shield raise drops
  cloak immediately. A failed raise preserves cloak. Decloaking never
  raises shields automatically. Only firing weapons starts or resets the
  cooldown in FR-062.

### Cloaking acceptance checks

1. With shields down, activate cloak at zero energy and advance several ticks. Verify the
   ship remains hidden and cannot dock until it drops cloak. Verify a
   cloaked ship at either end prevents tractor attachment.
2. Queue a friendly phaser shot followed by a torpedo burst. Verify the
   rejection preserves cloak and the first launch breaks it, even on a
   misfire. Repeat with an Acheron firing phasers and verify concealment
   ends at discharge.
3. Transit a gate into the Void while cloaked, lay a mine, send TELL and
   survive a torpedo hit. Verify cloak persists. Reject CAPTURE and BUILD
   until the ship decloaks, then verify normal planet rules apply and
   observers without devices still cannot see the ship in the Void.
4. Fire phasers at tick 10. Reject activation at 12 and permit it at 13.
   In a separate trial launch torpedoes at 10 and 11. Verify eligibility
   starts at 14, independently of any remaining reload delay. With a
   five-tick override, verify eligibility starts at 16. Reject zero,
   negative and fractional cooldowns at startup.
5. With shields up, verify cloak activation fails without lowering them.
   Lower shields, cloak and force a failed shield raise. Verify the ship
   stays cloaked. Raise shields successfully and verify concealment ends.
   Lower shields again and verify immediate cloaking is possible without
   recent weapons fire. Decloak manually and verify shields remain down.
6. Fire while cloaked at tick 10. Verify shields stay down. Raise and
   lower them before tick 13 and verify the original cooldown still
   expires at tick 13 with default settings.

## Hull damage

- **FR-024** A newly commissioned player ship starts with zero hull damage.
  Destroy it when accumulated hull damage reaches or exceeds its profile's
  `hull_capacity` in damage points. Hull capacity is independent of energy
  reserves and the yellow alert threshold. Zero ship energy alone disables
  the ship under FR-009.

**Playtest check** Verify a Flagship survives 4,999 damage and is destroyed
at 5,000. Other profiles survive 2,499 and are destroyed at 2,500. Override
only `ship_energy.profiles.flagship.hull_capacity` to 6,000 and verify the
Flagship survives 5,000 and is destroyed at 6,000 or above. All energy
limits and other profiles stay unchanged. Reject zero, negative and
fractional capacities at startup with the offending YAML path.

## Ship shield damage

- **FR-025** For an ordinary weapon hit of D damage after immunity and any
  deflection checks, use the raised shield's
  [effective strength](#subsystem-degradation) immediately before impact
  as S. Penetrating damage is D × (1 − S).
  Lowered shields absorb nothing and retain their stored energy.
  Resolve [critical hits](#subsystem-damage) before applying hull damage.
- **FR-026** For raised shields, deduct D × max(S, 0.10) × 0.75 shield
  energy. The minimum factor affects depletion only. Use the configured
  percentages under `shields` as fractions. Calculate both results before
  changing either balance. Clamp shield energy at zero and automatically
  lower exhausted shields. Resolve the next hit using the updated state.
  Player ships cannot regenerate shield energy. Only the
  [Acheron NPC](../005-acheron-npc/spec.md#combat-resources) regenerates
  its shield reserve.
- **FR-027** For each nova striking an exposed ship with raised shields,
  replace ordinary depletion with a uniform whole percentage drawn from
  the session random generator (20 through 30 inclusive by default).
  Deduct that percentage of full shield capacity, clamping and lowering
  as in FR-026. Lowered shields retain stored energy. Even full shields
  can allow nova hull damage. The nova hull damage formula remains open.

**Acceptance checks** Use a Fighter with 2,500 shield capacity and force
noncritical rolls to isolate shield behavior. A 1,000-point
ordinary hit at full strength leaves 1,750 shield energy and zero hull damage.
A second identical hit leaves 1,225 shield energy and adds 300 hull damage.
Starting separately at 125 shield energy, the same hit leaves 50 and adds
950 hull damage. Repeat from 50 to verify automatic lowering at zero.
With shields down and 125 stored, all 1,000 points reach the hull and 125
remain stored. For a nova against full shields, rolls of 20 and 30 leave
2,000 and 1,750 respectively. A 20 roll from 1,000 leaves 500.

Resolve [torpedo deflection](../011-combat-weapons/spec.md#torpedo-deflection)
before ordinary damage. Rounding for fractional damage and energy loss
remains open.

## Subsystem damage

- **FR-028** Track damage independently for ten devices on each player
  ship. These are warp engines, impulse engines, photon torpedo tubes,
  phaser control, deflector shields, computer, life support, subspace
  radio, tractor beam and sensors. Each starts at zero. Positive damage below
  `subsystems.critical_damage` degrades the device. At or above the
  threshold (default 300 points), it is inoperative. Retain excess damage.
- **FR-064** An installed Acheron device is immune to subsystem damage
  until the ship is destroyed. Exclude it from critical hit selection,
  degradation and repairs. Damage to other systems still limits their
  functions, including sensor range, without disabling the device.
- **FR-029** For a penetrating phaser or photon torpedo hit, let P be the
  damage after shield absorption. A critical hit occurs when
  P × (R + 0.10) ≥ 170. Reuse the second [deflection draw V](../011-combat-weapons/spec.md#torpedo-deflection)
  as R for a failed torpedo deflection. Otherwise draw R uniformly from
  [0, 1) using the session generator. Skip the check for deflected or
  fully absorbed shots. A noncritical hit adds P to hull damage.
- **FR-030** On a critical hit, select one of the ten devices uniformly
  using the session generator. Add 50% of P to its damage. A hit to
  deflector shields drops them immediately, even below 300 points.
  Add the remaining share of P to hull damage with an independent uniform
  adjustment of (2 × U − 1) × 50 points, where U is in [0, 1).
  Clamp the hit's hull contribution at zero. Apply FR-024 to the result.

**Acceptance checks** With P = 200, R = 0.74 gives 200 hull damage and
no device damage. At R = 0.75 and U = 0.5, verify 100 hull damage and
100 damage to exactly one device. Starting that device at 199, 200 and
250 gives 299 (degraded), 300 (inoperative) and 350 (inoperative).
Select healthy shields and verify they drop at 100 damage. Repeat with
a failed deflection using V = 0.75 and verify no new critical roll.
Replay the same inputs and seed to reproduce device selection and damage.
Repeat with an Acheron device installed and verify the same subsystem
takes the same damage. After a nonlethal critical hit inside the Void,
verify the ship retains Void access and can still operate the cloak
under the usual shield and cooldown rules.

## Subsystem degradation

**FR-035** Use current device damage D and the configured inoperative
threshold C. Reliability is max(0, 1 − D / C). At the default C of 300,
75 damage gives 75% reliability and 150 gives 50%. Recalculate after
damage or repairs. Healthy devices always work and inoperative ones fail.

**FR-036** For operations requiring a roll, check eligibility first.
At execution, draw uniformly from [0, 1) using the session generator.
A draw strictly below reliability succeeds. Skip draws at certainty.
Report a failed command privately to the operator without revealing hidden target state. Leave STATUS and REPAIR
available for diagnosis and recovery.

- **FR-037 Radio** Check transmission once per message. If successful, check
  reception separately for each eligible recipient using their radio.
  A failed reception loses only that copy. Apply these checks to
  [remote friendly ship reports](../014-team-intelligence/spec.md#friendly-ship-reports).
  Keep mandatory global combat
  and planetary announcements independent of player radio traffic.
- **FR-038 Deflector shields** Multiply the stored shield fraction by reliability
  for absorption and torpedo deflection. With 80% charge and 75 damage,
  effective strength is 60%. Repairs restore effectiveness without adding
  shield energy. A critical hit to shield control still drops the shields.
- **FR-039 Warp and impulse engines** Reject an inoperative engine
  immediately. Roll once for a degraded engine on a valid move. On failure,
  stall for one tick by default at the origin in normal space without propulsion energy cost, then release the queue. On success,
  apply the [warp range limit](../008-ship-movement/spec.md#damaged-warp-range)
  for MOVE and retain normal transit duration under
  [movement FR-015](../008-ship-movement/spec.md#transit-and-command-sequencing).
  Invalid moves still return immediately. GATE uses neither engine.
- **FR-040 Computer and tractor beam** Roll for computed targeting and
  navigation accuracy using computer reliability. Roll for tractor lock
  acquisition using the initiating ship's tractor beam reliability. A failed
  lock leaves both ships unattached.
- **FR-041 Weapons and life support** Use the existing
  [phaser power and cooldown rules](../011-combat-weapons/spec.md#ship-phasers).
  Damaged torpedo tubes reduce [launch accuracy](../011-combat-weapons/spec.md#torpedo-accuracy-and-misfires)
  and increase reload time. Do not
  add a separate firing failure roll for these devices. Life support uses
  the emergency countdown in FR-034 once inoperative.
- **FR-057 Sensors** Track sensor damage separately from computer damage.
  Apply the same critical threshold, automatic repairs and REPAIR command
  as for other devices. Sensor damage degrades [scans and passive detection](../013-scan/spec.md#sensor-damage-and-passive-warnings).
  Computer damage affects automated threat assessment independently.
  Neither failure suppresses mandatory game announcements.

**Acceptance checks** At 150 radio damage, a transmission draw of 0.50
fails and 0.49 succeeds. After a successful send, two equally damaged
receivers drawing 0.49 and 0.50 receive and miss the message respectively.
Both still receive mandatory announcements. At 80% shield charge and 75
device damage, 100 incoming damage penetrates for 40 before critical checks.
After 30 points of repair at unchanged charge, effective strength is 68%.
Replay the same seed and commands to verify identical outcomes.

**Open decisions** Define computed targeting error magnitude.

## Automatic repairs

- **FR-031** Each simulation tick, reduce damage on every damaged device
  independently by `subsystems.repairs.automatic_per_tick` (default 30
  damage points). Stop at zero and update each device's condition under
  FR-028. Automatic repairs leave hull damage, ship energy and shield
  energy unchanged.

**Acceptance checks** Start three devices at 330, 320 and 10 damage.
After one tick verify 300 (inoperative), 290 (degraded) and 0 (fully
operational). After another tick verify 270, 260 and 0. Repeat from the
initial state with a rate of 10 and verify 320, 310 and 0 after one tick.

## Explicit repairs

- **FR-032** REPAIR supplements automatic repairs, costs no ship energy
  and works at zero energy. The ship remains vulnerable. Later commands
  wait until completion. Apply the explicit amount once at completion
  to each currently damaged device, stopping at zero. Leave hull damage
  and energy reserves unchanged.
- **FR-033** When REPAIR reaches the front of the queue, determine the
  largest current device damage M. If M is zero, return immediately.
  The default amount B is 50 points underway or 100 docked (underway
  amount × docked speed multiplier). Use B for REPAIR, the requested
  positive integer for REPAIR N and M for REPAIR ALL. Cap the amount
  at M. Schedule completion after ceil(4 × capped amount / B) ticks
  using the configured default duration in place of 4. An appended
  DAMAGE reports device conditions after repairs.

**Acceptance checks** Start with two devices at 600 and 100 damage.
After four ticks of default REPAIR, verify 430 and 0 underway or 380
and 0 docked. Repeat at zero energy with a queued STATUS. Verify STATUS
runs after completion. With 200 damage, REPAIR 200 takes 16 ticks
underway or 8 docked. With only 25 damage, REPAIR ALL and REPAIR 200
both schedule two ticks underway. A healthy ship incurs no delay.

## Playtest configuration

Treat the numbers above and in the scenarios below as initial defaults.
The [shared YAML example](../../config/cyclops.example.yaml) groups them
under `ship_energy`. Follow the [startup rules](../003-simulation-engine/spec.md#functional-requirements)
for loading overrides. The server does not yet load these profiles.

- **FR-010** Resolve a typed energy profile for each class and the Trainer
  variant. Keep these limits separate from each ship's changing balances.
  Derive combined capacity and the warning threshold from the profile.
  Compare remaining ship energy × 100 with ship capacity × the configured
  alert percentage to avoid rounding the cutoff.
- **FR-011** Require positive integer capacities, a whole-number alert
  percentage from 1 through 100, and a nonnegative integer shield-raising
  cost. Report invalid settings by their YAML path at startup.
- **FR-012** Keep resolved settings fixed for the session. For repeatable
  tournaments, record the effective settings alongside the seed.

**Playtest check** Override only Flagship ship capacity to 12,000. Verify
a 2,400-unit warning threshold, unchanged 5,000-unit shield capacity, and
unchanged profiles for every other class. Restore the defaults and verify
the threshold returns to 2,000.

## Existing movement rules

- **FR-001** Charge MOVE and IMPULSE for the requested distance once
  engines engage, even when obstructed. Reject invalid moves without charge.
- **FR-002** A GATE transfer draws class-dependent energy from both gates.
  Any positive ship energy permits [gate travel](../008-ship-movement/spec.md#stargate-operation)
  subject to other gate checks. Transit consumes no ship energy. Lowering shields is free and raising
  them costs 100 ship energy. See [movement](../008-ship-movement/spec.md).

## Confirmed energy rules

- **FR-004** Trigger yellow alert at or below 20% of ship energy capacity.
  Use ship energy alone. The threshold is 2,000 units for the Flagship and
  1,000 for all other player ships. Clear the low-energy warning above it.
- **FR-007** Friendly ships may dock with the Flagship for resupply.
  Docking, resupply and transfers never move an installed
  [Acheron device](../004-galaxy-model/spec.md) between ships.
  Deduct supplied energy from the Flagship's own ship energy reserve.
- **FR-008** Only Admirals may command a Flagship. Each team may operate
  one at a time. Its safe warp range is four sectors and its maximum is six.
- **FR-013** No player ship generates energy, including a docked Flagship.
  Only docking for resupply or receiving an energy transfer can increase
  a ship's total stored energy. Moving energy between ship and shield
  reserves cannot increase that total. The Acheron's unlimited supply
  remains a separate NPC rule.
- **FR-014** Planets, bases, and stargates regenerate their own energy
  independently as simulation ticks advance, up to their respective
  capacities. Use separate configurable rates in energy units per tick.
  Gate regeneration follows [movement FR-012](../008-ship-movement/spec.md).

## Torpedo manufacture

- **FR-042** Friendly planets and starbases manufacture photon torpedoes
  on demand for docked ships. Each round costs 100 energy units by
  default, configured by `torpedoes.manufacturing_energy_per_round`.
  Use the same regenerating reserve as refueling and defensive phaser fire.
  Installations keep no torpedo stockpile.
- **FR-043** Supply only whole rounds that fit aboard the ship and are
  affordable at the time of resupply, subject to the docking limit.
  Debit the installation once for the rounds actually delivered. If all
  eligible torpedo stores are full or energy cannot cover one round,
  charge nothing for torpedoes.
- **FR-044** Each DOCK supplies up to 10 torpedoes from a friendly
  starbase, 5 from a friendly planet or 10 from a friendly Flagship.
  Configure each limit under `torpedoes.replenishment_per_dock`.
  Limit delivery to free storage and available supply. A Flagship
  transfers existing reserve torpedoes and deducts only the rounds
  delivered. The manufacturing energy charge applies only to installations.

**Acceptance check** For both installation types, start with 250 energy
and the default cost. With room and docking allowance
for three rounds, supply two and leave 50 energy. Verify another request
delivers none. Regenerate 50 energy and verify the next request delivers
one and leaves zero for defense. Repeat with all torpedo stores full and verify
the reserve remains unchanged. Override the cost to 125 and verify that
two rounds consume all 250 units.

With defaults and ten empty magazine slots, verify a fully supplied
starbase delivers ten for 1,000 energy and a planet delivers five for
500 energy. A Flagship with twelve reserve rounds delivers ten and
retains two. Repeat with only three empty slots and verify it retains
nine. MegaWars lists the installation limits. The Flagship limit is a
Cyclops default.

## Mine manufacture

- **FR-049** Only friendly planets and starbases manufacture ammunition
  for docked ships. No ship, including a Flagship, manufactures photon
  mines or torpedoes. A Flagship supplying a Miner transfers existing
  mines from its fleet reserve and deducts exactly the quantity delivered.
- **FR-050** Manufacture mines on demand for Miners and Flagship reserves.
  Each mine costs 100 installation energy units by default. Each DOCK
  supplies up to 10 mines from a starbase or 5 from a planet. Apply these
  limits separately from torpedo limits. Deliver only whole mines that
  fit and that the remaining installation energy can cover. Charge only
  for mines delivered. Follow FR-048 for Flagship ammunition priority.

**Acceptance checks** With full torpedo stores and ten empty mine slots,
verify a starbase supplies ten mines for 1,000 energy and a planet supplies
five for 500. With 250 energy available, either supplies two and retains
50 energy. A Flagship with three reserve mines and ample ship energy can
supply at most three to a Miner. A second request yields none.

## Flagship ammunition

- **FR-045** Track the Flagship's ready magazine (10 torpedoes), fleet
  reserve (50 torpedoes) and mine reserve (50 photon mines) separately.
  Fire only from the ready magazine. Both personal RELOAD and friendly
  resupply under FR-044 draw from the same fleet reserve. Mine reserves
  supply friendly Miners only. The Flagship cannot deploy mines or move
  them into its ready magazine.
- **FR-046** Only a Flagship may issue RELOAD. When it reaches the head
  of the command queue, reject a full magazine or empty torpedo reserve
  without spending ticks. Otherwise hold subsequent commands for 10 ticks,
  even for a partial refill. The Flagship remains vulnerable throughout.
  [Automatic tube reloading](../011-combat-weapons/spec.md#photon-torpedoes)
  after firing must finish before RELOAD can start.
- **FR-047** At completion transfer the lesser of current free magazine
  space and remaining reserve torpedoes. Update both counts together.
  Resolve competing DOCK and RELOAD actions in session event order so
  a round can be issued only once. Never refill the magazine automatically
  from reserves after a burst.
- **FR-048** When a Flagship docks at a friendly starbase or planet,
  DOCK automatically fills the ready magazine first, then the fleet
  torpedo reserve, then the mine reserve. Skip full stores. Both torpedo
  stores share one FR-044 allowance per DOCK. Charge the installation
  only for rounds delivered under FR-042 and FR-043. No separate supply
  command or DOCK selector is required. RELOAD remains an internal transfer.

**Acceptance checks** Start RELOAD at tick 20 with three ready and 50
reserve torpedoes. Verify no transfer through tick 29. At tick 30 verify
ten ready and 43 in reserve before a queued STATUS runs. Repeat with
five reserve rounds and supply three to a visitor during the wait.
Verify five ready and zero reserve at completion. Both cases leave mines
unchanged. Override the delay to six ticks and verify completion at 26.

With ample installation energy and full mine stores, start at four ready
and 30 reserve torpedoes. Three successive starbase DOCK commands yield
(10, 34), (10, 44) and (10, 50). Verify torpedo charges of 1,000, 1,000
and 600 energy. From the same starting state, two planetary DOCK commands
yield (9, 30) and (10, 34). With only 500 energy available for torpedoes,
a starbase delivers five to the ready magazine and none to reserves.

## Planet and starbase defenses

- **FR-019** Each planet and starbase has its own finite energy reserve.
  Charge that reserve for energy transfers, [torpedoes](#torpedo-manufacture),
  [mines](#mine-manufacture) and defensive phaser shots. Never spend more than is available.
  At zero energy the installation remains intact. Regeneration under FR-014
  restores resupply and firing as each cost becomes affordable.
  Track starbase shields separately from this reserve for
  [nova damage](../011-combat-weapons/spec.md#nova-effects).
- **FR-056** At galaxy generation, fill every planet and starbase to
  its configured operational energy capacity. This applies once per new
  game, including installations in the Void. Capture and [conversion](../012-planet-capture/spec.md#build)
  preserve the existing balance.
- **FR-052** Each simulation tick, restore 25 energy units per planet
  (capacity 5,000) and 50 per starbase (capacity 10,000). Independently
  restore 10 shield points per surviving starbase (capacity 1,000), even
  at zero energy. Cap each reserve separately. Rates are independent of
  player count and command activity. Regeneration never restores lost
  BUILDs or destroyed installations. See [balance settings](../010-gameplay-balance/spec.md).
- **FR-020** Neutral planets, captured planets and starbases use only
  phasers for automatic defense. They never launch torpedoes. Friendly
  planets and starbases can supply torpedoes to docked ships.
  Fire on eligible enemy ships and the Acheron in range. Never target
  friendly ships. Recheck
  current ownership, visibility, phaser readiness, and available energy
  before firing. Respect [Acheron cloaking](../005-acheron-npc/spec.md)
  and [transit immunity](../008-ship-movement/spec.md#transit-and-command-sequencing).
  Neutral planets fire on eligible Federation ships, Empire ships, and
  the Acheron. After capture, the planet immediately treats the capturing
  team as friendly and continues to target the opposing team and the Acheron.
  The [final defensive shot](../012-planet-capture/spec.md#capture) uses
  the former allegiance and fortifications. Regular defense continues
  while CAPTURE is pending.
- **FR-053** Check defenses every four simulation ticks by default,
  independently of player count and command activity. Captured planets
  and surviving starbases activate every cycle. For each neutral planet,
  roll once per cycle using the session generator. A uniform integer from
  1 through 100 at or below 50 activates defense against all eligible
  targets. Otherwise skip that cycle without cost or announcement.
- **FR-054** Measure range as max(|Δx|, |Δy|), including the boundary.
  Planets reach two sectors with power 50 + 30 × current BUILDs.
  Starbases reach four sectors with power 200 even at reduced shields.
  Do not scale power by player count or split it among targets.
- **FR-055** Charge one energy unit per point of firing power per shot,
  before distance attenuation or target defenses. If the reserve cannot
  fund a full shot, do not fire. Apply normal [phaser attenuation](../011-combat-weapons/spec.md#ship-phasers),
  shield absorption and critical hits. Ship firing costs, overheating and
  bank cooldowns do not apply to installations.
- **FR-051** During each active defensive cycle, a planet or starbase
  fires one phaser shot at each eligible target in range while it can
  afford the shots. Resolve and charge each shot separately, including
  misses. Recheck FR-020 before each shot and skip any target that is
  no longer eligible. Never fire twice at the same target in one cycle.
  Apply FR-021 separately to every shot a planet fires.
- **FR-021** Whenever a neutral or captured planet fires, notify every player
  in that game once per shot, regardless of team, distance, or player state.
  Announce misses as well as hits. Do not announce a shot that never fired.
  Include the simulation tick, planet allegiance, fortification level,
  planet coordinates, weapon (phasers), hit or miss, damage inflicted, target ship
  name, target coordinates, and target shield percentage after the shot.
  Report zero damage on a miss. Reveal these details beyond sensor range.
  Apply [Void visibility rules](../004-galaxy-model/spec.md) separately
  to the planet and target, omitting details that reveal hidden objects.
  If both objects are hidden, still report that a planet fired.

## Ship combat announcements

- **FR-022** By default, announce each resolved ship-to-ship weapon shot
  once to every player in the same game, including players in the lobby
  and respawn queue. Include Acheron combat. Report hits and misses,
  regardless of team or sensor range. Rejected commands produce no shot.
- **FR-023** Report the tick, attacker, firing position, weapon, outcome,
  and relevant target and impact details. Include damage and remaining
  shield percentage when applicable. Filter each report for Void and
  cloak visibility before delivery. A hidden participant's identity and
  position must remain hidden. Never disclose a target on an untargeted miss.

## Dead in space and rescue

- **FR-009** At zero ship energy, an intact ship is disabled. Preserve its
  position, ownership, equipment, and remaining shield energy. The ship
  remains vulnerable to attack under normal targeting rules. Report the
  disabled condition in STATUS and the acting player's structured view.
- **FR-015** While disabled, reject MOVE, IMPULSE, GATE, phaser fire, and raising
  shields. Permit [SCAN and SRSCAN](../013-scan/spec.md#commands-and-timing),
  REPAIR, STATUS, radio calls including
  [DISTRESS](../014-team-intelligence/spec.md#distress), lowering shields,
  receiving energy,
  transferring remaining shield energy to ship reserves, and being towed.
  Ordinary equipment and proximity requirements still apply.
- **FR-016** A disabled ship may dock with an adjacent friendly planet,
  base, or Flagship. A friendly ship may transfer energy directly or
  [tow the disabled vessel](../008-ship-movement/spec.md#tractor-beam-rescue)
  into docking range. Reaching docking range alone does not refuel it.
- **FR-017** Clear the disabled condition when ship energy becomes positive.
  Check each command's cost and device requirements when it reaches the
  head of the queue. Recovery requires neither respawn nor ACTIVATE.
- **FR-018** Life support consumes no ship energy. Only critical life-support
  damage starts its independent emergency countdown. Repair life support
  or dock before expiry to save the crew. Receiving energy alone does not
  repair life support or reset its countdown.
- **FR-034** Start with five emergency ticks and refill reserves on docking.
  Each tick, apply automatic repairs and any completing REPAIR before
  checking life support. If undocked and life support remains inoperative,
  consume one reserve tick. At zero the crew dies and the ship is lost.
  Restoring operation stops consumption without refilling reserves.

**Acceptance check** With full reserves and only automatic repairs, start
undocked at 449 life-support damage. After five ticks verify 299 damage
and one reserve tick left. Repeat from 450 and verify the ship is lost
at 300 damage on tick five. Repeat from 450 with REPAIR 50 completing on
tick five and verify survival at 250 damage.

## Proposed rules for review

- **FR-003** Start with both reserves full. Bound each reserve by its own
  profile capacity. Allow lossless transfers in either direction within
  the ship. Expose separate current and maximum values to the acting player.
- **FR-005** Permit transfers to adjacent friendly ships with 10% loss.
  Limit the amount sent to what the recipient can accept after loss.
- **FR-006** Each DOCK at a friendly base restores up to 1,000 ship and
  500 shield units. A friendly planet restores up to 500 and 250 respectively.
  Apply each capacity independently.

## Acceptance scenarios for review

1. Transfer 500 ship units to a Fighter with 2,000 shield units. Verify the
   shields reach 2,500 and the ship loses exactly 500. A Trainer with the
   same starting values still has room for 2,500 additional shield units.
2. With sufficient headroom, a friendly recipient gains 900 from a transfer
   of 1,000. An out-of-range request changes neither ship.
3. Dock a Miner with 4,800 ship and 3,100 shield energy at a base. Verify
   5,000 and 3,500 after docking. Another ship's reserves remain unchanged.
4. Transfer with 2,000 ship energy. Verify 2,000 on arrival
   and 1,900 only after a subsequent SHIELDS UP command.
5. A Flagship with 2,500 ship energy supplies 500 units to a docked ally.
   Verify the Flagship has 2,000 ship energy and enters yellow alert even
   with full shields. Advance 100 idle ticks and verify no energy returns.
6. Verify the low-energy warning clears at 2,001 units for a Flagship and
   1,001 for a Fighter. At exactly 2,000 and 1,000 respectively it is active.
7. Partially deplete each player ship profile, a planet, a base, and a
   gate. Advance ticks without docking, transfers, or other actions. Verify
   each ship's reserves stay unchanged while each installation recovers
   at its configured rate and stops at capacity.
8. Disable the last ship on a team. Verify the game continues, the kill
   queue stays unchanged, and the captain can radio for help. Advance ticks
   with healthy life support. Verify no automatic energy recovery or crew death.
9. Repeat recovery separately by drawing on shield reserves, receiving a
   friendly transfer, docking with a visiting Flagship, and taking a tow
   to a friendly planet followed by DOCK. Verify the same ship resumes play.
10. Critically damage life support and restore ship energy by transfer.
    Verify the emergency countdown continues. Repeat with timely repair or
    docking and verify the crew survives.
11. For both a planet and a starbase, use a docking transfer to leave less
    energy than one shot costs. Verify no shot occurs until regeneration
    covers the cost. Fire once and verify the reserve is debited once.
    Repeat with two eligible enemy ships, a visible Acheron and a friendly
    ship in range together. With energy for three shots, verify one attack
    per eligible target and three charges. With energy for only two shots,
    verify attacks on two distinct eligible targets and two charges.
    For a planet, verify one announcement per shot, including misses.
    With no spending or incoming damage, start both energy reserves at
    zero and the base at 995 shield points. After one tick verify 25
    planet energy, 50 base energy and 1,000 base shields. After 200 ticks
    verify both energy reserves are full and remain capped. Repeat with
    different player counts. Destroy the base and verify it stays absent.
12. Present a friendly ship, an enemy ship, and a visible Acheron separately
    in range. Verify both installation types fire on the latter two only.
    Repeat after a planet changes hands and verify its allegiance reverses.
    A cloaked Acheron cannot be targeted by phasers.
13. With sufficient energy and weapons ready, present a Federation ship,
    an Empire ship, and a visible Acheron to a neutral planet one at a time.
    Force active cycles and verify it fires on each. Capture it for the Federation before the next
    shot. Verify it spares Federation ships and still fires on Empire ships
    and the visible Acheron. Repeat with the teams reversed.
    For neutral planets, captured planets and starbases, verify each
    defensive shot debits phaser energy and creates no torpedo in flight.
    With insufficient phaser energy, verify no torpedo launches even
    when a friendly installation can resupply a docked ship.
14. Have a planet fire twice at an eligible target and miss once. Verify
    two messages each for both teams, a distant automated player, a lobby
    player, and a queued player. Verify no messages in another game. Check
    that hidden coordinates and identities are absent for unauthorized
    recipients. Exhaust the planet's energy and verify no further message
    appears until it fires again.
15. Outside the Void, an Empire planet with three builds at (15, 16)
    hits Wasp at (15, 17) with phasers for 155.5 units, leaving 66.8%
    shields. Verify a player beyond sensor range receives all these details.
    Repeat with the planet hidden in the Void. Omit its allegiance, build
    level, and coordinates while retaining the visible target's details.

16. Fire one hit and one miss. Verify the attacker, victim, a distant
    automated player, and a lobby player each receive two reports, while
    another game receives none. Repeat with a hidden attacker and verify
    observers cannot identify or locate it from the reports.

### Defensive phaser acceptance checks

- Before the first tick, verify all generated planets have 5,000 energy
  and both teams' bases have 10,000 each. Override the respective
  capacities to 4,000 and 8,000 in another session and verify those
  starting balances without changing the first session.

- At offsets (2, 2) and (3, 0), only the first target is in planetary
  range. For zero through four BUILDs verify 50, 80, 110, 140 and 170
  energy per shot. Losing one BUILD immediately reduces the next shot's
  power by 30. Repeat with different player counts.
- With two eligible targets, force neutral activation rolls of 50 and 51
  on successive cycles. Verify two shots and two announcements on the
  first cycle and none on the second, with no additional firing cost.
- A damaged starbase with 400 energy can fire at two targets four sectors
  away, including diagonally. Exclude a third at five sectors. With no
  other spending, four ticks restore 200 energy, enough for one shot.
  Verify 199 energy at the firing check produces no shot or debit.

## Evidence and open decisions

MegaWars sections 2.3 and 2.5 show 5,000 ship units in the class examples.
The Flagship example lists 3,500 shield units while the explicit shield
schedule specifies 5,000. This draft uses the schedule. The Flagship
description also mentions extra energy and resupply without quantifying a
separate reserve. DECWAR.DOC lines 152–165 give a common 5,000 / 2,500
baseline. MegaWars sections 7.6 and 7.8 supply the docking and transfer examples.

The 10,000-unit Flagship reserve is a Cyclops design choice.
Remaining decisions include movement costs,
Flagship energy transfer limits per docking action, transfer losses and
rounding, and whether a voluntary action may exhaust ship energy.
Choose target priority when energy cannot cover all shots.

## Runtime reporting contract

[GetShipStatus](../002-game-session/contracts/session.proto) adds a queued,
player-scoped snapshot to v1. Existing clients and the public GetSessionStatus
response are unchanged. An older server returns UNIMPLEMENTED. Clients can
retry after timeout. Each request observes its own execution tick and leaves
the simulation clock, energy and random generator unchanged.

The server resolves the ship from the session and supplied player identity.
No target or origin can be selected. This is disclosure scoping only.
Usernames remain unauthenticated. Inactive players receive a typed failure.
A ship lost while waiting cancels pending reports.

STATUS and DAMAGE use the same response. CLI field selection affects display
only. Report ten devices including healthy devices. Give raw damage even above
the critical threshold and normalized reliability in [0, 1]. An absent
life_support_countdown means emergency air is inactive. Report remaining
reserves independently. Omit inapplicable ammunition stores, preserving an
explicit zero for empty stores. Report warp and sensor range after damage
before energy constraints.

For playtesting, commission ships with both energy reserves and ammunition
full, shields lowered and radio enabled. Use the MegaWars ship examples for
ready ammunition under `ammunition` in YAML. Scouts and Fighters carry ten
torpedoes, Trainers use Fighter ammunition, and Miners carry five torpedoes
and ten mines. Flagships use the existing three `flagship` capacities.
Combat, radio controls, docking and resupply will update their respective
fields as those systems become available.

## Docking runtime

DockShip adds installation resupply to v1. Supply explicit adjacent
installation coordinates, including diagonals. The server validates
the current ship position, ownership, cloak and Void access when the
order reaches the front of the queue. Unavailable targets share one
typed failure. A successful DOCK takes effect at that tick. Successful
propulsion or gate departure clears the docked state.

At each DOCK, debit the shared installation energy reserve in this order.
Supply ship and shield energy at one unit per unit delivered, then
manufacture torpedoes and mines. Starbase shields remain a separate
defensive reserve. Apply the per-action energy limits under `docking`
in YAML and cap delivery by headroom and available power. Refill emergency
air on docking. Installations regenerate before commands complete on
each tick. Docking does not trigger recurring transfers.

Retry with the same player, coordinates and request ID to retrieve the
same result within the shared 128-result movement and docking history.
Using the same ID for a different command returns ALREADY_EXISTS.
A timed-out RPC may still complete its accepted order. Older clients need
no migration. Older servers reply UNIMPLEMENTED for newer RPC methods.

### Direct transfer and Flagship docking

ENERGY accepts the canonical name of an adjacent friendly ship and a
maximum debit in whole units. It resolves the target at the front of
the sender's queue. Cloaked ships cannot participate. A hidden or
unreachable recipient returns the same unavailable failure. The ship
names accepted by ENERGY and Flagship DOCK are case-insensitive.

The delivered amount is the floor of the allowed debit multiplied by
the configured efficiency, capped by receiver headroom. Charge the
smallest debit that delivers that amount. If no whole unit can be
delivered, return a typed failure. The default loss of 10% is under
`energy_transfer`. Both ships' balances change in one operation.

DOCK can target the name of a stationary adjacent friendly Flagship.
Refill the visitor's emergency air. Transfer up to 500 ship energy
without a surcharge, up to ten torpedoes from the fleet reserve, and
up to ten mines for visiting Miners. Leave shields and the Flagship's
ready magazine unchanged. Apply each capacity and available balance
separately. The caps are configurable under `docking` and
`torpedoes.replenishment_per_dock`. Departure on either ship or loss
of either ship ends docking. Docking makes a single resupply transfer.

TransferEnergy and Flagship DOCK share the existing per-player request
history. The DockShip extension is additive. Older servers may reject
a Flagship target as an invalid DOCK request.
