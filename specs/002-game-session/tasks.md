# Tasks: Game Session Lifecycle

**Input**: Design documents from `/specs/002-game-session/`

**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/session.proto, quickstart.md

**Tests**: No dedicated TDD test tasks. The Polish phase includes unit and integration tests as implementation verification. The spec did not explicitly request a TDD workflow.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Which user story this task belongs to (US1–US6)
- Exact file paths are included in all descriptions

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Copy the protobuf contract into the live source tree and regenerate stubs.

- [X] T001 Copy specs/002-game-session/contracts/session.proto to proto/session/v1/session.proto
- [X] T002 [P] Update the proto Makefile target to include proto/session/v1/session.proto alongside the existing ping target in Makefile
- [X] T003 Regenerate all protobuf stubs by running `make proto`; confirm gen/proto/session/v1/ contains session.pb.go and session_grpc.pb.go

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core server-side data structures and the service wiring that all user stories depend on.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [X] T004 Implement GameSession struct with SessionState (WAITING/ACTIVE/ENDED), one-way transition guards (WAITING→ACTIVE→ENDED only), federation_slots and empire_slots as fixed [20]ShipSlot arrays, kill_queue as []KillQueueEntry, and current_stardate float64 in internal/server/session/session.go
- [X] T005 Add SessionConfig struct with all fields and apply-defaults function (acheron_enabled=true, black_holes_enabled=false, respawn_wait_ticks=120, balance_threshold=3); add DeriveTournamentSeed(name string) int64 using hash/fnv FNV-64a in internal/server/session/session.go
- [X] T006 Add ShipSlot struct (slot_index, side, ship_name, player_name, PlayerState) with 20 canonical Federation ship names and 20 canonical Empire ship names in the typed ship registry; add PlayerState type (UNOCCUPIED/LOBBY/ACTIVE/KILL_QUEUE) in internal/server/session/session.go
- [X] T007 Add KillQueueEntry struct (player_name, side, ship_name, killed_at_stardate, eligible_at_stardate) and KillQueue methods: Enqueue (enforce max-10 by evicting the oldest entry on overflow), Dequeue (remove by player_name), Lookup (find by player_name), EligiblePlayers (return entries where eligible_at ≤ given stardate) in internal/server/session/session.go
- [X] T008 Implement Registry type: sync.RWMutex-guarded map[string]*GameSession with Create (generates UUID v4 session ID via crypto/rand), Get, List (optionally include ENDED), and Delete methods in internal/server/session/service.go
- [X] T009 Implement SessionService struct (embeds Registry, implements sessionv1.SessionServiceServer) and register it with the gRPC server in cmd/cyclopsd/main.go
- [X] T010 [P] Add `session` top-level sub-command routing in cmd/cyclops/main.go: parse args[0]=="session" and dispatch to sub-commands (create, list, join, lobby, activate, kill-queue); print usage if no sub-command given

**Checkpoint**: Foundation ready — all user story phases may now begin in priority order.

---

## Phase 3: User Story 1 — First Player Creates and Configures a Game Session (Priority: P1) 🎯 MVP

**Goal**: A single player can create a session, set game options, and receive a session ID that other players can use to join.

**Independent Test**: Start the server. Run `./cyclops session create --player alice --mode regular --acheron`. Confirm the CLI prints a UUID session ID and the confirmed config. Run `./cyclops session list` and confirm the new session appears in state WAITING.

### Implementation for User Story 1

- [X] T011 [US1] Implement CreateSession RPC handler: validate config (require non-empty tournament_name when game_mode=TOURNAMENT; reject raw tournament_seed from client), call ApplyDefaults, call DeriveTournamentSeed, create session via Registry.Create, return session_id and confirmed config in internal/server/session/service.go
- [X] T012 [US1] Implement ListSessions RPC handler: call Registry.List(req.IncludeEnded), build SessionSummary for each session (count ACTIVE and LOBBY slots per side), return ListSessionsResponse in internal/server/session/service.go
- [X] T013 [US1] Implement GetSessionStatus RPC handler: look up session by ID (return gRPC NotFound if absent), marshal all federation_slots and empire_slots, kill_queue, and current_stardate into SessionStatus in internal/server/session/service.go
- [X] T014 [P] [US1] Implement `session create` and `session list` CLI sub-commands in internal/client/session/run.go: parse flags (--player, --mode, --tournament-name, --acheron, --black-holes), dial gRPC, call CreateSession or ListSessions, pass response to output.go formatters; return non-zero exit code on RPC error
- [X] T015 [P] [US1] Implement CreateSessionResponse and SessionSummary output formatters in internal/client/session/output.go: print session ID, mode, acheron/black-holes flags for create; print tabular session list (ID, state, Fed active/lobby, Emp active/lobby) for list

