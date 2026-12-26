# Daring Cyclops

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
go run ./cmd/cyclopsd -listen 127.0.0.1:50051
go run ./cmd/cyclops ping -server 127.0.0.1:50051
```
