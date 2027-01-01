# Ship movement and navigation

**Status** Requirements draft. Directional gate travel is confirmed. Energy amounts remain open.

Numerical balance values are defaults under the [gameplay balance configuration](../010-gameplay-balance/spec.md).

## Player scenarios

1. From (10, 10), request a relative move of (+4, −3). The absolute
   destination is (14, 7), four sectors away. Test the same move using
   absolute coordinates in an unobstructed fixture.
2. From (10, 11), issue GATE with shields down. The gate at (11, 11)
   lies east of the ship. The ship emerges at
   (38, 11), one sector east of the receiving gate at (37, 11).
3. Approach (11, 11) from the northwest at (10, 12). The
   southeast route has no receiving gate. Stay put and spend no gate energy.
4. Approach (11, 11) from the southwest at (10, 10). The northeast
   route reaches (37, 37) and exits at (38, 38). This tests the distance
   convention explicitly. The gates are 26 grid steps apart but more than
   35 sectors apart by straight-line distance.

## Movement requirements

- **FR-001** Only the server may move an active ship. Use zero-based
  [x, y] coordinates, east and north positive. Reject off-map destinations.
  Absolute and relative commands resolving to the same target must agree.
- **FR-002** Count a diagonal step as one sector. Use the larger absolute
  coordinate difference for warp range. Apply the [ship class ranges](../002-game-session/data-model.md#shiptype).
  Apply the [damaged warp range](#damaged-warp-range) before engagement.
- **FR-003** Proposed IMPULSE range is one adjacent sector in any of eight
  directions. The manual's command section says one and its equipment
  description mentions two. Confirm before implementation.
- **FR-004** For MOVE and IMPULSE, check each sector in travel order,
  including the destination. Stop in the last clear sector before a star,
  planet, base, ship of any allegiance, stargate, or unauthorized Void
  boundary. Do not reroute or inflict collision damage. An Acheron device
  permits Void transit. Entering a black hole destroys the ship regardless
  of equipment. See the [galaxy rules](../004-galaxy-model/spec.md).
- **FR-005** Express travel and recovery times in session ticks. Proposed
  warp energy is proportional to squared distance and doubles with shields
  up. For an accepted MOVE or IMPULSE command, charge the full energy
  cost for the requested distance even if an obstruction shortens the
  trip or prevents all movement. Reject off-map destinations before
  charging energy. Exact energy costs remain open.

## Damaged warp range

- **FR-026** When MOVE reaches the head of the queue, read current warp
  damage D, the configured inoperative threshold C and the class maximum
  M from `movement.warp_range`. Trainers use Fighter ranges. At D ≥ C
  the range is zero. Otherwise the maximum in sectors is
  max(1, floor(M × (C − D) / C)). Multiply before dividing to avoid
  rounding reliability early. Warp damage changes neither IMPULSE nor GATE.
- **FR-027** Reject a request above this limit under FR-018 before any
  engagement roll, delay or energy charge. Within range, apply FR-022
  using the unrounded engine reliability. A successful engagement risks
  overdrive damage only when the requested distance exceeds the class's
  unchanged `safe` range. Repairs affect subsequent commands.

## Stargate operation

The MegaWars manual's GATE section (lines 994–1019) describes a command
without destination arguments. Its examples B to C, D to E, and F to G
suggest the ship travels through the gate and exits on the far side.
The diagram does not fully specify routing or scale.

- **FR-006** Require adjacency, lowered shields, positive ship energy
  and enough energy at each gate for the ship class. Maximum range is 35
  sectors. The Acheron NPC avoids gate travel.
- **FR-007** Route using the vector from ship to entrance. In
  that exact direction select the nearest gate within 35 grid steps,
  including diagonals. Add the same unit vector to the receiving gate
  coordinates to obtain the exit. Resolve the route before testing access.
- **FR-008** For either gate inside the Void require discovery and a device
  on the ship. Enforce Void access at the exit as well. Avoid revealing
  hidden gates in failure messages.
- **FR-009** When GATE reaches the head of the queue, validate the ship,
  both gates and the exit together before charging or starting transit.
  Charge both gates together by ship class. On rejection leave the ship
  and gate energy unchanged. Treat an occupied or off-map exit as blocked.
  A mine alone does not block the exit. Resolve it upon arrival.
  Confirm whether a black hole at the exit permits a lethal arrival.
- **FR-010** Every successful transfer consumes energy at both the sending
  and receiving gates according to ship class. Each gate must independently
  cover its charge. A surplus at one cannot cover a deficit at the other.
  The [galaxy generator](../004-galaxy-model/spec.md) keeps stars and
  planets out of all eight approach and exit sectors.
- **FR-011** Any positive ship energy satisfies the ship energy check.
  At zero, reject GATE regardless of shield energy or gate surpluses.
  Transit leaves that reserve unchanged. The ship arrives
  with shields down. Lowering shields is free. Raising them afterward
  costs 100 units of ship energy and requires a separate command.
- **FR-012** Each gate regenerates energy independently in simulation ticks
  up to its capacity. Proposed readiness is class-specific. While either
  endpoint is recharging below the required energy for the requested ship,
  refuse the transfer. Once both endpoints can pay, allow a new attempt
  subject to normal checks. Refused requests never queue an automatic jump.
- **FR-013** Report regeneration as a typed refusal reason when the player
  may see both gates. Include ticks until sufficient energy when predictable.
  Do not reveal an undiscovered gate through its energy or recovery time.

- **FR-021** A gate disabled by nova damage cannot send or receive ships,
  even with sufficient energy. Regenerate damage in simulation ticks.
  Once recovered, apply the normal transfer checks. A refused transfer
  costs no energy and does not automatically retry.

## Transit and command sequencing

- **FR-014** Apply [simulation FR-013](../003-simulation-engine/spec.md)
  to MOVE, IMPULSE, and GATE. A following SCAN waits through the movement
  command's full duration and reads from the ship's actual final position.
  The server must not calculate the scan early and delay only its delivery.
- **FR-015** MOVE, IMPULSE, and GATE take two simulation ticks per accepted
  command, independent of distance. Apply the final position at completion.
  An obstruction consumes the full duration even if no progress is possible.
  Engine damage reduces available range without extending the duration.
- **FR-016** Ships in MOVE transit are immune to nova damage.
  When MOVE or GATE begins, the ship leaves normal space. Weapons
  cannot hit it until it returns to normal space upon arrival.
  A MOVE crossing a mined sector in warp neither triggers nor collects the
  mine. The mine does not block passage. Other path obstructions, Void
  restrictions, and black holes still apply under FR-004. When the ship
  returns to normal space, resolve any [mine at its actual arrival sector](../011-combat-weapons/spec.md#photon-mines)
  before executing the next queued command. Miners are always immune
  to mines and automatically disarm them on contact in normal space.
- **FR-017** During IMPULSE the ship remains in normal space at its origin
  and can be hit there until completion. If destroyed, cancel its pending
  arrival so the ship cannot reappear at its destination.
- **FR-018** Resolve relative destinations and validate movement only when
  the command reaches the head of the queue. If invalid, immediately
  return the prompt or a typed client error without
  spending energy, consuming ticks, or entering transit. The next queued
  command may start in the same tick. A valid but obstructed route follows
  FR-004 and FR-015.
- **FR-022** After validation and before entering transit, check
  [engine reliability](../009-ship-systems/spec.md#subsystem-degradation).
  A failed engagement holds the queue for `movement.engine_stall_ticks`
  (default one). Remain vulnerable at the origin, spend no propulsion
  energy and end the command without retrying. GATE skips this check.

- **FR-023** If a computer navigation error alters a MOVE or IMPULSE
  course, resolve FR-004 along the actual path. Never reject, reroll or
  redirect a course because of a black hole or mine. Entering a black
  hole destroys the ship. Resolve [mine contact](../011-combat-weapons/spec.md#photon-mines)
  at the actual landing sector, preserving warp transit and Miner immunity.

- **FR-024** After engine engagement, check computer reliability once
  for MOVE or IMPULSE. On success use the requested course. On failure
  the maximum deviation in sectors is ceil(L × min(D / C, 1) × P / 100).
  L is requested distance under FR-002, D is current computer damage,
  C is the configured inoperative threshold and P is
  `movement.maximum_deviation_percent` (initial playtest value 25).
  A critical computer always fails navigation but does not disable engines.
  GATE destinations are unaffected.
- **FR-025** For playtesting, choose uniformly among other on-map sectors
  exactly L from the origin and at most the maximum deviation from the
  requested destination. Use FR-002 for both distances. Enumerate by x
  then y and use the session generator. Include occupied and hazardous
  sectors. Trace the altered course under FR-004 and FR-023. Keep the
  original energy cost and duration. Do not reroll as repairs occur.

## Tractor beam rescue

- **FR-019** A friendly ship can establish a tractor beam on an adjacent
  teammate with both ships' shields down. The towed ship can have zero
  energy. Check the towing ship's tractor beam reliability before attaching.
  On a successful lock the towed ship follows the towing ship during MOVE or IMPULSE without
  spending its own energy. Raising shields on either ship breaks the tow.
- **FR-020** Charge the towing ship three times the normal shields-down
  movement cost for the requested distance. Apply the ordinary movement
  duration. See [disabled ship recovery](../009-ship-systems/spec.md#dead-in-space-and-rescue).

## Acceptance checks

- Tow a disabled teammate one sector by IMPULSE. Verify only the towing
  ship pays the triple cost and both move upon completion. Repeat with
  either ship's shields raised and verify the beam cannot be established.

- At tick 10 from (72, 10), queue two relative moves of (+2, 0) followed
  by SCAN. On a clear path, the first move finishes at (74, 10) at tick 12.
  Only then resolve the second destination as (76, 10) and reject it.
  SCAN runs at tick 12 from (74, 10). No error appears at ticks 10 or 11.

- Submit MOVE followed immediately by SCAN
  at tick 10. No scan executes before movement completes at tick 12.
  Verify that a target entering sensor range during the wait is visible.
  Repeat with an obstruction and check that the scan originates from
  the last clear sector. Another player's commands can run during the wait.
- Start MOVE at tick 10. Weapon fire after departure and at tick 11 cannot
  hit the ship. After arrival at tick 12, normal hit rules resume. Repeat
  with IMPULSE and verify a lethal hit at the origin cancels arrival.
- At 150 warp damage, verify maximum ranges of 8 for Scouts, 4 for
  Fighters and Trainers, and 3 for Miners and Flagships. A Fighter's
  five-sector request fails immediately. Four sectors still require
  a successful engagement roll at 50% reliability.
- At 25 damage, a Fighter can attempt seven sectors with overdrive risk.
  Six sectors incur no overdrive risk and eight are rejected. At 299
  damage permit a one-sector attempt. At 300 reject even one sector.
- From 300 Fighter warp damage, let automatic repairs run without further
  damage. At ticks 1, 5 and 10 verify ranges of 1, 4 and 8 respectively.
- Compare short and maximum-range moves. Both finish two ticks after
  starting. With successful engagement of damaged engines, a destination within reduced range
  still takes two ticks. A request beyond that range returns immediately
  and a queued SCAN observes the unchanged position in the same tick.

- At tick 10 queue a valid MOVE then SCAN with 150 warp damage and an
  engagement draw of 0.50. Verify the ship remains targetable, spends no
  energy and scans from the origin at tick 11. Repeat with IMPULSE and
  damaged impulse engines. At 300 damage reject immediately at tick 10.
- Request MOVE from (10, 10) to (16, 10). With a star at (14, 10), stop
  at (13, 10). Move the star to (11, 10) and verify the ship stays at
  (10, 10). Both attempts cost the same as a clear six-sector trip under
  identical ship conditions.
- Repeat with an occupied destination and verify the ship stops adjacent
  without damaging either ship. A blocked one-step IMPULSE still costs
  one step. A request outside the galaxy costs nothing.

- Request an eight-sector MOVE from (10, 10) to (18, 10). With defaults,
  a healthy computer keeps the course. At 150 damage, force navigation
  failure and verify the only alternate targets are (18, 9) and (18, 11).
  At 300 or more, include (18, 8) and (18, 12). At 150 damage a failed
  one-sector IMPULSE can deviate one sector but still travels one step
  on a clear path. Replay with the same seed to verify identical outcomes.
- Issue a valid MOVE toward an empty sector. Force a navigation error
  that lands the ship in a black hole. Verify destruction even with an
  Acheron device. Repeat with an armed mine instead. Verify a Fighter
  triggers it before the next command and a Miner disarms it. A mine
  crossed only in warp stays armed. Repeat the landing checks with IMPULSE.
- With an otherwise valid route, set ship energy to zero with full
  shield reserves and fully charged gates. Reject GATE
  immediately without transit, immunity, energy changes or automatic retry.
  With one ship energy unit, verify rejection when either gate is one
  unit short. With both gates exactly funded, verify transit succeeds,
  both gates pay and the ship retains its one unit.
- Start GATE at tick 10 with SCAN queued. Weapons cannot hit the ship
  after departure or during tick 11. At tick 12 the ship emerges with
  shields down, weapon immunity ends, and SCAN runs from the exit sector.
  A rejected GATE never grants immunity.
- Test all eight approach directions, a gate exactly 35 steps away, a gate
  36 steps away, and a nearer gate on the same line.
- Repeat with raised shields, either endpoint depleted, a blocked exit,
  and each discovery/device combination. Check both gate balances.
- For each ship class, test a transfer with exactly the required energy
  at each gate. Both balances should reach zero. Repeat with either gate
  one unit short and verify no movement or charge.
- With a test charge of 10 units, start one gate at 6 and regenerate 2 per
  tick. Keep the other gate full. Reject attempts at ticks 0 and 1 without
  spending energy. At tick 2 verify the ship has stayed put, then retry
  successfully. Repeat with the endpoints reversed. Check that shields
  remain down and only raising them costs the ship 100 units.
- Use identical rules for humans and automated players. Return typed
  outcomes without exposing private state. Verify two simultaneous arrivals
  cannot occupy the same sector.
- Verify no movement changes another session's terrain, energy or clock.

## Remaining decisions

Define gate starting energy, capacity,
regeneration rate and per-class gate charges.
Confirm whether partial recharge can serve a lighter ship or the gate must
fully recharge before any transfer. Resolve blocked exit behavior, including
an exit occupied during transit, spawn safety, trajectory rounding and computed
targets. Decide when to check moving obstacles
and how to resolve an occupied origin when a blocked warp returns there.
No wire changes or gameplay implementation are included in this draft.
