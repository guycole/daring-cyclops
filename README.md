# daring-cyclops

Daring Cyclops is a Go command-line client and Go gRPC server for a multiplayer
space strategy game inspired by [MegaWars](https://en.wikipedia.org/wiki/MegaWars).

## Run a published image from GHCR

Once a stable release is published, run the following with Docker. Replace
`latest` with a release tag or use an image digest for repeatable deployments.
Private packages require a Docker login to `ghcr.io` with package read access.
Create a host `./data` directory before starting the container. Give
UID 65532 write access on Linux, for example with
`sudo chown 65532:65532 ./data` on a new directory. Use the same
directory for future containers.

```sh
docker run -d --name cyclopsd --pull always --read-only --cap-drop ALL \
  --stop-timeout 90 --mount type=bind,source="$PWD/data",target=/data \
  --security-opt no-new-privileges=true --restart unless-stopped \
  -p 127.0.0.1:50051:50051 ghcr.io/guycole/daring-cyclops:latest
docker exec cyclopsd /cyclops ping
```

Alternatively, download just [compose.yaml](compose.yaml) and run the
following from its directory. Keep the same image setting for future
updates. A full checkout is only needed for local builds.

```sh
export CYCLOPS_IMAGE=ghcr.io/guycole/daring-cyclops:latest
docker compose up --no-build --pull always --detach --wait
docker compose exec -T cyclopsd /cyclops ping
```

### Publishing releases

The [GHCR workflow](.github/workflows/ghcr.yml) runs when you publish a
GitHub release. It tests the release and publishes a single image for Linux
amd64 and arm64 using the repository token. Use Docker-compatible release
tags such as `v0.1.0`. Every release gets its release tag and a commit tag.
Only stable releases update `latest`. Check package visibility before
sharing the image. No publication occurs during local builds.

## Build locally with Docker Compose

Start Docker and run these commands from the repository root. The image
includes the CLI and generated protobuf bindings. Only Docker with Compose
is required on the host.

```sh
unset CYCLOPS_IMAGE
docker compose up --build --detach --wait
docker compose ps
docker compose exec -T cyclopsd /cyclops ping
docker compose exec -T cyclopsd /cyclops session list
```

The server listens on port 50051 in the container. Compose publishes it
on `127.0.0.1:50051` by default. A local CLI can use
`cyclops ping -server 127.0.0.1:50051`. For a trusted LAN, set
`CYCLOPS_BIND` to the host's LAN address and optionally set
`CYCLOPS_PORT` in the environment or a local `.env` file before starting.
The current gRPC service is unauthenticated and unencrypted. Keep it off
the public internet.

The container runs as a non-root user with a read-only filesystem. Its
health check calls the ping RPC. Inspect startup errors with
`docker compose logs cyclopsd`. If the process exits, Docker restarts it
unless it was explicitly stopped. A failed health check alone does not
restart the process.

**Live sessions are in memory.** A restart starts with no live games.
Lifetime profiles and Chronicles survive in the host data directory.
Compose mounts `./data` by default. Set `CYCLOPS_DATA_DIR` to use another
directory. Only one server should write to that directory.

Use `docker compose stop cyclopsd` for a graceful stop. The default
60-second countdown lets existing games continue before the server
records any remaining active games as interrupted. The Compose grace
period defaults to 90 seconds. Increase `CYCLOPS_STOP_GRACE_PERIOD`
if the YAML countdown increases. Use `docker compose down` to stop and
remove the deployment. Back up both record files together with the
server stopped.

## Configure and fly a ship

The server reads YAML once at startup. Omitted settings inherit embedded
defaults. An explicit `galaxy.layout` path is relative to the YAML file.
The `-listen` flag overrides `server.listen`. To tune settings without
rebuilding, mount `./config` read-only at `/config` and pass
`-config /config/cyclops.example.yaml -listen 0.0.0.0:50051` to the container.
Point standalone runs at a writable directory with `-data-dir`, or set both record paths in YAML.

Start a local server with `go run ./cmd/cyclopsd -config config/cyclops.example.yaml -data-dir ./data`.
In another terminal, use the session ID printed by create.

```sh
go run ./cmd/cyclops session create -player Viper
GAME=replace-with-session-id
go run ./cmd/cyclops session activate -session "$GAME" -player Viper
go run ./cmd/cyclops session move -session "$GAME" -player Viper -relative -x 1 -y 0 -request-id flight-1
```

`move` and `impulse` take zero-based x and y coordinates measured from the
lower left. Use `-relative` for offsets. The `gate` command takes no coordinates.
Orders execute sequentially. A client timeout leaves an accepted order in
the queue. Retry promptly with the same arguments and request ID. The server
retains 128 completed results per player and limits pending orders to 64.
Use a fresh ID for each new order or omit the flag to generate one.

### Scan from an active ship

Put flags before the optional direction, x and y radii, and trailing
`W` (WARNING). For example, after activating Viper above, run

```sh
go run ./cmd/cyclops session scan -session "$GAME" -player Viper W
go run ./cmd/cyclops session sr -session "$GAME" -player Viper -short
go run ./cmd/cyclops session sc -session "$GAME" -player Viper RIGHT 8 2 W
go run ./cmd/cyclops session srscan -session "$GAME" -player Viper C -5 -2
```

SCAN (SC) defaults to a radius of ten and SRSCAN (SR) to seven. A single
radius applies on both axes. UP, DOWN, LEFT and RIGHT include the ship's
row or column. CORNER (C) takes signed offsets. Read the x-axis digits
vertically. North is up. Use `-short` for one character per cell.
`!` marks visible empty sectors in potential enemy installation range.
See the [scan legend](specs/013-scan/spec.md#display-and-visibility).

A scan waits behind earlier orders, then consumes no ticks or energy.
Retrying takes a new snapshot. Sensor damage limits both views. Tune
`sensors`, `planets.phaser_range` and `starbases.phaser_range` in YAML.

### Inspect your ship

Use the same session and player as ACTIVATE. The first command gives the
full report. The second shows energy, hull damage and shields. The third
shows only shield control and torpedo tubes.

```sh
go run ./cmd/cyclops session status -session "$GAME" -player Viper
go run ./cmd/cyclops session st -session "$GAME" -player Viper E D SH
go run ./cmd/cyclops session da -session "$GAME" -player Viper SH T
```

`ship-status` and `st` require a player. Plain `status` without a player
still returns the public session roster. The server trusts the supplied
username, so anyone who knows it and the session ID can request that
player's report. Use only with trusted participants.

| Command | Optional fields |
| --- | --- |
| STATUS | C condition, L location, E energy, D hull damage, SH shields, T ammunition, R radio |
| DAMAGE (DA) | W warp, I impulse, T tubes, PH phasers, SH shields, C computer, L life support, RA radio, TR tractor beam, S sensors |

DAMAGE without fields lists all ten devices. Both reports wait for earlier
orders and cost no ticks or energy. A disabled ship can still request them.
Shield charge and effective protection are shown separately. Lowered
shields provide zero protection and retain their charge.

### Dock and resupply

When your ship is next to a friendly planet or starbase, use the
installation's x and y coordinates. Replace 12 and 19 with its position.

```sh
go run ./cmd/cyclops session dock -session "$GAME" -player Viper -x 12 -y 19 -request-id dock-1
```

Docking works at zero ship energy and includes diagonal approaches. It
refills emergency air and draws from the installation's finite energy
reserve. Ship energy comes first, then shield energy, torpedoes and mines.
Each store has a transfer limit and a capacity. A depleted installation
can still accept docking. It regenerates each tick, and a new DOCK can
request another resupply. Use the same request ID and coordinates to retry
after a timeout. Use a fresh request ID for the next resupply.

### Resupply a friendly ship

Use the receiving ship's name for ENERGY. Use a nearby friendly
Flagship's ship name to dock with it. These commands include example
ship names. Both support diagonal adjacency.

```sh
go run ./cmd/cyclops session energy -session "$GAME" -player Viper -to Lazor -units 1000 -request-id rescue-1
go run ./cmd/cyclops session dock -session "$GAME" -player Viper -flagship Lotus -request-id fleet-1
```

A 1,000-unit direct transfer delivers 900 with the default loss. The
server reduces the debit if the sender has less energy or the recipient
has less room. Flagship docking transfers up to 500 ship energy without
loss and draws torpedoes and Miner ammunition from existing fleet
reserves. Use the same request ID and arguments to retry a timed-out
command.

### Fire phasers

Use a ship name or the coordinates shown on a scan. The default shot
uses 200 ship energy. Use `-energy` to set another allowed power.

```sh
cyclops session phaser -session "$GAME" -player Viper -target Dirk -request-id shot-1
cyclops session combat -session "$GAME" -player Viper -after 0
```

If both banks are cooling, the shot waits and rechecks the target when
a bank becomes ready. A queued STATUS runs after the shot. Retry with
the same request ID after a timeout. For new combat events, poll again
with the last event ID reported by the feed. The server retains the
latest 128 resolved shots per session and filters them for each recipient.

### Use shields and photon torpedoes

```sh
cyclops session shields -session "$GAME" -player Viper up
cyclops session shields -session "$GAME" -player Viper down
cyclops session shields -session "$GAME" -player Viper -units -100 transfer
cyclops session torpedoes -session "$GAME" -player Viper -at 12,19 -at 13,19 -request-id burst-1
```

Raising shields costs 100 ship energy by default. Lowering leaves the
stored charge available. TRANSFER moves energy between reserves.
Positive units charge shields and negative units return energy to the
ship.

Each `-at x,y` adds one round to the burst. Ships can evade by moving
before impact, and friendly ships can intercept a round. SCAN shows
rounds currently in flight. The launcher waits through the automatic
reload before its next command. Poll `combat` from another terminal
during the wait to see private incoming warnings, impacts, and misses.

### Lay mines and read combat scores

Activate a Miner to lay a mine. DROP uses impulse to reach the specified
adjacent destination and leaves a mine in the sector the ship departed.
Use `-relative` to provide offsets. You can recover an armed mine by
entering its sector in a Miner. Recovery discards the mine if its stores
are full.

```sh
cyclops session drop-mine -session "$GAME" -player Viper -relative -x 1 -y 0 -request-id mine-1
cyclops session scores -session "$GAME"
```

The scoreboard shows current-session combat totals by player and team.
Damage and destruction show separately. Enemy hits earn points and
friendly hits incur penalties. Points for delayed impacts follow the
initiating player even after that ship is lost.

### Capture and fortify a planet

Use the coordinates of an adjacent planet. CAPTURE allows neutral and
enemy planets. BUILD requires a friendly planet. Both commands wait in
the ship queue. The ship remains vulnerable while the action is pending.

```sh
cyclops session capture -session "$GAME" -player Viper -x 12 -y 19 -request-id capture-1
cyclops session dock -session "$GAME" -player Viper -x 12 -y 19
cyclops session build -session "$GAME" -player Viper -x 12 -y 19 -request-id build-1
```

A completed capture makes the planet available for friendly docking.
Its former defenses may fire once more before the captor's next order.
Four BUILD commands fortify a planet. The fifth converts it into a
starbase if the team has a slot. Use a new request ID for each BUILD and
the same ID when retrying a timed-out command. The `scores` command
includes capture and construction points.

### Acheron encounters

Acheron is enabled by default. Its first spawn check occurs 15 ticks after
the game starts, and it can hunt either team without occupying a player
slot. Nearby ships receive a private, location-free activity warning
through `session combat`. Acheron appears in scans when it uncloaks.
Torpedoes can intercept it while it is cloaked. The scoreboard lists
its points separately.

To create a game without Acheron, run

```sh
cyclops session create -player Viper -acheron=false
```

### Listen, send a message, or call for help

Start a live listener for the receiving player in a separate terminal.

```sh
cyclops session radio -session "$GAME" -player Viper listen
```

Once the listener is ready, active players can send TELL or DISTRESS.

```sh
cyclops session tell -session "$GAME" -player Lazor 'FRIENDLY;I can bring energy.'
cyclops session distress -session "$GAME" -player Lazor
cyclops session radio -session "$GAME" -player Viper gag Lazor
cyclops session radio -session "$GAME" -player Viper off
```

TELL is private and crosses the Void without location metadata. The CLI
escapes terminal control characters in received text. Only eligible
teammates receive a DISTRESS snapshot, even when the sender has zero
energy. GAG filters TELL. RADIO OFF also suppresses incoming DISTRESS.
Combat alerts stay on their own feed.

Messages are live only. Reconnecting starts a fresh listener without
replay. An explicit TELL to `ACHERON` can draw a private reply. Neither
the reply nor the command result reveals a position.

### Read team intelligence

Use LIST as an active player to read your team's discoveries and
friendly ship reports. Ordinary `session list` still shows available
games.

```sh
cyclops session list -session "$GAME" -player Viper PLANETS BASES
cyclops session list -session "$GAME" -player Viper -side neutral PLANETS
cyclops session list -session "$GAME" -player Viper -closest SHIPS
cyclops session summary -session "$GAME" -player Viper
cyclops session list -session "$GAME" -player Viper SUMMARY
```

PLANETS and BASES show current ownership at known locations. Use
`-at x,y` for one installation or `-distance` for nearby results.
Local friendly ship reports work with the radios off. Remote reports
require both radios to be available. SUMMARY includes visible forces
outside scanner range without discovering their locations. LIST SUMMARY
combines the two views from the same tick.

### Read lifetime records

```sh
cyclops session honor-roll
cyclops session chronicles -limit 10
```

The Honor Roll uses each player's best completed score per side.
Automated players can declare `-bot` on CREATE or JOIN. The marker
belongs to the recorded game. Earned rank survives penalties and
affects the next activation. Cadets launch in Trainers.

## Local development requirements

- Go 1.26+
- `protoc`
- `protoc-gen-go`
- `protoc-gen-go-grpc`

## Generate protobuf code

```bash
source ~/.bash_aliases
make proto
```

## Run tests

```bash
go test ./...
```

## Start the server without Docker

```bash
go run ./cmd/cyclopsd -listen 127.0.0.1:50051 -data-dir ./data
```

## Ping the server

```bash
go run ./cmd/cyclops ping -server 127.0.0.1:50051
```

Example output:

```text
Server Version: dev
Server Time: 2026-06-15T12:34:56Z
```
