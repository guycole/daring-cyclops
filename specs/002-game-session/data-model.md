# Data Model: Game Session Lifecycle

## Entities

### GameSession

The top-level entity representing one independent game instance on the server.

| Field              | Type           | Notes |
|--------------------|----------------|-------|
| `id`               | string (UUID)  | Server-generated at creation; opaque to clients |
| `state`            | SessionState   | WAITING → ACTIVE → ENDED; transitions are one-way |
| `config`           | SessionConfig  | Set once by the first player; immutable after creation |
| `created_at`       | Timestamp      | Wall-clock time of session creation |
| `stardate`         | float64        | Current simulation time; advances per tick |
| `federation_slots` | []ShipSlot     | Fixed 20 slots for Federation ships |
| `empire_slots`     | []ShipSlot     | Fixed 20 slots for Empire ships |
| `kill_queue`       | []KillQueueEntry | Max 10 entries; FIFO |

**Lifecycle constraints**:
- A session is created in `WAITING` state when the first player calls `CreateSession`.
- It transitions to `ACTIVE` when the first `ActivateShip` call succeeds.
- It transitions to `ENDED` on conquest, a draw, abandonment or graceful server shutdown.
- Track an optional empty-game deadline in session ticks. Clear it on
  successful admission or session end. Abandonment has no winning side.
- A draw and a shutdown interruption have no winning side. Record each outcome separately.
- No new `JoinSession` or `ActivateShip` calls are accepted in `ENDED` state.

**State machine**:
```
[WAITING] --first ActivateShip--> [ACTIVE] --victory condition--> [ENDED]
```

---

### SessionConfig

Immutable options set by the first player during session creation. Stored inside
the parent `GameSession`.

| Field                  | Type     | Notes |
|------------------------|----------|-------|
| `game_mode`            | GameMode | REGULAR or TOURNAMENT |
| `tournament_name`      | string   | Required when game_mode = TOURNAMENT; used to derive seed |
| `tournament_seed`      | int64    | Derived from tournament_name via FNV-64a hash; 0 for REGULAR |
| `acheron_enabled`     | bool     | Default: true |
| `black_holes_enabled`  | bool     | Default: false |
| `respawn_wait_ticks`   | int32    | Simulation ticks before a killed player may re-enter; default: 120 |
| `balance_threshold`    | int32    | Max allowed side-size difference before forced balance; default: 3 |

---

### ShipSlot

One of 20 ship records per side. Only five can be occupied at once. A ship slot
holds the per-player state for that berth.

| Field          | Type      | Notes |
|----------------|-----------|-------|
| `slot_index`   | int32     | 0–19 within its side |
| `side`         | Side      | FEDERATION or EMPIRE |
| `ship_name`    | string    | Canonical ship name (see Canonical Ship Name Constants); fixed per slot |
| `ship_type`    | ShipType  | SCOUT, FIGHTER, MINER, or FLAGSHIP; fixed per slot |
| `player_name`  | string    | Display name of the occupying player; empty if unoccupied |
| `player_state` | PlayerState | UNOCCUPIED, LOBBY, ACTIVE, KILL_QUEUE |
| `side_history` | []Side    | Not persisted; tracked in kill queue for respawn routing |

**Availability rule**: A slot is available for a new player when `player_state`
is `UNOCCUPIED`. A returning player from the kill queue is routed to any open
slot on their previous side.

---

### Player (session-scoped)

Session membership outlives individual RPC connections and ends on release.

| Field          | Type        | Notes |
|----------------|-------------|-------|
| `player_name`  | string      | Provided by the player at join time |
| `side`         | Side        | UNKNOWN until side selection; FEDERATION or EMPIRE after |
| `player_state` | PlayerState | LOBBY, ACTIVE, or KILL_QUEUE |
| `ship_name`    | string      | Assigned at ActivateShip; empty while in lobby |
| `prior_side`   | Side        | Retain by username for the session, including after inactivity release |
| `last_activity_tick` | integer | Session tick used for inactivity expiry under FR-028 through FR-030 |

---

### Voluntary departure

Keep the return deadline, prior side and replacement status by exact
username in the session after an active QUIT. The deadline survives
slot reuse and client reconnects. It neither counts toward population
nor schedules automatic lobby return. Discard it when the game ends.

### KillQueueEntry

Represents a destroyed player waiting to respawn. The kill queue is a server-
managed list on the parent `GameSession`; max 10 entries.

| Field           | Type      | Notes |
|-----------------|-----------|-------|
| `player_name`   | string    | Display name |
| `side`          | Side      | The side the player will return to |
| `ship_name`     | string    | The ship that was destroyed |
| `killed_at`     | float64   | Simulation stardate at time of death |
| `eligible_at`   | float64   | `killed_at + config.respawn_wait_ticks`; player may re-enter after this stardate |

Track whether a player is awaiting a replacement ship across lobby return
and reconnect. Clear that status on successful replacement ACTIVATE.
Derive respawn support from current team holdings under
[session FR-025](spec.md). Queue expiry restores lobby access only.

**Overflow rule**: If the kill queue already has 10 entries when a new player
dies, the oldest entry is evicted (the longest-waiting player becomes eligible
immediately) to make room.

