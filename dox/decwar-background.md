# DECWAR background for Daring Cyclops

These are research notes, not requirements. Cyclops specifications govern
gameplay. References below use filenames relative to the local DECWAR source
directory. DECWAR.DOC identifies version 2.3 (November 1981). The changes
file identifies later edits, including changes to setup and command handling.
Treat the source as evidence of this particular distribution.

## What the source does

| Area | Observation | Reference |
| --- | --- | --- |
| Population | A 75 × 75 grid supports ten players. The target search divides their ship records into two teams of five. | PARAM.FOR 25–31, DIST.FOR 33 onward |
| Initial galaxy | Setup places ten bases per side, 60 neutral planets, 100–350 stars in increments of five, and optionally 10–50 black holes. Placement includes proximity checks. | SETUP.FOR 281–328, PLACE.FOR 21–53 |
| Action timing | Some commands impose a delay to compensate for different terminal speeds. The command loop processes hit and message queues and waits out the preceding command's delay. Weapon recovery also depends on damage. | DECWAR.DOC 513–542, GETCMD.FOR 21–47 |
| Movement and weapons | Ships, torpedoes, and the hostile NPC share a path check. Near sector boundaries it can examine two candidate sectors. It reports the last clear position and the blocking object separately. | CHECK.FOR 21–89, CHKPNT.FOR 21–37 |
| Black holes | Torpedoes stop at a black hole. Displacement into a black hole has a separate ship damage path. | TORP.FOR 141–148, JUMP.FOR 49, ROMTOR.FOR 65 |
| Planet capture | Capture requires adjacency. Fortifications increase the delay and energy cost. Ownership changes and fortifications reset before the planet fires a defensive shot. | CAPTUR.FOR 40–80 |
| Construction | Building requires an adjacent friendly planet. The fifth build converts it into a base if the team has room. | BUILD.FOR 21–79 |
| Hostile NPC | The NPC searches for a nearby attackable ship or base, closes the distance, and fires. Its movement cadence depends on player count. | ROMDRV.FOR 21–53, DIST.FOR 21 onward |
| Victory | The manual describes conquering the opposition. The ordinary end check tests for no planets remaining and at least one side out of bases. It does not count surviving ships there. | DECWAR.DOC 9–13, ENDGAM.FOR 35–47 |

## Questions worth carrying into Cyclops

- **Action timing.** Decide separately when a command changes the world and
  when the actor can act again. For example, if a ship is destroyed during
  capture, has the planet changed hands? Express both times in simulation
  ticks and apply them equally to human and automated players.
- **Trajectory.** Define what happens when a shot passes exactly between two
  sectors. Test horizontal, vertical, diagonal, reverse, and edge paths.
  Share geometry where practical while preserving Cyclops rules for each
  moving object. An ordinary ship cannot enter the Void, a torpedo can,
  and a black hole destroys either.
- **Discovery.** Decide the order of capture, device acquisition, and any
  defensive fire. The order determines whether a ship destroyed during
  capture permanently removes a device from the game.
- **Victory.** Decide whether holding a base or planet can keep an otherwise
  eliminated team in play before adding territorial victory conditions.
  The current session rules already account for eligible respawns.

## Cyclops references

[Sessions](../specs/002-game-session/spec.md) ·
[Simulation](../specs/003-simulation-engine/spec.md) ·
[Galaxy](../specs/004-galaxy-model/spec.md) ·
[Acheron](../specs/005-acheron-npc/spec.md) ·
[Automated players](../specs/006-automated-players/spec.md)
