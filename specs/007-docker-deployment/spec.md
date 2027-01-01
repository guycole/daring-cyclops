# Docker deployment

## Scope

Package the Linux gRPC server and CLI in one image. Docker Compose runs
one server for multiple independent games. Clients may run on the host,
inside the container, or on a trusted LAN. The separate MCP project can
connect using the same endpoint.

## Acceptance scenarios

1. From a checkout with Docker and Compose installed, run
   `docker compose up --build --detach --wait`. The service reaches healthy
   without host Go tools, generated local binaries, or a host source mount.
2. Run `docker compose exec -T cyclopsd /cyclops ping`. Verify a version and
   server time. From a host with a built CLI, ping the published address
   and confirm the same version. Session listing succeeds on both paths.
3. In an isolated test deployment, create a game. Verify that another CLI
   process lists it. Recreate the server and verify that the game is gone.
   Do not run the restart test against live sessions.
4. Override the host port. The container still listens on 50051 and its
   health check continues to work independently of host port selection.

## Requirements

- **FR-001** Compile the two Go commands for Linux in a separate build
  stage. Package only the binaries in the runtime image. Include the
  standard galaxy layout through the existing Go embed directive.
- **FR-002** Run the server as a non-root user. Compose must drop Linux
  capabilities, prevent privilege escalation, and use a read-only root.
- **FR-003** Publish only the gRPC port, on loopback by default. Allow
  explicit selection of the host interface and port.
- **FR-004** Check health with a bounded, read-only ping. Expose process
  logs through Docker and restart the service unless manually stopped.
- **FR-005** Document restart data loss and rebuild procedures in the
  [deployment guide](../../README.md#deploy-with-docker-compose).
- **FR-006** When [player records](../016-scoring/spec.md#persistent-player-records)
  are implemented, bind-mount a writable host directory for flat files.
  Keep the root filesystem read-only and use no database. Verify that a
  replacement container using the same directory retains profiles and
  completed-game statistics. Live sessions still end on restart.
- **FR-007** On a graceful container stop, follow the
  [administrative countdown](../017-server-shutdown/spec.md) before applying [session shutdown rules](../002-game-session/spec.md#game-duration-and-server-shutdown)
  and flush pending profile and game-history writes before exit. After
  abrupt termination, rely on the last successfully saved records.
  Do not infer a game outcome from missing live state.

Cloud infrastructure and public ingress are outside this deployment. Do not expose the current plaintext endpoint to the internet.