**Checkpoint**: User Story 1 fully functional and independently demonstrable.

---

## Phase 4: User Story 2 — Additional Players Join a Session and Select a Side (Priority: P2)

**Goal**: A second player can look up the session ID, choose Federation or Empire, and be placed in the lobby state — with balance enforcement and capacity checks.

**Independent Test**: Create a session as alice. Run `./cyclops session join --session <id> --player bob --side federation`. Confirm the CLI shows "Joined session, Side: Federation". Reach five Federation and four Empire players and request Federation for the tenth — confirm redirect or capacity error.

### Implementation for User Story 2

- [X] T016 [US2] Implement JoinSession RPC handler: look up session (NotFound if absent, FailedPrecondition if ENDED), detect returning player via kill queue prior_side, enforce five-player cap per side (ResourceExhausted when both are full), apply balance_threshold redirect (force player to smaller side if |fed_count - emp_count| ≥ balance_threshold), place player in LOBBY state (set ShipSlot.player_name + LOBBY for a newly-allocated tracking slot), return assigned_side and redirect metadata in internal/server/session/service.go
- [X] T017 [US2] Add Player tracking to GameSession: map[playerName]*PlayerInfo (side, ship_slot_index, prior_side), CountActive(side) and CountLobby(side) helper methods, and LookupPriorSide(playerName) that checks kill queue and player map in internal/server/session/session.go
- [X] T018 [P] [US2] Implement `session join` CLI sub-command in internal/client/session/run.go: parse flags (--session, --player, --side), dial gRPC, call JoinSession, pass response to output.go; print redirect notice if side_redirected is true
- [X] T019 [P] [US2] Implement JoinSessionResponse output formatter in internal/client/session/output.go: print assigned side, redirect reason if redirected, acheron/black-holes presence announcement

**Checkpoint**: User Story 2 fully functional and independently demonstrable.

---

## Phase 5: User Story 3 — Player Uses the Pre-Game Lobby (Priority: P3)

**Goal**: A player in the lobby can run HELP, NEWS, USERS, POINTS, SUMMARY, TIME, GRIPE, and QUIT — and the server rejects any other command.

**Independent Test**: Join a session as bob (lobby state). Run each of the 8 lobby commands via `./cyclops session lobby`. Confirm each returns appropriate output. Run an invalid command and confirm rejection with "This command unavailable in Pre-game".

### Implementation for User Story 3

- [X] T020 [US3] Implement LobbyCommand RPC handler: look up session and player, return FailedPrecondition if player is not in PLAYER_STATE_LOBBY, dispatch to per-command handler via switch (HELP, NEWS, USERS, POINTS, SUMMARY, TIME, GRIPE, QUIT), return output string and session_ended=true for QUIT; return InvalidArgument for LOBBY_COMMAND_UNSPECIFIED in internal/server/session/service.go
- [X] T021 [US3] Implement lobby command handler methods on GameSession in internal/server/session/session.go: LobbyHelp() returns command list, LobbyUsers() returns player name/side/state table, LobbyTime() returns current_stardate as a formatted string, LobbyPoints() returns stub "no points yet", LobbyNews() returns stub "no news", LobbySummary() returns ship roster summary, LobbyGripe(text) records text to a gripe slice on the session (deferred storage), LobbyQuit(playerName) removes player from tracking map and clears their ship slot
- [X] T022 [P] [US3] Implement `session lobby` CLI sub-command in internal/client/session/run.go: parse flags (--session, --player, --command, --arg), dial gRPC, call LobbyCommand, print output; if session_ended exit cleanly with message "You have left the game"
- [X] T023 [P] [US3] Implement LobbyCommandResponse output formatter in internal/client/session/output.go: print command output verbatim; print "You have left the game." suffix when session_ended is true

**Checkpoint**: User Story 3 fully functional and independently demonstrable.

---

## Phase 6: User Story 4 — Player Activates a Ship to Enter Gameplay (Priority: P4)

**Goal**: A lobby player can run ACTIVATE (via ActivateShip RPC), be assigned an available ship on their side, and transition to active state — transitioning the session to ACTIVE on first activation.

**Independent Test**: Join as bob (lobby), call `./cyclops session activate --session <id> --player bob`. Confirm the CLI shows ship name, side, and session state. Call `./cyclops session status --session <id>` and confirm bob's slot is now ACTIVE.

### Implementation for User Story 4

