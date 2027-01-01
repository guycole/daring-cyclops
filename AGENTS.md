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

```sh
go run ./cmd/cyclopsd -listen 127.0.0.1:50051
go run ./cmd/cyclops ping -server 127.0.0.1:50051
```
