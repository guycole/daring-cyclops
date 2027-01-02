# Gameplay balance configuration

**Status** Adopted design. The startup loader validates the common file. Gameplay settings take effect as their systems are implemented.

## Operator scenario

An operator can tune gameplay using the [common YAML file](../../config/cyclops.example.yaml)
without editing Go or rebuilding the Docker image. For example, set only
`movement.duration_ticks.move` to 3, restart the server, and start a game.
A MOVE beginning at tick 10 completes at tick 13. A queued SCAN waits until
arrival. IMPULSE and GATE still take two ticks.

## Requirements

- **FR-001** Treat numerical balance values in feature specifications as
  defaults. Keep rules such as command ordering, access control, and the
  distinction between warp and impulse in server logic.
- **FR-002** Follow the [startup configuration rules](../003-simulation-engine/spec.md).
  Support a read-only mounted file in Docker. Merge partial overrides by
  field before validation. Distinguish omission from an explicit zero.
  Reject unknown or duplicate keys and invalid combinations before serving.
  Identify the offending YAML path and expected units or range.
- **FR-003** Resolve typed settings once per session, including allowed
  session overrides such as respawn wait. Keep the result immutable and
  separate from changing balances, damage, and timers. Apply the same
  rules to human and automated players. Clients cannot override costs.
- **FR-004** Record the effective gameplay values and layout revision with
  the tournament seed and server version for replay. Keep operational
  settings and secrets out of that record. A seed alone does not identify
  a ruleset. Preserve the record when persistence is introduced.
- **FR-005** Express gameplay durations in simulation ticks, distances in
  sectors, promotion thresholds in cumulative points, and percentages
  on a 0–100 scale. Validate positive durations and ranges, safe warp at
  or below maximum, and strictly increasing positive promotion thresholds.
  Apply the [energy profile validation rules](../009-ship-systems/spec.md).
- **FR-006** For each new balance setting, document the unit, default,
  allowed range, and effects on related values. Cover overrides and invalid
  values in tests. Derive dependent quantities such as yellow alert energy.

- **FR-007** Default `notifications.ship_combat_scope` to `global` within
  each game. This is the only initial value. If playtesting favors local
  reports, define a radius in sectors and recipient rules before enabling
  a local option. Planetary fire has its own announcement rule.

## Coverage

