# daring-cyclops

Daring Cyclops is a Go command-line client and Go gRPC server for a multiplayer
space strategy game inspired by [MegaWars](https://en.wikipedia.org/wiki/MegaWars).

## Run a published image from GHCR

Once a stable release is published, run the following with Docker. Replace
`latest` with a release tag or use an image digest for repeatable deployments.
Private packages require a Docker login to `ghcr.io` with package read access.

```sh
docker run -d --name cyclopsd --pull always --read-only --cap-drop ALL \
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

**Sessions live in memory.** A restart, upgrade, or shutdown loses active
games. Finish games before replacing the container. Rebuild with the
startup command above after changing source or `config/galaxy.yaml`, which
is embedded at build time. To roll back, rebuild from a known good revision.
To stop and remove the deployment, run `docker compose down`.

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
go run ./cmd/cyclopsd -listen 127.0.0.1:50051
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