- [X] T024 [US4] Implement ActivateShip RPC handler: look up session and player, return FailedPrecondition if player is not LOBBY or session is ENDED, call AssignShip to find and claim a slot, transition session to ACTIVE if this is the first ACTIVE ship (session.state == WAITING), keep activation within the five-player team limit, return ship_name, side, session_state in internal/server/session/service.go
- [X] T025 [US4] Implement AssignShip(playerName string, side Side, preferred string) method on GameSession: scan the side's 20 ShipSlots for UNOCCUPIED state (prefer the slot matching preferred ship name if non-empty), set slot.player_name = playerName and slot.player_state = ACTIVE, update the player tracking map, return the assigned ship name or error if no eligible ship is available in internal/server/session/session.go
- [X] T026 [P] [US4] Implement `session activate` CLI sub-command in internal/client/session/run.go: parse flags (--session, --player, --ship), dial gRPC, call ActivateShip, pass response to output formatter
- [X] T027 [P] [US4] Implement ActivateShipResponse output formatter in internal/client/session/output.go: print "Ship assigned: <name> (<side>)" and "Session state: <state>"

**Checkpoint**: User Story 4 fully functional and independently demonstrable.

---

## Phase 7: User Story 5 — Killed Player Waits in the Respawn Queue (Priority: P5)

**Goal**: When a ship is destroyed, the player is queued with a countdown. GetKillQueueStatus shows remaining ticks. Once eligible, the player can return to the lobby.

**Independent Test**: Use the integration test harness to call KillPlayer for an active ship. Call `./cyclops session kill-queue --session <id> --player bob` and confirm ticks_remaining > 0. Advance the simulation clock past eligible_at and confirm the player may re-enter the lobby.

### Implementation for User Story 5

- [X] T028 [US5] Implement KillPlayer(playerName string) method on GameSession in internal/server/session/session.go: find active slot by playerName, set slot.player_state = KILL_QUEUE, create KillQueueEntry with killed_at_stardate = current_stardate and eligible_at_stardate = killed_at + float64(config.respawn_wait_ticks), call KillQueue.Enqueue (oldest-eviction overflow), retain prior_side in PlayerInfo map
- [X] T029 [US5] Implement GetKillQueueStatus RPC handler in internal/server/session/service.go: look up player in session's kill queue, compute ticks_remaining = int32(max(0, entry.eligible_at_stardate - session.current_stardate)), return in_kill_queue=true with current_stardate, eligible_at, and ticks_remaining; return in_kill_queue=false if player not found in queue
- [X] T030 [US5] Implement RespawnToLobby(playerName string) method on GameSession in internal/server/session/session.go: validate that entry.eligible_at_stardate ≤ current_stardate (return error if not yet eligible), dequeue from kill queue, look up prior_side, find an UNOCCUPIED slot on prior_side (redirect to other side if prior_side is at 9 LOBBY+ACTIVE), set slot to LOBBY state and update player tracking map
- [X] T031 [P] [US5] Implement `session kill-queue` CLI sub-command in internal/client/session/run.go: parse flags (--session, --player), call GetKillQueueStatus, pass response to output formatter
- [X] T032 [P] [US5] Implement GetKillQueueStatusResponse output formatter in internal/client/session/output.go: if in_kill_queue print "Waiting to respawn: <ticks_remaining> ticks remaining (eligible at stardate <eligible_at>)"; if not in queue print "Not in kill queue"

**Checkpoint**: User Story 5 fully functional and independently demonstrable.

---

## Phase 8: User Story 6 — Game Session Ends When a Side Wins (Priority: P6)

**Goal**: When one side has no active ships and no queued respawns, the session transitions to ENDED. Subsequent commands are rejected. All GetSessionStatus responses reflect the winner.

**Independent Test**: Use the integration test harness to activate and kill all ships on one side with no kill queue entries remaining. Call GetSessionStatus and confirm state is SESSION_STATE_ENDED. Attempt JoinSession and confirm FailedPrecondition.

### Implementation for User Story 6