| Topic | Defaults currently documented | Still to decide |
| --- | --- | --- |
| [Acheron attacks](../005-acheron-npc/spec.md#attack-cadence-and-weapon-selection) | Under `acheron`, require positive integers for `attack_range` (10 sectors), `attack_interval_ticks` (2 ticks) and `torpedo_burst_size` (3 rounds). Require whole `phaser_energy` (200 units) within shared phaser limits and integer `phaser_selection_percent` (50) from 0 through 100. | — |
| [Acheron durability and movement](../005-acheron-npc/spec.md#combat-resources) | Under `acheron`, require positive integers for `hull_capacity` (2,500 damage points), `shield_capacity` (2,500 energy units), `shield_regeneration_per_tick` (10 energy units per tick) and `max_move_sectors` (4 sectors per move). | — |
| [Acheron movement timing](../005-acheron-npc/spec.md#movement-timing) | `acheron.move_interval_ticks` requires a positive integer (default 4 ticks between MOVE or IMPULSE starts). Travel durations use the shared movement settings. | — |
| [Initial Acheron spawn](../005-acheron-npc/spec.md#functional-requirements) | `acheron.initial_spawn_delay_ticks` requires a positive integer (default 15 simulation ticks from first activation). Independent of respawn timing. | — |
| [Acheron spawn warning](../005-acheron-npc/spec.md#spawn-placement-and-warning) | `acheron.spawn_warning_radius` defaults to 10 sectors. Require a positive integer. | — |
| [Acheron respawn](../005-acheron-npc/spec.md#respawn-timing) | Under `acheron`, require positive integers for `respawn_ticks_per_player` (30) and `respawn_retry_ticks` (5). Require an integer from 0 through 100 for `respawn_probability_percent` (80). | — |
| [Acheron contact](../005-acheron-npc/spec.md#acheron-contact) | `acheron.tell_relocation_percent` defaults to 25. Require an integer from 0 through 100. | — |
| [Red Alert](../009-ship-systems/spec.md#red-alert) | `alerts.red_alert_ticks` requires a positive integer. Default 15 simulation ticks from the latest qualifying event. | — |
| [Cloaking](../009-ship-systems/spec.md#acheron-cloaking) | `cloaking.recloak_cooldown_ticks` defaults to 3 simulation ticks after the last shot. Require a positive integer. | — |
| Movement | Command durations, one-tick engine stall, class warp ranges, [damage-based range limits](../008-ship-movement/spec.md#damaged-warp-range) and towing multiplier, 4 energy per squared sector, 2× with shields up | — |
| Energy, shields and hull | Per-profile energy and hull capacities, alert percentage, shield activation cost | Transfer losses and docking amounts |
| [Ship shield damage](../009-ship-systems/spec.md#ship-shield-damage) | 75% energy cost, 10% minimum depletion factor, nova loss of 20–30% of capacity | Fractional rounding |
| [Torpedo flight](../011-combat-weapons/spec.md#photon-torpedoes) | One tick between burst launches, two sectors per tick starting one tick after launch | Range distribution |
| [Torpedo accuracy and misfires](../011-combat-weapons/spec.md#torpedo-accuracy-and-misfires) | 10% normal drift, up to 5% each from damage and shields, 4% misfire chance, 10% extra drift, abort remaining burst, 20% chance of 50–350 tube damage on misfire | — |
| [Torpedo reload](../011-combat-weapons/spec.md#photon-torpedoes) | Three ticks per launch plus one per complete 100 tube damage points per launch | — |
| [Torpedo deflection](../011-combat-weapons/spec.md#torpedo-deflection) | Enabled, 10% probability offset, 5% shield loss scale | — |
| [Torpedo manufacture](../009-ship-systems/spec.md#torpedo-manufacture) | 100 installation energy units per round, up to 10 rounds per DOCK at a starbase or Flagship and 5 at a planet | — |
| [Flagship ammunition](../009-ship-systems/spec.md#flagship-ammunition) | 10 ready torpedoes, 50 reserve torpedoes, 50 reserve mines, 10 ticks per RELOAD | — |
| [Mine manufacture](../009-ship-systems/spec.md#mine-manufacture) | 100 installation energy units per mine, up to 10 per starbase DOCK or 5 per planet DOCK | — |
| Planets and bases | Full energy at galaxy generation, one full-power shot per eligible target while energy lasts every four ticks | Target priority when energy is insufficient |
| [Stargates](../008-ship-movement/spec.md#gate-energy-model) | Range 35 sectors, start full at 1,000 energy, recover 50 per tick, charge each gate by class | — |
| [Gate integrity](../008-ship-movement/spec.md#gate-integrity-and-announcements) | 1,000 capacity, recover 25 per tick, operate at 500 or above, 100–200 damage per torpedo or adjacent mine, distance-based nova damage | — |
| Weapons | Trainer damage percentage | Remaining weapon damage and timing |
| [Ship phasers](../011-combat-weapons/spec.md#ship-phasers) | Two banks, ten sectors, 50–500 energy, four ticks per bank, configurable damage modifiers and overheating | Overheat severity and planetary hit chance |
| [Photon mines](../011-combat-weapons/spec.md#photon-mines) | One torpedo equivalent, one-sector blast radius, 50% chance per adjacent mine, one tick per generation | — |
| Novas | Two-sector radius, 50% ignition per adjacent star per blast, one tick per generation, three builds or 200–299 shield points per hit | Duration, ship damage by distance and mine trigger chance |
| [Subsystem damage](../009-ship-systems/spec.md#subsystem-damage) | Inoperative at 300 points, critical hit threshold 170, 10% roll offset, 50% device share, 50-point hull variance | Computed targeting errors |
| [Device repairs](../009-ship-systems/spec.md#explicit-repairs) | 30 points per device per tick plus 50 per default REPAIR over four ticks, double explicit rate docked | Hull repair amounts |
| Life support | Five reserve ticks, checked after repairs | — |
| [CAPTURE and BUILD](../012-planet-capture/spec.md) | Capture takes 5 ticks plus 1 tick and 50 energy per BUILD. Construction takes 5 ticks at zero energy. Converted bases retain planetary energy and start with full shields | — |
| [Sensors](../013-scan/spec.md#sensor-damage-and-passive-warnings) | Maximum radius 10 sectors, short range 7 sectors, passive check every tick, scanning permitted at zero energy | — |
| [Scoring](../016-scoring/spec.md) | Damage rates, destruction awards and penalties, Cadet percentage, promotion points, capture and BUILD awards | — |

[Installation reserves](../009-ship-systems/spec.md#planet-and-starbase-defenses)
use positive integer capacities and nonnegative integer regeneration rates.
Zero disables regeneration for that resource alone.

| YAML section | Resource | Capacity | Restored per simulation tick |
| --- | --- | ---: | ---: |
| `planets` | Energy | 5,000 | 25 |
| `starbases` | Energy | 10,000 | 50 |
| `starbases` | Shields | 1,000 | 10 |

Use `energy_capacity` and `energy_regeneration_per_tick` in each section.
For starbase shields use `shield_capacity` and `shield_regeneration_per_tick`.

For both installation types, require positive integers for `phaser_range`
in sectors (planet 2, starbase 4) and `firing_interval_ticks` (both 4).
Require positive integer power for `planets.base_phaser_power` (50) and
`starbases.phaser_power` (200). Require a nonnegative integer for
`planets.phaser_power_per_build` (30) and a whole percentage from 0 through
100 for `planets.neutral_activation_percent` (50). Each shot costs its
full firing power in energy units.

Player ships cannot generate energy. Keep that rule fixed across profiles.
Validate `mines.damage_torpedo_equivalents` as a positive multiplier,
`mines.blast_radius_sectors` as a whole number from 1 to 74, and
`mines.cascade_percent` as a whole percentage from 0 to 100. Zero disables
chain reactions without disabling direct detonations. Require a positive
integer for each of `mines.cascade_delay_ticks` and `novas.cascade_delay_ticks`
(both default to 1). Require an integer from 1 to 74 for
`novas.blast_radius_sectors`. Require positive integers for
`starbases.shield_capacity`, `novas.planet_build_damage` and both inclusive
bounds of `novas.starbase_shield_damage`. Reject a minimum above the maximum.

Require whole percentages from 0 through 100 for `shields.absorption_energy_percent`,
`shields.minimum_depletion_factor_percent` and both `shields.nova_loss_percent`
bounds. Reject a minimum above the maximum. Equal bounds give a fixed loss.

Require positive whole sectors for `sensors.maximum_range_sectors` and
`sensors.short_range_sectors`. Short range cannot exceed maximum range.
Short range sets both the SRSCAN default and the passive detection radius.

Under `stargates`, require positive integer `energy_capacity` and
`energy_regeneration_per_tick`. Require a whole energy charge from 1
through capacity for each `transfer_cost` profile (Scout, Fighter, Trainer,
Miner and Flagship). Derive initial energy from capacity.
Require positive integers for `integrity_capacity` and
`integrity_regeneration_per_tick`. Require `minimum_operating_integrity`
from 1 through integrity capacity. For `torpedo_damage`, `mine_damage`
and each of `nova_damage.distance_1` and `nova_damage.distance_2`, require
whole integrity points with 0 ≤ minimum ≤ maximum.

Under `flagship`, require positive integer round counts for
`ready_torpedo_capacity`, `reserve_torpedo_capacity` and
`reserve_mine_capacity`. Require a positive integer duration for
`reserve_reload_ticks`, independent of tube reload timing.

Require positive integers for `mines.manufacturing_energy_per_mine`
(energy units) and both `mines.replenishment_per_dock` limits
(`starbase` and `planet`, in mines).

Require a positive integer for `torpedoes.manufacturing_energy_per_round`
(default 100) for both planets and starbases. Require positive integer
round counts for `starbase`, `planet` and `flagship` under
`torpedoes.replenishment_per_dock`.
Require a positive integer for `torpedoes.sectors_per_tick` (default 2).
Require a positive integer for `torpedoes.burst_interval_ticks` (default 1).
This interval controls launch spacing independently of flight speed.
Require positive integers for `torpedoes.reload.ticks_per_torpedo` and
`torpedoes.reload.damage_per_additional_tick` (tube damage points).
Under `torpedoes.accuracy` and `torpedoes.misfire`, require all percentage
fields to be whole numbers from 0 through 100. Require a boolean
`abort_remaining_burst` and nonnegative integer damage bounds with
`minimum_tube_damage` ≤ `maximum_tube_damage`. Equal bounds give fixed damage.
Under `torpedoes.deflection`, require a boolean `enabled` and whole percentages
from 0 through 100 for `probability_offset_percent` and
`shield_loss_scale_percent`. A zero scale makes successful deflections free.

Validate `phasers` settings as follows. Require positive integers for bank
count, maximum range in sectors, base cooldown ticks and damage points per
additional tick. Require positive whole energy units with minimum ≤ default
≤ maximum and a nonnegative whole surcharge. Require whole percentages
from 0 through 100 for both attenuation bounds and damaged effectiveness.
Reject reversed bounds. Require a positive unshielded multiplier, a boolean
overheating switch, a nonnegative integer roll × energy threshold and a
nonnegative whole BUILD damage limit.

Require a positive integer for `movement.engine_stall_ticks`. Require
`movement.maximum_deviation_percent` to be a whole percentage from 1
through 100 (default 25). It scales the maximum navigation error on a
failed check without changing the probability of failure. Derive
[device reliability](../009-ship-systems/spec.md#subsystem-degradation)
from current damage and the configured inoperative threshold.

Require positive integer damage points for `subsystems.critical_damage` and
`subsystems.critical_hits.threshold`. Under `subsystems.critical_hits`,
require a nonnegative integer point limit for `hull_variance` and whole
percentages from 0 through 100 for `random_offset_percent` and
`device_damage_percent`. Subtract the configured device share from
penetrating damage before applying hull variance.

Require a nonnegative integer for `subsystems.repairs.automatic_per_tick`.
Zero disables only automatic device repairs. Under `subsystems.repairs`,
require positive integers for `default_underway` (points per device),
`default_duration_ticks` and `docked_speed_multiplier`. Derive the default
docked amount from the underway amount and multiplier. Require a positive
integer for `subsystems.life_support.reserve_ticks`.

Require positive integer base durations and a positive team base limit
at least as large as `generation.bases_per_side` in the galaxy layout.
Require nonnegative whole capture and construction energy costs, extra
ticks per BUILD and maximum planet BUILDs. Require booleans for both
capture switches. Disabling the final shot leaves scheduled defenses
unchanged. Disabling BUILD removal preserves the captured fortifications.
Use nonnegative integer base points for `scoring.planet_capture` and each
entry of `scoring.build_points`. Require one entry per fortification level
plus a final entry for conversion. Require integer values for
`scoring.damage_tenths_per_unit` and `scoring.destruction_points` using the
[scoring table](../016-scoring/spec.md#awards-and-penalties). Enemy and
Acheron values must be nonnegative. Friendly, star and planet values must
be nonpositive. Zero disables that adjustment. Require an integer from
0 through 100 for `scoring.trainer_score_percent`, applied only to awards.

Pending settings are design topics. Add their YAML keys when the owning
feature defines their semantics and defaults. Keep spatial layout and
random placement counts in [galaxy.yaml](../../config/galaxy.yaml).

## Acceptance checks

1. With no overrides, reproduce the documented class profiles, ranges,
   command durations, and promotion thresholds.
2. Apply the single-field MOVE override above. Verify other settings and
   sequential command processing remain intact.
3. Reject a zero duration, safe range above maximum, reversed promotion
   thresholds, and an unknown key. Report each failing field.
4. Replay identical inputs with the same version, layout, seed and resolved
   values. Verify identical outcomes. Changing only the MOVE duration
   produces a distinguishable ruleset even with the same seed.
