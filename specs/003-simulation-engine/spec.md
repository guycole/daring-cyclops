# Feature Specification: Simulation Engine

**Feature** `003-simulation-engine`
**Status** Draft for maintainer review

Give each game a server-controlled clock and a predictable order for scheduled
events. The first gameplay use is returning destroyed players to the lobby.
This draft fills the timing gaps in [Game Session Lifecycle](../002-game-session/spec.md)
under [constitution sections 4 and 9](../../.specify/memory/constitution.md).
Timing and ordering decisions require explicit maintainer approval before implementation.

Numerical balance values are defaults under the [gameplay balance configuration](../010-gameplay-balance/spec.md).

## User Scenarios & Testing

### User Story 1 – Observe game time (P1)

As a player, I can use TIME to see how far my game has progressed.

**Independent test** Drive two sessions with controlled pacing signals.

1. Create A and B. Both show stardate 0.00 regardless of time spent waiting.
2. Activate the first ship in A. Its clock starts at 0.00. After three ticks,
   TIME from another lobby player and session status both report stardate 3.
   B still reports 0.
3. Activate another ship in A. The next tick reports 4, with no reset or
   second clock. End A and deliver another signal. Its final stardate stays 4.

### User Story 2 – Return to the lobby after destruction (P1)

As a destroyed player, I can see how many ticks remain and return to my
original side without reconnecting or polling to trigger the transition.

**Independent test** In an active game with the default wait, destroy a ship
at stardate 40 and leave the game running.

| Stardate | Ticks remaining | Expected state |
| --- | ---: | --- |
| 40 | 120 | In queue, lobby and activation blocked |
| 159 | 1 | Still blocked, including after reconnect |
| 160 | 0 | Out of queue, in prior side's lobby |
| 161 | 0 | Still in lobby unless the player used ACTIVATE |

Repeat with a one-tick wait and no intervening reads. The player returns on
the next tick even if no ships are currently active and the game has not ended.

### User Story 3 – Resolve simultaneous events fairly (P2)

As a tournament player, I expect the same recorded actions and seed to
produce the same results regardless of server speed.

**Independent test** At tick 4 schedule A for 7, B for 6, and C for 7 in that
order. B schedules D for 7 during execution. The trace must be B at 6, then
A, C, D at 7. Repeat with different pacing and an unrelated game running.

### User Story 4 – Configure game speed (P1)

As a server operator, I can edit one [YAML file](../../config/cyclops.example.yaml)
to set server and simulation defaults for all sessions.

**Independent test** Set `simulation.tick_interval` to `250ms` and
`simulation.respawn_wait_ticks` to 8. Start the proposed server with
`cyclopsd -config config/cyclops.yaml` using the edited copy. Under ideal
pacing, a player killed at tick 10 returns at tick 18 after two seconds.
A second session with an explicit four-tick wait returns its player after
four ticks. Neither session changes the other's settings.

### Edge cases

- With ten players, an eleventh simultaneous queue entry is unreachable in play.
  For a synthetic overflow test, release the oldest queued player immediately
  under the [session overflow rule](../002-game-session/data-model.md). Notify
  the affected player and invalidate the old event. If that player activates
  and dies again, the original deadline cannot release them a second time.
- Apply [session FR-020 and FR-025](../002-game-session/spec.md) even in
  solo games. An unstaffed side with holdings survives. A queued player
  without a friendly planet or base cannot prevent defeat. An explicit
  end prevents later respawns.
- A status request racing a tick sees either the complete prior state or the
  complete new state. It cannot see a queued player with an expired countdown.

## Requirements

### Functional requirements

- **FR-001** Each session MUST own an independent whole-number tick count,
  event order, and pending events. One tick advances the stardate by one.
  Preserve existing protobuf stardate fields and TIME display precision.
- **FR-002** WAITING MUST stay at zero. The first successful ACTIVATE starts
  progression. ACTIVE continues through idle periods and respawn waits.
  ENDED freezes the final snapshot and discards pending work.
- **FR-003** The server MUST target one tick per configured interval while active. The
  first tick is due one interval after activation. A late wake advances only
  one tick, then waits a full interval before the next. Never skip stardates
  or replay missed wall-clock intervals. Clock corrections, RPC traffic,
  and client timestamps MUST NOT advance gameplay.
- **FR-004** Only the server may schedule events. Reject deadlines at or before
  the current tick and requests for ended games without changing the queue.
  Assign each accepted event a unique increasing sequence within its session.