- [X] T033 [US6] Implement CheckVictory() method on GameSession in internal/server/session/session.go: count ACTIVE slots per side; count KILL_QUEUE entries per side; if one side has 0 ACTIVE + 0 KILL_QUEUE and session.state == ACTIVE, set session.state = ENDED and record winning_side; return (ended bool, winner Side)
- [X] T034 [US6] Integrate CheckVictory into all mutating RPC handlers in internal/server/session/service.go: call session.CheckVictory() after ActivateShip completes and after any KillPlayer call (future); propagate SessionState in all response messages; add winning_side string field to GetSessionStatusResponse and populate it when state is ENDED
- [X] T035 [P] [US6] Add ENDED-state guard to JoinSession, LobbyCommand, and ActivateShip RPC handlers in internal/server/session/service.go: check session.state == ENDED before any processing; return gRPC FailedPrecondition with message "session <id> has ended" for all three
- [X] T036 [P] [US6] Implement session-end output formatting in internal/client/session/output.go: print "Session ended. Winner: <side>" when GetSessionStatusResponse shows ENDED state; handle FailedPrecondition errors from all session sub-commands with message "This session has ended."

**Conquest follow-up** The earlier roster checks do not implement revised FR-020 and FR-025.

- [ ] Cover same-tick draws, unequal scores, final scoring and next-tick cancellation. Review how clients distinguish a draw, abandonment and shutdown interruption before protocol changes.
- [ ] Evaluate conquest from surviving ships and current holdings after tick events. Replace the roster-only victory test and cover solo sessions.
- [ ] Preserve replacement status through lobby return and reconnect. Test loss and recapture of the final holding before and after countdown expiry.

---

## Phase 10: MegaWars Alignment — Expanded Lobby Commands and Ship/Rank Model (FR-012, FR-022–024)

**Source**: Learnings from `dox/megawars_original.md`; see `research.md` MegaWars
reference section and updated FR-012, FR-022–024 in `spec.md`.

**Purpose**: Expand the lobby command set from 8 commands to the full 14-command
MegaWars pre-game set, add ship type and player rank enforcement to ACTIVATE,
and wire canonical ship names into slot initialisation.

### Phase 10a: Expanded Lobby Commands (FR-012)

**Goal**: The server accepts all 14 MegaWars pre-game commands in the lobby:
ACTIVATE, CHRONICLES, GRIPE, HELP, HISTORY, HONOR ROLL, NEWS, POINTS, QUIT,
SET, SUMMARY, TIME, TYPE, USERS.

- [ ] T042 Extend `LobbyCommand` enum in `proto/session/v1/session.proto` to
  add `LOBBY_COMMAND_CHRONICLES`, `LOBBY_COMMAND_HISTORY`,
  `LOBBY_COMMAND_HONOR_ROLL`, `LOBBY_COMMAND_SET`, `LOBBY_COMMAND_TYPE`;
  run `make proto` to regenerate stubs.
- [ ] T043 Add handler methods on `GameSession` in
  `internal/server/session/session.go`: `LobbyChronicles()` reads completed games
  newest first from the records interface; `LobbyHistory()` returns the background
  narrative string constant; `LobbyHonorRoll()` ranks historical personal
  bests per side and marks automated entries; `LobbySet(param, value string)` updates a
  per-player settings map (output_format, prompt_style, scan_format,
  coord_default) and returns confirmation; `LobbyType()` returns current
  player settings as a formatted string.
- [ ] T044 Extend the `switch` in `LobbyCommand` RPC handler in
  `internal/server/session/service.go` to dispatch all five new commands;
  return `InvalidArgument` for any command not in the 14-command allowed set.
- [ ] T045 [P] Update `session lobby` CLI sub-command in
  `internal/client/session/run.go` to accept `chronicles`, `history`,
  `honor-roll`, `set`, `type` as `--command` values; pass `--arg` through for
  the SET command (e.g. `--arg "output short"`).
- [ ] T046 [P] Add output formatters for the five new lobby responses in
  `internal/client/session/output.go`.

### Phase 10b: Ship Type and Player Rank (FR-022–024)

**Goal**: Each ship slot has a pre-assigned canonical name and ship type.
ACTIVATE enforces rank-based ship type restrictions. Only one Flagship per team
may be active at any time.

- [ ] T047 Add the remaining `PlayerRank` enum (CADET, LIEUTENANT, CAPTAIN,
  ADMIRAL) in `internal/server/session/session.go`. ShipType is defined.
- [X] T048 Initialize all 20 ship slots per side with canonical names and
  classes in `NewSession`. Verify all 40 assignments and releases.
- [ ] T049 Add `rank PlayerRank` to the player tracking map (`PlayerInfo`) in
  `internal/server/session/session.go`; default rank is `CADET` for new
  players.
- [ ] T050 Extend `AssignShip` in `internal/server/session/session.go` to
  accept a preferred `ShipType`; enforce rank restrictions (reject if player
  rank is insufficient); enforce the single-Flagship-per-team rule; prefer the
  requested type but fall back to any open slot of an allowed type if preferred
  is unavailable.
