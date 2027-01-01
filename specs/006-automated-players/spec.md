# Feature Specification: gRPC support for automated players

**Status** Draft for protocol review. This document proposes requirements
for future contracts. It does not add RPCs to v1.

## Scope

Cyclops serves the CLI, automated players, and a separate Model Context
Protocol (MCP) server through the same versioned gRPC API. The MCP project
owns its tools, prompts, and conversion between MCP and gRPC. Cyclops owns
game rules, visibility, and structured game data. Automated players may
connect directly or through MCP. They play on a team under ordinary player
rules. The server-controlled [Acheron](../005-acheron-npc/spec.md) is a
separate NPC.

## User scenarios and testing

### 1. Play without a terminal (P1)

Using only generated protobuf bindings, create or find a game, join a side,
identify the assigned side and lobby state, inspect legal commands, and
activate a ship. Repeat with all display strings changed. Decisions and
outcomes must remain identical. A denied activation must identify the
reason programmatically.

### 2. Share a connection (P1)

Run two players through one MCP connection. Give only one ship an Acheron
device. Compare their scans, gate lists and action errors. Requests naming
the unequipped player must omit hidden artifacts. Switching the supplied
username selects the other player without a challenge. Repeat with the
same username in different sessions and verify each uses its own ship.

### 3. Recover from a missed response (P1)

Drop the reply to a successful activation. Retry with the same request ID
and recover the original result without assigning another ship. Reconnect
during a respawn wait and read the authoritative remaining ticks. Polling
must never advance the simulation.

## Functional requirements

- **FR-001** Provide typed protobuf inputs and results for every gameplay
  decision. Keep display text optional for decision making. Free-form player
  content such as a GRIPE may remain text. Use enums for finite choices,
  structured coordinates for sectors, and explicit units for tick counts.
- **FR-002** Follow the [session identity rules](../002-game-session/spec.md#assumptions).
  Trust the client-supplied username for each request. Scope actions,
  private reads and retries to the selected session and named player,
  independently of the transport connection. Support multiple players on
  one channel. Public ping and session discovery need no player context.
- **FR-003** Count automated and human players equally for the five-player
  team limit, ten-player game limit, and three-player Acheron respawn
  threshold. Count players independently of connection count. Enforce the same capacity, rank, balance, action timing, and
  [visibility rules](../004-galaxy-model/spec.md) for all player clients.
  Filter data before serialization, including errors and action hints.
  Never give a player access to internal simulation state through MCP.
- **FR-004** Provide a consistent player view including session and player
  state, assigned side, visible ship details, available actions, current
  stardate, and applicable respawn or game-end information. Support a
  bounded unary read after reconnect without requiring a prior event stream.
  Revalidate actions on the server even if previously listed as available.
- **FR-005** Use canonical gRPC status codes plus stable typed reasons for
  gameplay failures. Distinguish a full side, rank restriction, and pending
  respawn where visible. Include remaining ticks when relevant. Clients
  must never need to parse an error sentence.
- **FR-006** Define retry behavior for each mutation. Scope request IDs to
  the caller, operation, and session where applicable. Within the documented
  retry window, identical retries must have one effect and return the same
  result. Reject reuse with different input. Document recovery after expiry.
- **FR-007** Preserve existing CLI behavior and protobuf field numbers.
  Prefer additive fields and RPCs. Document fallback behavior for older
  clients and require an approved migration plan for breaking changes.
  Keep MCP-specific types and dependencies outside this repository.

- **FR-008** Deliver [planetary fire notifications](../009-ship-systems/spec.md#planet-and-starbase-defenses)
  as typed events with a session-scoped event ID and simulation tick.
  Include typed fields for planet allegiance, build count, planet position,
  weapon, hit or miss, damage, target ship name, target position, and
  post-shot shield percentage. Preserve fractional damage and percentages.
  Sensor range does not limit the report. Apply the same per-recipient Void
  filtering as the CLI before serialization. Distinguish omitted fields
  from valid zero values, including coordinates and damage on a miss.

- **FR-009** Provide [ship combat announcements](../009-ship-systems/spec.md#ship-combat-announcements)
  as typed events using the same event ID, tick, and field presence
  conventions as planetary fire. Apply the same audience and visibility
  rules to automated players and humans.

- **FR-010** Deliver [passive torpedo warnings](../013-scan/spec.md#sensor-damage-and-passive-warnings)
  only to the threatened player. Use a typed event with session-scoped
  event ID, tick, bearing and range in sectors. Preserve the same timing,
  visibility and command queue as the CLI. Repeated delivery of an event
  must retain its ID so clients can suppress duplicates.

- **FR-011** Provide [DISTRESS](../014-team-intelligence/spec.md#distress)
  as a queued action with typed transmission success or failure. Apply
  FR-006 to retries, including failed transmissions. Deliver the same
  recipient-filtered snapshot as the CLI using a typed event with a
  session-scoped event ID and tick. Preserve zero energy and distinguish
  an inactive life-support countdown from a reported tick count.

- **FR-012** Automated clients declare their controller type when creating
  or joining a game. Trust this declaration under the username model.
  Preserve it on [Honor Roll records](../016-scoring/spec.md#honor-roll-and-chronicles)
  and expose it as typed data. Never infer automation from usernames.

## v1 contract review

| Existing surface | Proposed follow-up |
| --- | --- |
| Ping and ListSessions | Retain structured public results. |
| CreateSession and JoinSession | Return actor context and typed assignment details, including a redirect reason code. |
| LobbyCommand | Preserve output for existing clients. Add typed results for TIME, USERS, HELP, and other commands, plus typed settings arguments. |
| ActivateShip | Preserve assigned ship and side. Specify retry identity and typed rejection reasons. |
| GetKillQueueStatus | Keep tick fields. Scope the read to the named session member. |
| GetSessionStatus | Audit the full roster and queue for public visibility. Keep hidden state out of this session-ID-only response. Provide a separate player view for private data. |

## Success criteria

- **SC-001** A generated client completes scenario 1 without CLI subprocesses
  or assertions on human-readable text.
- **SC-002** Integration tests exercise two actors on one channel and two
  games concurrently with no identity, visibility, or state leakage.
- **SC-003** Concurrent duplicate actions and retries after lost replies
  produce one mutation. A conflicting payload is rejected.
- **SC-004** Existing CLI and gRPC tests pass alongside automated-client tests.

## Decisions for protocol review

Review controller type encoding and handling of older clients that omit it.
Define the retry window and polling limits
before implementation. A push stream is optional future work.
