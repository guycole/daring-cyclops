# Daring Cyclops

## Start with the specification

Follow the [project constitution](.specify/memory/constitution.md). This Go CLI
and gRPC game server use SpecKit. Read the relevant feature's `spec.md` for
acceptance scenarios, then check `plan.md`, `data-model.md`, `contracts/`,
`research.md`, and `tasks.md` for design decisions and remaining work. Use
`quickstart.md` for manual checks. Compare draft requirements with the code
and tests before assuming a feature is implemented.

Track features, bugs, architecture, protocol, and infrastructure changes in
GitHub Issues. Code and documentation need review before merge. Obtain explicit
maintainer approval for protocol, simulation semantics, deployment architecture,
or governance changes. Review protocol changes before implementation, document
compatibility, and include a migration plan for breaking changes.

## Where changes belong

- Keep entry points in `cmd/cyclops` and `cmd/cyclopsd`. Put CLI interaction and
  presentation in `internal/client`, server rules and state in `internal/server`,
  and version metadata in `internal/buildinfo`.
- Use gRPC for client/server communication. Edit versioned schemas under
  `proto/`, keep the feature's contract in sync, and run `make proto`. Include
  regenerated files under `gen/proto/` with the change. Never edit them by hand.
- Keep identity and access controls pluggable. Sessions currently live in memory.
  Define Go interfaces before adding persistence. Use PostgreSQL for durable
  records and Redis for transient state and events. Specify PostgreSQL model
  changes and migrations before implementation.
- Target Linux and Docker for the server. Support containerized local backing
  services, use Terraform for cloud infrastructure, and version deployment
  configuration for local and LAN installations.

## gRPC consumers

Design contracts for the CLI, automated players, and a separately maintained
MCP server. Keep MCP implementation outside this repository. Follow the
[automated player draft](specs/006-automated-players/spec.md) when reviewing
RPCs. Expose typed results and errors, scope private data to the acting player,
and document retry behavior. Test decisions without parsing display strings.

## Gameplay balance

Follow the [balance configuration design](specs/010-gameplay-balance/spec.md).
Put tunable gameplay values in the common YAML configuration. Document units,
defaults and validation in the owning feature. Keep resolved settings fixed
per game and test overrides with deterministic simulation ticks.

## Behavior to preserve

[Ping](specs/001-ping/spec.md) is read-only and requires no authentication or
game session. Print clearly labeled server version and current server time.
Bound the RPC wait and report failures with a readable error and nonzero exit
status. Never substitute local values for a missing or invalid response.

[Game sessions](specs/002-game-session/spec.md) are server-authoritative.

- Scope player actions, state, scheduled events, and simulation clocks to the
  selected session. Use simulation ticks (stardates) for gameplay and respawn
  countdowns. Keep tournament randomization reproducible from the named seed.
- Configure options before lobby access. Preserve the waiting, active, and
  ended states. The first activation starts play. Reject gameplay after victory
  or exhaustion of one side's ships and eligible respawns.
- Limit Federation and Empire to five players each (ten total). Count humans
  and automated players equally. Enforce team balance and preserve prior
  side assignment on reconnect. Require lobby entry and enforce the FR-012
  command list on the server. Only ACTIVATE can put a player into a ship.
- Check FR-022 through FR-024 and the [ship registry](specs/002-game-session/data-model.md)
  for rank restrictions, canonical slots, and the one-active-flagship limit per side.
- Limit the kill queue to ten entries. Show remaining ticks and block lobby
  re-entry and activation until the countdown expires.

## Build and verify

Use Go 1.26 or newer. Schema generation requires `protoc`, `protoc-gen-go`,
and `protoc-gen-go-grpc`. The Makefile adds `$(go env GOPATH)/bin` to PATH.

Format changed Go files with `gofmt`. Add unit tests alongside the package and
CLI or gRPC integration tests under `tests/integration/`. Prefer `bufconn` for
in-process RPC tests and advance simulation ticks explicitly in gameplay tests.
Run `go test ./...` and use `go test -race ./...` for shared-state changes.
Check concurrent session isolation when touching session state.

For a smoke test, start the server and run the client in another terminal.
Daring Cyclops is the backend for an original multiplayer space strategy game
inspired by MegaWars. The Go server (`cyclopsd`) is the primary deliverable.
The `cyclops` CLI is for exercising the API, testing gameplay flows, and
administering the backend. Keep player-facing client development outside this
repository's scope.

## Architecture

- Keep multiplayer state, simulation, and rule enforcement on the server.
  One server can host several concurrent game sessions. Each client session
  targets one game instance, with its own state, roster, and timeline.
- Use per-session simulation ticks (stardates) for gameplay timers and
  scheduled events. Keep simulation behavior deterministic where practical.
  The Ping RPC reports wall-clock time for diagnostics.
- Use gRPC and versioned Protocol Buffers for client/server communication.
  Edit the runtime contracts in [`proto/`](proto/) and regenerate the Go stubs
  in [`gen/proto/`](gen/proto/) with `make proto`.
- The current backend provides Ping and an in-memory game session lifecycle,
  including team assignment, lobbies, ship activation, and respawn tracking.
  Session state is lost on restart. Keep authentication and authorization
  pluggable. Persistence is optional. Introduce a backing store only when a
  feature specification defines what must survive a restart, and access it
  through a Go interface.

## Deployment target

Package the Linux backend as a Docker container named `cyclops-api`. Support
hosting on a LAN party machine and within AWS Free Tier constraints. Keep LAN
deployment configuration reproducible and version-controlled, and manage AWS
infrastructure with Terraform. The baseline is a single container with
in-memory state. Any optional backing services must be deployable in Docker
for local development.

## Working in this repository

- Start with the [SpecKit constitution](.specify/memory/constitution.md) for
  project rules and review requirements. See the [Ping spec](specs/001-ping/spec.md)
  and [Game Session Lifecycle spec](specs/002-game-session/spec.md) for feature
  behavior, with plans and quickstarts in their respective directories.
- Treat the [MegaWars manual](dox/megawars_original.md) as historical design
  reference. Use the Daring Cyclops specifications to determine game behavior.
- The server entry point is [`cmd/cyclopsd/`](cmd/cyclopsd/) and its services
  live in [`internal/server/`](internal/server/). The CLI entry point is
  [`cmd/cyclops/`](cmd/cyclops/) with helpers in [`internal/client/`](internal/client/).
  End-to-end CLI and gRPC tests live in [`tests/integration/`](tests/integration/).
- Use Go 1.26 or later and run `go test ./...` to validate changes. Protobuf
  generation requires `protoc`, `protoc-gen-go`, and `protoc-gen-go-grpc`.

For a local smoke test, start the server and run Ping in a second terminal.

```sh
go run ./cmd/cyclopsd -listen 127.0.0.1:50051 -data-dir ./data
go run ./cmd/cyclops ping -server 127.0.0.1:50051
```
