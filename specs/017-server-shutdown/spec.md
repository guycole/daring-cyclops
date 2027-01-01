# Administrative shutdown

**Status** Requirements draft. Countdown, client notices and final record
writes are pending implementation. The current server does not handle
termination signals gracefully.

## Operator command

From the Compose project directory, an operator with Docker access requests
a planned shutdown using the following command once implemented.

```sh
docker compose stop --timeout 90 cyclopsd
```

Compose stops the service without triggering its automatic restart policy.
For a standalone Linux server, the operator sends SIGTERM to the server
process. Handle SIGINT the same way for a foreground server. No player
username, rank, lobby command or public RPC grants shutdown authority.

## Countdown

- **FR-001** On the first stop request, set one server-wide deadline from
  `server.shutdown_countdown_seconds` in the [common YAML](../../config/cyclops.example.yaml).
  Require a nonnegative integer, default 60. Zero starts finalization
  immediately. Use elapsed real seconds on a monotonic clock so every
  session shares the deadline even when waiting or running at a different
  tick rate. Repeated requests never extend it.
- **FR-002** Immediately announce the remaining time to all active,
  lobby and queued players in every session, including automated players.
  Repeat at 30, 10, 5, 4, 3, 2 and 1 seconds remaining, skipping thresholds
  at or above the initial value. Send a final shutdown notice at zero.
  Never duplicate a threshold or delay shutdown to deliver a notice.
- **FR-003** Treat notices as mandatory system messages independent of
  radio settings, damage, cloak and Void location. Deliver to available
  event receivers and include the current remaining seconds in subsequent
  player responses during shutdown. A one-shot CLI process that has exited
  cannot receive a push. Do not replay missed countdown values. Provide
  typed notice data to automation. Review protocol additions and older
  client compatibility before implementation. Keep Ping unchanged.
- **FR-004** Reject creation of new sessions during the countdown. Existing
  games continue under normal rules until the deadline. Anyone joining
  an existing session receives the current warning. Do not interrupt
  queued commands or advance simulation ticks to match the countdown.

Example CLI notice

```text
SERVER SHUTDOWN in 30 seconds. Active games will not resume after restart.
```

## Finalization

- **FR-005** At zero, stop admissions and new commands, complete the
  current tick and cancel future work. Apply [session FR-039](../002-game-session/spec.md#game-duration-and-server-shutdown).
  Preserve completed outcomes. Record each still-active game once as
  interrupted, with no win, loss or draw. Discard waiting lobbies.
- **FR-006** Flush [host-mounted player and Chronicles files](../016-scoring/spec.md#persistent-player-records)
  before exiting. Log write failures and exit unsuccessfully if final
  records cannot be saved. Bound client draining so a slow receiver
  cannot prevent file writes. An abrupt kill cannot guarantee finalization.
- **FR-007** Allow at least the countdown plus 30 seconds in the Compose
  stop timeout. Increase the example's 90 seconds when configuring a
  longer countdown. Document the matching Compose grace period before
  enabling the handler in deployments.

## Acceptance checks

1. With an injected clock and default settings, request shutdown twice,
   ten seconds apart. Verify one deadline and notices at 60, 30, 10, 5,
   4, 3, 2, 1 and 0. Include a waiting lobby, two active sessions with
   different tick rates, a queued player and a bot with RADIO OFF.
2. Set the countdown to 5. Verify one initial notice, then 4 through 0.
   For zero, verify immediate finalization. Reject negative or fractional
   configuration values. Verify no gameplay request can start shutdown.
3. Finish one game by conquest during the countdown. Leave another active.
   Verify one completed result and one interruption after restart, retained
   points and ranks, no restored games and no duplicate Chronicles entries.
4. In an isolated deployment, verify the service stays stopped after the
   operator command. Start it explicitly and verify Ping and saved records.
