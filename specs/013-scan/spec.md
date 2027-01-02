# Local sensor scans

**Status** Requirements draft. Scans use x-then-y arguments and a dedicated sensor subsystem.

## Player scenario

After moving, a captain queues SCAN WARNING to find nearby ships and
dangerous approaches to enemy installations. The CLI, an automated player
and the separate MCP server must receive the same observations for the
same player at the same simulation tick.

## Commands and timing

- **FR-001** Support SCAN (SC) and SRSCAN (SR) for an active ship.
  Both remain available at zero ship energy while sensors are operational.
  Apply the same sensor range and visibility rules as for a powered ship.
  Execute in [command order](../003-simulation-engine/spec.md#functional-requirements)
  using a single snapshot at the head of the queue. Use the ship's actual
  position after earlier commands finish. Scanning costs no energy or
  ticks. Repeating a scan does not advance the simulation.
- **FR-002** SCAN defaults to ten sectors in each direction. SRSCAN
  defaults to seven. Both accept an explicit radius up to ten. Clamp
  larger values. Clip at the map edges without shifting or wrapping.
- **FR-003** SCAN and SRSCAN take horizontal (x) first and vertical (y)
  second for rectangular radii and signed CORNER offsets. One radius applies to both axes. UP, DOWN,
  LEFT and RIGHT retain the specified half including the ship's row or
  column. CORNER requires two offsets and includes both endpoints.
  Clamp each magnitude separately. Reject negative radii outside CORNER.
  Accept U, D, L, R, C and trailing W for WARNING.

Use a test layout without the standard gate at (37, 37). Place the ship
there for these examples. Bounds are inclusive.

| Command | x | y | Columns × rows |
| --- | --- | --- | --- |
| SC | 27–47 | 27–47 | 21 × 21 |
| SR | 30–44 | 30–44 | 15 × 15 |
| SC 4 | 33–41 | 33–41 | 9 × 9 |
| SC 8 2 | 29–45 | 35–39 | 17 × 5 |
| SR 2 8 | 35–39 | 29–45 | 5 × 17 |
| SC U 7 4 | 30–44 | 37–41 | 15 × 5 |
| SC C -5 -2 | 32–37 | 35–37 | 6 × 3 |

## Display and visibility

- **FR-004** Label axes with zero-based coordinates. Display north at
  the top and east to the right. SET SCAN LONG (default) uses two
  characters per cell, padding single symbols with a space. SET SCAN
  SHORT uses one. Terminal width must not change the server's result.
  Format and sensor range are independent.

| Visible object | Long | Short |
| --- | --- | --- |
| Federation ship | L, N, R, S, V | Same |
| Empire ship | D, G, H, T, W | Same |
| Uncloaked Acheron | A | A |
| Friendly / enemy starbase | `$$` / `//` | `$` / `/` |
| Friendly / enemy planet | `++` / `--` | `+` / `-` |
| Neutral planet | `@` | `@` |
| Star | `*` | `*` |
| Visible stargate | X | X |
| In-flight photon torpedo | ↑ ↗ → ↘ ↓ ↙ ← ↖ | Same |
| Photon mine | `#` | `#` |
| Empty sector | `.` | `.` |
| Threatened empty sector with WARNING | `!` | `!` |
| Black hole or unrevealed Void | Spaces | Space |

- **FR-005** Use the [ship registry](../002-game-session/data-model.md)
  and the viewer's allegiance. Apply [galaxy visibility](../004-galaxy-model/spec.md)
  before rendering or serializing observations. Omit cloaked contacts and
  ships outside normal space without revealing their presence through
  gaps, counts or warnings. Never expose unclaimed planetary devices.
  An equipped ship still needs to discover a hidden Void gate.
  The separate [Acheron spawn warning](../005-acheron-npc/spec.md#spawn-placement-and-warning)
  never changes scan output.
- **FR-006** WARNING marks only visibly empty cells in the configured
  firing range of a visible enemy planet or starbase. For both SCAN
  and SRSCAN, consider all currently visible sources within effective range,
  including diagonals and sources outside the requested window. Clip
  warnings to the requested bounds. Prior team knowledge alone cannot
  generate warnings for hidden or out-of-range installations.
  With defaults, use two sectors for planets and four for bases. Exclude
  neutral and friendly installations. Indicate potential range regardless
  of current energy or cooldown. Never overwrite an object or blank cell.
- **FR-007** Return a player-scoped typed result containing the observation
  tick, origin, inclusive bounds, sector coordinates, permitted contact
  types and warning flags. Share no hidden object identity or metadata.
  Keep CLI symbols out of client decision logic. Apply the same visibility
  to errors and retries under the [automated player rules](../006-automated-players/spec.md).
  A repeated command observes the state at its own execution time.

## Torpedoes in flight

- **FR-010** SCAN and SRSCAN show each visible [in-flight torpedo](../011-combat-weapons/spec.md#photon-torpedoes)
  inside the requested window at its current sector when the scan executes.
  Use the nearest of eight compass headings to its actual trajectory,
  including launch deviation. East is → and north is ↑. Display the arrow
  with or without WARNING. It takes precedence over an empty-sector warning.
  Remove the contact when flight ends.
- **FR-011** Return a typed torpedo contact with coordinates and heading
  for each visible round. Apply FR-005 before serialization. Do not infer
  or reveal the launcher, intended target, remaining range or expected
  impact tick. Torpedoes are transient contacts outside the team LIST.
- **FR-012** A scan is a snapshot. It never interrupts an active command,
  refreshes automatically or grants a reaction turn. A round may launch
  and detonate entirely while a scan waits behind another command.

## Sensor damage and passive warnings

- **FR-013** Use [device reliability](../009-ship-systems/spec.md#subsystem-degradation)
  for sensors and computer separately. For playtesting, cap both manual
  scans at floor(maximum range × sensor reliability), with a minimum of
  one sector while operational. Clip each requested axis to this limit.
  At critical sensor damage reject scans without updating intelligence.
  Computer failure alone does not prevent manual scans.
- **FR-014** Every simulation tick, check each visible in-flight torpedo
  within short range (seven sectors including diagonals) before its next
  advance. Use its actual heading to assess whether its projected path
  crosses the observing ship's current sector. Ignore ships outside normal
  space. Do not inspect hidden obstructions to predict a hit. This passive
  check requires no command, energy or radio link.
- **FR-015** For an approaching threat, check sensor detection followed by
  computer assessment using independent reliability rolls. Both must
  succeed. Either inoperative device suppresses automated warnings.
  Retry a missed detection on later eligible ticks. Use the session
  generator in deterministic event order. Issue at most one warning
  per torpedo per threatened ship.
- **FR-016** Deliver the warning privately to the threatened player, even
  during a long command. Include the observation tick, compass bearing
  from ship to torpedo and current range in sectors. Keep FR-011's
  disclosure limits. Never pause, cancel or reorder commands. A warning
  may arrive too late to evade. This is independent of the WARNING map
  overlay and does not refresh the scan or update team intelligence.

## Mine detection

- **FR-017** All ship classes detect photon mines equally, regardless of
  who deployed them. Show every visible mine inside the requested SCAN
  or SRSCAN window as `#` and a typed mine contact. Apply the same sensor
  damage and Void visibility rules to every class. Miners retain their
  [immunity and recovery abilities](../011-combat-weapons/spec.md#photon-mines)
  without a detection bonus.

## Shared team intelligence

- **FR-008** Every successful SCAN or SRSCAN updates the acting team's
  knowledge of visible planets and enemy starbases within the ship’s
  effective sensor range (normally ten sectors) at execution time. Include diagonals and clip at map edges.
  Use the same snapshot as the scan. Radius, direction, CORNER, WARNING
  and display format affect the returned view only. Do not expand the
  CLI or typed scan bounds. Invalid requests reveal nothing.
- **FR-009** Retain discovered locations for subsequent team LIST queries
  in the same game. Apply visibility restrictions both when recording
  observations and when serving each recipient. A teammate without an
  Acheron device cannot learn Void locations from another ship's scan.
  Scope discoveries to the session and team for all clients. Use
  [current ownership and BUILD counts](../014-team-intelligence/spec.md#known-planets)
  when listing known planets.

## Acceptance checks

1. Verify all rows in the bounds table. At (0, 0), SC 13 produces 11
   columns and 11 rows. SR 10 and SC have identical bounds. SC C -5
   returns a typed syntax error without advancing time.
2. Queue MOVE then SC. Block the move early and verify the scan uses
   the final position at completion, including contacts that entered
   range while the ship traveled.
3. Place an enemy starbase at (40, 40). With W, an empty (36, 36)
   shows ! and (35, 35) shows a dot. A mine at (36, 36) retains its
   symbol. Remove W and verify unchanged contacts and bounds.
4. Compare long and short displays with the typed result. Swap team
   perspectives and verify friendly and enemy symbols reverse. Repeat
   with a cloaked Acheron and a hidden Void base. Neither the contacts
   nor a warning footprint may reveal them to an unauthorized observer.
5. Compare identical requests in separate sessions and verify independent
   results. A player cannot select another ship as the scan origin.
6. From (37, 37) in the test layout, run SC 2 with a neutral planet at
   (47, 47), an enemy base at (28, 37) and an unknown planet at (48, 37).
   The scan stays 5 × 5. A distant teammate's LIST gains the first two
   locations only. Repeat from fresh sessions with SR and SC RIGHT 2.
   Verify the same discoveries, including the base west of the ship.
7. Repeat with the base inside the Void. An unequipped scanner cannot
   discover it. An equipped scanner can, but an unequipped teammate's
   LIST must still omit it. Verify no discovery crosses teams or sessions.
8. From (37, 37), run SR W with an enemy base at (47, 37). Verify the
   15 × 15 scan omits the base but marks empty (43, 37) and (44, 37)
   with ! and matching typed flags. Move the base to (48, 37). Even
   though it can fire on (44, 37), no warning appears. Repeat at (47, 37)
   with the base hidden in the Void and verify no warning appears.
9. From (37, 37), run SC RIGHT 2 W with a visible enemy planet at (36, 37).
   Verify empty (38, 37) is marked and (39, 37) is clear. The planet
   stays outside the returned bounds.
10. At tick 20 launch a straight eastbound torpedo from (10, 10) toward
    a ship at (18, 10) with at least eight sectors of range. At two
    sectors per tick, a scan released from the queue at tick 23 sees →
    at (16, 10). Verify contact at tick 24 if the target stays. IMPULSE
    begun at tick 23 leaves it exposed until tick 25. Repeat with a
    successful MOVE starting at tick 23 and verify warp immunity.
11. Delay the scan until tick 25 with the stationary target surviving
    impact. Verify no stale arrow. Check all eight headings in both CLI
    formats and the typed result. A torpedo hidden inside the Void must
    leave no marker for an unequipped observer.

12. With automatic repairs disabled, apply 150 sensor damage. Verify SC
    and SR both reach five sectors and an unseen planet six sectors away
    stays out of team intelligence. At 300 damage neither scan works.
    Repair sensors fully and disable the computer. Both scans work again
    but no automatic torpedo warning occurs.
13. During a queued reload, place a visible eastbound torpedo six sectors
    west on a collision course. With healthy devices, verify one private
    west-bearing warning at range six, unchanged energy and the original
    reload deadline. No teammate receives it. Repeat with a hidden Void
    round, an outbound round and a parallel course missing by one sector.
    None produces a warning.
14. With sensor and computer reliability each at 50%, force detection
    success and assessment failure. On the next eligible tick force both
    to succeed. Verify one warning with the updated range and no repeat.
    Compare CLI and automated recipients under identical inputs.

15. Repeat SC and SR from the same position with a Scout, Fighter,
    Trainer, Miner and Flagship. With equal sensor health and Void access,
    verify identical friendly and enemy mine contacts. At 150 sensor
    damage a mine six sectors away disappears for all five profiles.

16. With zero ship and shield energy, run SC and SR. Verify the same
    bounds and contacts as a powered ship in the same conditions. Both
    reserves remain at zero and the ship stays disabled. With sensors
    inoperative, verify both commands fail until sensors are repaired.

## Sources

MegaWars §§7.24–7.27, DROP and GATE supply the command formats and
symbols. DECWAR.DOC and SCAN.FOR agree on the default ranges. DECWAR
uses vertical then horizontal arguments, limits default display width
by terminal size and records planets and enemy bases for the team
throughout maximum range even on a smaller scan. Cyclops uses
x first to match movement and galaxy coordinates.

## Runtime coverage

The additive v1 [Scan RPC](../002-game-session/contracts/session.proto)
accepts the session and acting player. The server resolves the origin.
A successful result contains every cell in north-to-south row order,
including blanks. Each retry is a new queued observation. A client timeout
can leave the original scan queued. Existing clients require no migration.
Clients using Scan against an older server receive UNIMPLEMENTED.

The CLI chooses LONG by default and SHORT with `-short` per invocation.
Team discoveries stay in session memory pending LIST. Torpedo observations use live flight state. Mine detection reads the deployed mine map. Acheron contacts come from the live NPC when it is visible. The
combat feed carries private incoming warnings during long commands.