- **FR-005** Process commands and ticks in order within each session. Start
  eligible commands, advance one tick, execute due events in
  ascending sequence, apply [inactivity expiry](../002-game-session/spec.md#inactivity-and-returning-players),
  then evaluate both sides together under
  [session FR-020 and FR-026](../002-game-session/spec.md). Publish the
  outcome with all scoring effects from that tick. Evaluate any due
  [empty game deadline](../002-game-session/spec.md#empty-game-grace-period)
  after conquest and before publishing the snapshot. Commands
  arriving during the tick wait until publication. An explicit end stops
  further dispatch immediately. Stale or cancelled events have no effect.
- **FR-006** A death at tick T MUST schedule one return at T + W. Use the YAML
  default for omitted or zero W, accept positive configured waits, and reject
  negative waits. Report max(0, T + W − current tick) while queued.
- **FR-007** On expiry or overflow release, remove the matching queue entry
  and restore lobby access on the prior side atomically. Only ACTIVATE may
  put the player back in a ship. Check friendly planet or starbase ownership
  at replacement activation. Reconnection MUST preserve outstanding waits.
- **FR-008** TIME, session status, and kill queue status MUST read committed
  session state without causing progression. Ping continues to report server
  wall time. Clients receive no clock controls.
- **FR-009** Tests MUST be able to advance one session by exact ticks without
  sleeping. Identical starting state, tournament seed, and ordered inputs at
  the same tick boundaries MUST yield identical event traces and game state.

- **FR-010** Load one common YAML file at server startup when `-config` is
  supplied. Without the flag, use built-in defaults. Omitted keys inherit
  their built-in defaults. An explicit `-listen` overrides `server.listen`
  (default `127.0.0.1:50051`). Apply file edits on restart only.
- **FR-011** Accept a positive Go duration with units for
  `simulation.tick_interval` (default `1s`) and a positive signed 32-bit
  integer for `simulation.respawn_wait_ticks` (default 120). Fail before
  listening on unreadable files, malformed YAML, unknown keys, or invalid
  values. Report the file and offending key or location when available.
- **FR-012** Provide stub operations for saving and restoring gameplay state.
  Both MUST return a clear unsupported-operation error without writing data
  or modifying live sessions. Ordinary play MUST work with these stubs.
  Keep runtime state separate from the operator's YAML configuration.
- **FR-013** Execute each player's gameplay commands sequentially in server
  acceptance order. A command spanning multiple ticks must complete before
  the next command for that player starts, including informational commands.
  Validate gameplay commands only when they reach the head of the queue,
  using the state left by preceding commands. Do not report a queued
  command's gameplay error before its turn. A [torpedo firing command](../011-combat-weapons/spec.md#photon-torpedoes)
  includes the entire burst and subsequent reload. Other players and
  simulation ticks continue independently during the wait.

### Key entities

- **Session clock** holds the current tick and follows the session lifecycle.
- **Scheduled event** identifies its session, due tick, sequence, action, and
  target. A respawn targets a particular death, since player names can recur.
- **Committed snapshot** contains the stardate and corresponding visible game
  state after all changes for that tick have completed.

## Success Criteria

- **SC-001** With ideal pacing, 60 seconds produce 60 ticks at `1s` and 240 ticks at
  `250ms`. A single delayed signal after a five-second stall produces one tick.
- **SC-002** All countdown boundaries above pass with and without polling.
  Ten queued players keep all ten places. Test overflow only with synthetic data.
- **SC-003** Replay the event scenario 100 times with identical ordered results.
  No event executes twice or after session end.
- **SC-004** Concurrent status reads and independent advancement of two games
  pass the Go race detector with no cross-session changes.
- **SC-005** Validate the example file, omitted settings, command-line
  precedence, and startup failure for a missing explicit file, an unknown
  key, a unitless interval, zero, and negative values.
- **SC-006** Calling either serialization stub leaves the session clock,
  queued events, players, and configuration unchanged and reports failure.

## Assumptions and scope

The proposed pacing favors predictable event processing over keeping games
synchronized with real time. At the default rate under load, 120 ticks may take longer than two
minutes. Queue overflow is the sole proposed early-release exception to
002 FR-017 and needs reconciliation with that requirement during review.

Sessions remain in memory. Gameplay serialization formats, restart recovery, player pause controls, a public
scheduling API, galaxy generation, movement, combat rules, and scoring are
outside this feature. Tests may inject destruction and victory directly.