---

## Enumerations

### SessionState

| Value     | Meaning |
|-----------|---------|
| `WAITING` | No ship has been activated; game options have been set |
| `ACTIVE`  | At least one ship is active in the session |
| `ENDED`   | Victory condition met; no further gameplay accepted |

### GameMode

| Value        | Meaning |
|--------------|---------|
| `REGULAR`    | Standard randomised game |
| `TOURNAMENT` | Seeded game; same seed produces same initial galaxy state |

### Side

| Value         | Meaning |
|---------------|---------|
| `UNKNOWN`     | Player has not yet completed side selection |
| `FEDERATION`  | Human / Federation side |
| `EMPIRE`      | Klingon / Empire side |

### PlayerState

| Value        | Meaning |
|--------------|------|
| `UNOCCUPIED` | Slot has no player |
| `LOBBY`      | Player connected and side-selected; has not activated a ship |
| `ACTIVE`     | Player's ship is live in the game |
| `KILL_QUEUE` | Player's ship was destroyed; waiting for respawn countdown |

### ShipType

Sourced from the MegaWars Commander's Manual (see `research.md`).

| Value      | Minimum Rank | Normal Range | Max Range | Notes |
|------------|-------------|-------------:|----------:|-------|
| `SCOUT`    | Lieutenant  | 14 sectors   | 16        | Heavy shields; recon role |
| `FIGHTER`  | Cadet       | 6 sectors    | 8         | Standard workhorse; Cadets receive trainer variant (50% firepower, 50% score) |
| `MINER`    | Captain     | 4 sectors    | 6         | Deploys photon mines; Captain and above only |
| `FLAGSHIP` | Admiral     | 4 sectors    | 6         | Mobile starbase; can rearm allied ships; Admiral only; max 1 per team |

### PlayerRank

Track the highest rank earned independently of current cumulative points.
[Promotion](../016-scoring/spec.md#promotions) is immediate and permanent.
Rank determines which ship types
a player may activate. Rank persists across sessions (future feature; stored
per player identity).

| Value         | Promoted At       | Allowed Ship Types                                              |
|---------------|-------------------|-----------------------------------------------------------------|
| `CADET`       | (starting rank)   | FIGHTER only (trainer variant: 50% damage dealt, Cadet awards at 50%)  |
| `LIEUTENANT`  | 10,000 pts        | SCOUT, FIGHTER                                                  |
| `CAPTAIN`     | 100,000 pts       | SCOUT, FIGHTER, MINER                                           |
| `ADMIRAL`     | 500,000 pts       | SCOUT, FIGHTER, MINER, FLAGSHIP (max 1 Flagship per team)       |

### Canonical Ship Name Constants

Each team has 20 ships from the manual's Ship Names table. The zero-based
slot ranges are 0–4 for scouts, 5–9 for fighters, 10–14 for miners, and
15–19 for flagships. Within each column, slot indices increase down the rows.
Only five players may occupy ships on each side, with one active flagship.

**Full Federation name registry (Coalition in MegaWars)**:

| Scout  | Fighter  | Miner   | Flagship |
|--------|----------|---------|----------|
| Lazor  | Levant   | Lynx    | Lotus    |
| Nike   | Nimrod   | Napier  | Nemesis  |
| Rapier | Ronin    | Rigel   | Reliant  |
| Saber  | Scorpion | Spartan | Shogun   |
| Vanir  | Viper    | Voyager | Vega     |

**Full Empire name registry (Kryons in MegaWars)**:

| Scout  | Fighter  | Miner   | Flagship |
|--------|----------|---------|----------|
| Dirk   | Demon    | Delphos | Dagon    |
| Griffin| Gargoyle | Gibbet  | Gordon   |
| Hornet | Hunter   | Hansen  | Hydra    |
| Talon  | Triton   | Tirade  | Tendril  |
| Wasp   | Wolf     | Wight   | Welink   |

---

## Key Relationships

```
GameSession 1 --has--> 1 SessionConfig
GameSession 1 --has--> 20 ShipSlot (Federation)
GameSession 1 --has--> 20 ShipSlot (Empire)
GameSession 1 --has--> 0..10 KillQueueEntry
ShipSlot 1 --may hold--> 0..1 Player
KillQueueEntry 0..1 --references--> 1 Player (by player_name + side)
```

---

## Validation Rules

- `session.state` transitions are one-way: WAITING → ACTIVE → ENDED.
- `config.game_mode == TOURNAMENT` requires `config.tournament_name` to be
  non-empty.
- `config.tournament_seed` MUST be derived from `tournament_name` server-side;
  it is not accepted directly from the client.
- Each side MUST have at most five players including lobby, active, and
  queued players. The ten-player total excludes the Acheron.
- Kill queue length MUST NOT exceed 10; overflow evicts the oldest entry.
- `player.player_state` may only advance LOBBY → ACTIVE or ACTIVE → KILL_QUEUE
  or KILL_QUEUE → LOBBY; it cannot go directly from LOBBY to KILL_QUEUE.
- A session in ENDED state MUST reject all `ActivateShip`, `LobbyCommand`, and
  `JoinSession` requests.
