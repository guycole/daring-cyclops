# Planet capture and construction

**Status** Implemented for player ships. Defaults come from the [shared balance
configuration](../../config/cyclops.example.yaml).

## Command processing

- **FR-001** Resolve absolute or relative [x, y] coordinates when CAPTURE
  or BUILD reaches the head of the player's queue. Require an adjacent
  planet, including diagonals. Both commands require the acting ship to
  [decloak first](../009-ship-systems/spec.md#acheron-cloaking).
  Apply the same rules in the Void, subject
  to [galaxy access and discovery](../004-galaxy-model/spec.md#functional-requirements).
  Reject invalid targets immediately without spending energy or time.
- **FR-002** Keep the acting ship vulnerable and later commands queued
  through completion. Use [session event order](../003-simulation-engine/spec.md#functional-requirements)
  for coincident actions. Recheck ship survival, adjacency, target identity
  and eligibility before committing. A destroyed ship cannot finish its
  action. Failed actions grant no points, ownership or device.

## CAPTURE

- **FR-003** Allow neutral and enemy planets only. Shields may stay up.
  For B existing BUILDs, use 5 + B ticks and charge 50 × B ship energy.
  There is no random surrender check. Existing defenses remain active
  throughout the attempt, including the normal 50% neutral activation
  roll per cycle. Regular shots can destroy the attacker before completion.
- **FR-004** At successful completion, preserve the former allegiance and
  fortification strength for one final shot. Change ownership, remove all
  BUILDs and retain the planet's remaining energy. Award the capturing
  player 100 base points and resolve the one-time Acheron device discovery
  under [galaxy FR-010](../004-galaxy-model/spec.md). An equipped
  captor leaves any hidden device unclaimed and receives no notice.
  The new owner can use the planet for docking.
- **FR-005** Resolve one final defensive phaser shot against the capturing
  ship as part of completion, before releasing its command queue. This is
  an exception to the new friendly relationship. It is separate from
  scheduled defense cycles, including for neutral planets. Skip the
  neutral activation roll. Use pre-capture power and charge the planet
  only if it can afford a full shot. Apply normal [defensive fire and
  announcement rules](../009-ship-systems/spec.md#planet-and-starbase-defenses)
  using the former allegiance and BUILD count for that shot.
- **FR-006** If the final shot destroys the ship, its team keeps the
  planet and the player keeps the award. Destroy the device
  aboard the ship for the rest of the game under galaxy FR-014. Any
  unclaimed device on the planet remains hidden. Subsequent
  defensive cycles use the new ownership and zero BUILDs.

## BUILD

- **FR-007** Any adjacent teammate can BUILD on a friendly planet.
  Each successful command takes five ticks and costs zero ship energy.
  Apply one level at completion. Levels one through four strengthen the
  planet under ship systems FR-054. Award the builder 50, 100, 150 and
  200 base points respectively for the level completed.
- **FR-008** The fifth BUILD replaces the planet with a friendly starbase
  in a vacant team slot. Require fewer than ten operational bases at
  validation and completion. At the limit reject conversion, leaving the
  planet at four BUILDs. No conversion occurs automatically when a slot
  opens. A new BUILD is required.
- **FR-009** Convert atomically at the same coordinates with full starbase
  shields. Preserve location knowledge and Void membership. Remove the
  planet from the planetary registry and award the completing builder
  500 base points. Apply [scoring modifiers](../016-scoring/spec.md#attribution-and-totals) to all awards.
- **FR-010** At conversion, carry the planet's remaining operational energy
  into the starbase, capped at its configured capacity. Conversion adds
  no operating energy. Full shields are independent of that balance.
  Immediately apply [starbase defenses](../009-ship-systems/spec.md#planet-and-starbase-defenses)
  and use the starbase rate for subsequent regeneration ticks.

## Acceptance checks

1. Start CAPTURE at tick zero against a three-BUILD enemy planet.
   Verify eight ticks and 150 ship energy. With ample energy and one
   target, schedule regular defenses at ticks three and seven. Verify
   140-power shots at ticks three, seven and completion at eight, three
   announcements and a total debit of 420. Preserve intervening regeneration.
   Repeat with a regular cycle due at completion. If capture resolves
   first, the regular cycle must respect the new allegiance. If defense
   resolves first, it can fire before the final shot.
2. Destroy the attacker during the regular cycle. Verify no capture,
   final shot, points or discovery. Instead destroy it with the final
   shot and verify ownership changes, BUILDs reset, points remain
   and a newly claimed device cannot reappear. Verify only the captor
   receives the discovery notice, even when the final shot destroys the
   ship. Check that teammates and opponents see no discovery in LIST,
   combat announcements or typed events. Repeat with an automated captor.
3. Capture a neutral planet in five ticks for zero capture energy.
   Force an inactive regular cycle. At completion, 49 planet energy
   permits no shot or report. With 50, fire once and leave zero energy.
4. Alternate builders across four levels. At ten bases reject a fifth
   BUILD. After a base is lost, complete a new BUILD and verify the team
   returns to ten bases with 1,000 total unmodified construction points.
   Race two conversions for the last slot. Only one may succeed.

5. Convert a four-BUILD planet with 150 energy at completion. Verify
   150 energy, 1,000 shield points and a 10,000 energy capacity. Verify
   the new base cannot fire until it can pay 200 energy. One regeneration
   tick brings the balance to 200. At a defense check with that balance,
   verify it can engage a hostile ship four sectors away and exhaust
   its operating reserve without losing shields.
6. Convert a full 5,000-energy planet. With no spending, verify the base
   reaches 10,000 energy after 100 regeneration ticks.

## Evidence and open decisions

MegaWars §§7.2–7.3 and DECWAR BUILD.FOR and CAPTUR.FOR inform these
rules. Cyclops debits energy when an action starts. Capture duration and
price use the starting BUILD count. The final shot uses the fortification
level at completion. If the planet is destroyed, converted or changes
ownership during the attempt, the action cannot commit. The initial debit
still applies.

PlanetAction is additive to v1. Existing clients need no migration.
Older servers return UNIMPLEMENTED. Retrying after a timeout with the
same request ID returns the original outcome within the existing history,
including private discovery if applicable.

Recurring installation defense cycles and action completions share
simulation event order. Defensive shots spend installation energy and use
normal distance attenuation, then apply shield, hull and subsystem damage.
Defense targeting covers player ships and the Acheron when visible and
within range.
