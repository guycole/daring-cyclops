# Feature Specification: Acheron NPC

**Status** Draft for review. The session option exists. NPC gameplay is pending.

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
No NPC moves while the session waits. Activate a ship and verify that one
Acheron appears without occupying a team slot. Repeat with `--acheron=false`.
No Acheron appears, even when only one player participates.

### 2. Encounter a cloaked opponent (P1)

Place a cloaked Acheron within attack range of a Federation ship. A scan
omits it and phasers cannot lock on. A torpedo crossing its sector can hit.
Repeat with an Empire base as the target. The Acheron attacks either side.
When visible, it follows ordinary detection and targeting rules.

### 3. Destroy the Acheron (P1)

With three players, destroy the Acheron. Advance the configured delay in
simulation ticks. Exactly one replacement appears without the lost device.
It is visible under normal scan rules and cannot enter the Void. Repeat
with four players and verify that no replacement appears. End the game
during a pending replacement and verify that no further spawn occurs.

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
- **FR-003** In an enabled game, spawn the first Acheron on entry to ACTIVE
  when one to three players are present. Select an unoccupied legal
  sector using session randomness. Never spawn in WAITING or ENDED.
- **FR-004** Roam while searching for Federation or Empire ships and bases.
  Attack a suitable target as soon as combat rules allow. The Acheron has
  unlimited energy and photon torpedoes. It MUST avoid stargate travel.
- **FR-005** While cloaked, omit the Acheron from scans and prevent phaser
  locks. Resolve photon torpedo collisions normally. Losing the device
  removes cloaking capability, Void access, and visibility of Void contents.
  Cloaking confers no damage resistance, including against novas.
- **FR-006** Grant the starting Acheron its own device independently of
  planetary distribution. Destroy it permanently with the ship. A replacement
  receives no free device and MUST spawn outside the Void.
- **FR-007** On destruction with one to three players, schedule at most one
  replacement after a positive delay in simulation ticks. Four or more
  players prevent replacement. A fourth arrival leaves a living Acheron
  in play. Recheck eligibility before executing a pending spawn.
- **FR-008** Keep NPC decisions, timers, and random choices local to each
  session. Use deterministic event ordering and seeded tournament randomness.
  Discard pending NPC events on session end.

## Key entities

- **Acheron ship** holds position, combat state, target, device possession,
  and cloak activity. Possession and active concealment are separate states.
- **Replacement event** records the due tick and the destruction that caused
  it. A stale event cannot create a duplicate ship.

## Success criteria

- **SC-001** In concurrent enabled and disabled sessions, only the enabled
  session produces an NPC. Neither session loses team capacity.
- **SC-002** Verify targeting against both teams' ships and bases. Cover
  cloaked and visible scans, phaser locks, and a torpedo collision.
- **SC-003** Test destruction with three and four players, a fourth arrival
  during the delay, repeated delivery of a spawn event, and session end.
  No replacement restores the destroyed device.
- **SC-004** Replay identical tournament inputs twice. Spawn coordinates,
  target choices, attack ticks, and replacement outcomes match.

## Proposed decisions and open questions

Count humans and [automated players](../006-automated-players/spec.md)
equally, including lobby, active, and queued players. A living Acheron may
remain alongside five players per team. Destroy it at that population and
it does not respawn. Two humans and one automated player qualify for a
replacement. Adding another automated player brings the count to four.
This draft proposes cancelling a pending replacement when a fourth player
joins. Whether a later population drop restarts spawning remains open.

Before implementation, settle replacement delay, legal spawn distance,
sensor range, movement speed, target priority, defenses, attack cadence,
and whether firing breaks cloak. The proposed initial spawn timing and
pending replacement policy require review. No NPC control RPC is proposed.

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