- [ ] T051 [P] Update `ActivateShip` RPC handler in
  `internal/server/session/service.go` to accept a `ship_type` field from the
  request; pass it through to `AssignShip`; return the resolved `ship_type` in
  the response.
- [ ] T052 [P] Update `session activate` CLI sub-command in
  `internal/client/session/run.go` to accept an optional `--ship-type` flag
  (scout, fighter, miner, flagship); include it in the `ActivateShip` request.
- [ ] T053 [P] Add unit tests covering rank enforcement (Cadet blocked from
  Scout; Captain allowed Miner; Admiral allowed Flagship), Flagship cap
  (second Admiral on same side blocked), and canonical slot name/type
  initialisation in `internal/server/session/session_test.go`.
- [ ] T054 [P] Update `LobbyCommand` unit tests in
  `internal/server/session/service_test.go` to cover all 14 commands
  (chronicles, history, honor-roll, set, type) plus rejection of a 15th
  unknown command.

---

## Phase 9: Polish & Cross-Cutting Concerns

**Purpose**: Unit and integration tests, concurrent-session isolation verification, and Makefile hygiene.

- [X] T037 Add unit tests for GameSession state machine: WAITING→ACTIVE transition on first ActivateShip, ACTIVE→ENDED on CheckVictory, duplicate transition guards, kill queue max-10 eviction, tournament seed determinism (same name → same seed) in internal/server/session/session_test.go
- [X] T038 [P] Add unit tests for all 7 SessionService RPC handlers using an in-process Registry and bufconn: CreateSession (regular and tournament mode), ListSessions, JoinSession (capacity enforcement, balance redirect, prior-side assignment), LobbyCommand (all 8 commands + rejection of unknown), ActivateShip (first activation transitions session, cap enforcement), GetKillQueueStatus, GetSessionStatus in internal/server/session/service_test.go
- [X] T039 [P] Add gRPC integration test for full session lifecycle via bufconn: create → join two players (one per side) → LOBBY TIME command → activate both → call KillPlayer on one → GetKillQueueStatus → RespawnToLobby → activate again → kill all of one side → confirm SESSION_STATE_ENDED in tests/integration/grpc_session_test.go
- [X] T040 [P] Add CLI integration test for session sub-commands against a live test server: `session create`, `session list`, `session join`, `session lobby --command users`, `session activate` in tests/integration/cli_session_test.go
- [X] T041 [P] Add concurrent-session isolation test: create two sessions A and B, activate a player in A, verify B's GetSessionStatus is unaffected; kill the player in A, verify B remains in WAITING state in tests/integration/grpc_session_test.go

---

## Dependencies

```
Phase 1 (Setup) → Phase 2 (Foundational) → Phase 3 (US1) → Phase 4 (US2) → Phase 5 (US3) → Phase 6 (US4) → Phase 7 (US5) → Phase 8 (US6) → Phase 9 (Polish)
```

Within each Phase 3–8, server-side tasks (service.go / session.go) must complete before the CLI tasks (run.go / output.go) can be functionally tested end-to-end. However, [P]-marked CLI tasks may be written concurrently against the known gRPC interface.

### Parallel Execution Examples

**Phase 3 (US1)**:
- T011 + T012 + T013 can be executed sequentially in service.go
- T014 (run.go) and T015 (output.go) can run in parallel once T011–T013 are complete

**Phase 4 (US2)**:
- T016 (service.go) and T017 (session.go) — T017 must finish before T016 since service calls session methods
- T018 (run.go) and T019 (output.go) are parallel once T016 is done

**Phase 9 (Polish)**:
- T037 (session_test.go) and T038 (service_test.go) fully independent
- T039–T041 (tests/integration/) all independent of each other

---

## Implementation Strategy

**MVP** (deliver first): Phases 1 + 2 + 3 = T001–T015 (15 tasks)
- Gives a working CreateSession / ListSessions / GetSessionStatus slice
- Validates the protobuf contract, the in-memory registry, and the CLI create/list flow
- Directly satisfies SC-001 and SC-008 from the spec

**Increment 2**: + Phase 4 (US2, T016–T019) — adds JoinSession with balance enforcement
**Increment 3**: + Phase 5 (US3, T020–T023) — adds the pre-game lobby and its 8 commands
**Increment 4**: + Phase 6 (US4, T024–T027) — adds ship activation and session ACTIVE transition
**Increment 5**: + Phases 7 + 8 (US5 + US6, T028–T036) — completes the lifecycle with kill queue and session end
**Increment 6**: + Phase 9 (T037–T041) — full test coverage and concurrent-session validation
