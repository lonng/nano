---
title: Nano CLI
description: "Scaffold standalone or multi-node Nano projects, generate components and cluster nodes, orchestrate local topologies with hot reload, and inspect live /stats with the zero-dependency nano CLI."
group: start
order: 15
---

# Nano CLI (`nano`)

The official **`nano`** command-line tool lives inside `github.com/nano-ecosystem/nano` (`cmd/nano`) with **zero external dependencies**. It streamlines scaffolding new projects, adding components and cluster nodes, compiling `.proto` files, running multi-node topologies locally with hot reload, and inspecting live `/healthz`, `/readyz`, and `/stats` endpoints.

## Installation

### Using `go install` (Recommended)

Requires Go 1.26 or later:

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano version
```

### Prebuilt Binaries

Every tagged release (`v0.11.0` and later) publishes prebuilt archives and SHA-256 `checksums.txt` for `darwin`, `linux`, and `windows` (`amd64` and `arm64`) on [GitHub Releases](https://github.com/nano-ecosystem/nano/releases).

### From Source

```bash
git clone https://github.com/nano-ecosystem/nano.git
cd nano
make cli          # builds ./bin/nano
make cli-install  # installs into $GOBIN / $GOPATH/bin
```

## Quick Workflow

```bash
# 1. Verify local Go, protoc, and Docker tooling
nano doctor

# 2. Scaffold a multi-node cluster project (Coordinator + Gate + Room)
nano init --template cluster --module github.com/acme/mygame mygame
cd mygame
go mod tidy

# 3. Generate a new component and add another backend or gate node
nano add component inventory
nano add node --role backend chat
nano add node --role gate gate-2

# 4. Run the entire local topology with readiness gating and hot reload
nano dev

# 5. In another terminal, inspect live health, sessions, and queue depth
nano stats --watch 2s
```

> [!NOTE]
> `nano` uses Go's standard `flag` parser, so pass flags **before** positional arguments (for example, `nano init --template cluster mygame` and `nano add node --role gate gate-2`).

## Commands Reference

| Command | Purpose |
| --- | --- |
| `nano init [flags] <dir>` | Scaffold a new Nano project from a built-in or custom template |
| `nano template list` / `export` | List embedded templates or export one for local customization |
| `nano add component [flags] <Name>` | Generate a Nano component (`component.Base` + handler + unit test) |
| `nano add node [flags] <name>` | Add a `coordinator`, `gate`, or `backend` entrypoint and update `nano.yaml` |
| `nano dev [flags]` | Build and run the `nano.yaml` topology locally with `/readyz` gating and hot reload |
| `nano stats [flags] [addr...]` | Poll `/healthz`, `/readyz`, and `/stats` across `nano.yaml` nodes or explicit addresses |
| `nano proto [flags]` | Compile `.proto` definitions via `protoc` (`protoc-gen-go` + optional `protoc-gen-go-grpc`) |
| `nano doctor [--json]` | Check Go version, `protoc` plugins, Docker Compose, and `nano.yaml` validity |
| `nano version [--json]` | Print CLI version, Go runtime, platform, commit, and build timestamp |

---

## Scaffolding Projects (`nano init` & `nano template`)

Nano ships with three embedded, CI-verified templates:

| Template | Mode | What You Get |
| --- | --- | --- |
| `standalone` (default) | `standalone` | Hybrid TCP + WebSocket server, logging middleware, unified error handler, `/healthz`/`/readyz`/`/stats`, `nano.yaml`, `AGENTS.md`, and `mock`-based unit tests |
| `cluster` | `cluster` | Multi-node **Coordinator + Gate + Room** topology with unique gate `node_id`, `Session.Sync`, `nano.yaml`, `Dockerfile`, `docker-compose.yml`, and unit tests |
| `ws-chat` | `standalone` | Minimal WebSocket chat server with an embedded browser debug client |

### Common Flags

```bash
nano init --template standalone --module github.com/acme/chat ./chat
nano init --template cluster --serializer protobuf ./rpg-cluster
nano init --template ws-chat --no-ai ./quick-demo
```

- `--template <name>`: Built-in template (`standalone`, `cluster`, `ws-chat`).
- `--module <path>`: Go module path written to `go.mod` and `nano.yaml` (defaults to the directory name).
- `--serializer <json|protobuf>`: Default payload serializer (`json` by default).
- `--no-ai`: Skip generating a project-level `AGENTS.md`.
- `--template-dir <path>`: Render from a custom local template directory instead of a built-in template.
- `--force`: Allow scaffolding into a non-empty directory.

### Customizing Templates

Export any built-in template to customize it for your studio or team:

```bash
nano template list
nano template export cluster ./my-studio-template
# Edit files inside ./my-studio-template, then scaffold from it:
nano init --template-dir ./my-studio-template --module github.com/acme/arena ./arena
```

---

## Declarative Topology Manifest (`nano.yaml`)

Every project created by `nano init` includes a `nano.yaml` file describing its runnable nodes, dependencies, ports, and Snowflake gate IDs:

```yaml
name: mygame
module: github.com/acme/mygame
mode: cluster
serializer: json

nodes:
  - name: coordinator
    role: coordinator
    cmd: ./cmd/coordinator
    service_addr: 127.0.0.1:34560
    health_addr: 127.0.0.1:28080
  - name: room-1
    role: backend
    cmd: ./cmd/room
    depends_on: [coordinator]
    service_addr: 127.0.0.1:34562
    health_addr: 127.0.0.1:28082
  - name: gate-1
    role: gate
    cmd: ./cmd/gate
    depends_on: [coordinator, room-1]
    node_id: 1
    service_addr: 127.0.0.1:34561
    client_addr: 127.0.0.1:24590
    health_addr: 127.0.0.1:28081
```

`nano` validates `nano.yaml` automatically before starting or mutating topologies:
- Rejects duplicate node names, duplicate gate `node_id` values, and colliding listen addresses (`service_addr`, `client_addr`, `health_addr`).
- Detects cycles or unknown references in `depends_on`.
- Computes deterministic topological startup order (`coordinator` -> `backend` -> `gate`) and graceful shutdown order (`gate`/`standalone` -> `backend` -> `coordinator`).

---

## Generating Components, Nodes & Protobufs

### `nano add component`

Generates a ready-to-register component embedding `component.Base` alongside a `mock.NewNetworkEntity` unit test:

```bash
nano add component MatchMaker
# Creates:
#   internal/service/match_maker.go
#   internal/service/match_maker_test.go
```

Optional flags: `--dir <path>` (default `internal/service`), `--pkg <name>`, `--force`.

### `nano add node`

Generates `cmd/<name>/main.go` and appends the node to `nano.yaml` with non-conflicting ports, appropriate `depends_on`, and an automatically incremented Snowflake `node_id` for gates:

```bash
nano add node --role backend chat
nano add node --role gate gate-2
```

Valid roles are `coordinator`, `gate`, and `backend`.

### `nano proto`

Discovers `.proto` files under `--dir` (default `proto`) and compiles them with `protoc`:

```bash
nano proto --dir proto --out . --grpc
```

Run `nano doctor` first if `protoc`, `protoc-gen-go`, or `protoc-gen-go-grpc` is missing from your `PATH`.

---

## Local Multi-Node Orchestration (`nano dev`)

`nano dev` compiles and launches every node in `nano.yaml` in topological order:

```bash
nano dev
```

What `nano dev` does automatically:
1. Builds each node binary into `.nano/bin/<node-name>`.
2. Starts each node in `depends_on` order and injects environment variables (`NANO_NODE_NAME`, `NANO_NODE_ROLE`, `NANO_LABEL`, `NANO_SERVICE_ADDR`, `NANO_CLIENT_ADDR`, `NANO_HEALTH_ADDR`, `NANO_COORDINATOR_ADDR`, `NANO_NODE_ID`, plus any explicit `env:` overrides in `nano.yaml`).
3. Polls each node's `http://<health_addr>/readyz` endpoint until it returns HTTP `200` before starting dependent nodes.
4. Multiplexes all stdout/stderr streams with color-coded `[node-name]` prefixes (disable with `--no-color` or `NO_COLOR=1`).
5. Watches `.go`, `go.mod`, `go.sum`, and `nano.yaml` for edits, debounces rapid saves, rebuilds, and cleanly restarts the topology (keeping the watcher alive if a transient compile error occurs).
6. On `Ctrl+C` (`SIGINT`/`SIGTERM`), drains and stops nodes in graceful order (`gate` -> `backend` -> `coordinator`).

Useful flags:
- `--no-watch`: Disable file watching and hot reload.
- `--only coordinator,gate-1`: Run a subset of nodes from `nano.yaml`.
- `--poll 500ms`: Adjust the file-watcher polling interval.
- `--ready-timeout 30s`: Adjust the per-node `/readyz` readiness wait timeout.
- `--docker`: Delegate topology execution to `docker compose up --build`.

---

## Live Topology Diagnostics (`nano stats`)

Query `/healthz`, `/readyz`, and `/stats` concurrently across every node in `nano.yaml` (or explicit addresses):

```bash
# Discover all health_addr endpoints from nano.yaml
nano stats

# Poll continuously every 2 seconds
nano stats --watch 2s

# Emit structured JSON (or NDJSON when combined with --watch)
nano stats --json
nano stats --watch 2s --json

# Query remote or ad-hoc nodes without a nano.yaml
nano stats 127.0.0.1:28080 127.0.0.1:28081 127.0.0.1:28082
```

Example table output:

```text
NODE         ROLE         ADDR             STATUS  CONNS  SESSIONS  QUEUE  MEMBERS  SERVICES
coordinator  coordinator  127.0.0.1:28080  ready   0      0         0      3        -
room-1       backend      127.0.0.1:28082  ready   2      42        0      3        room
gate-1       gate         127.0.0.1:28081  ready   42     42        0      3        gate
```

In single-shot mode (without `--watch`), `nano stats` exits `0` only when every target node is reachable, healthy, and ready—making it easy to embed in deployment and CI smoke checks.

## Next Steps

- Read [Getting Started](./get_started.md) to dive deeper into components, handlers, sessions, and groups.
- Read [Distributed Clustering](./clustering.md) to configure sharding, `Session.Call`, `Session.Sync`, and pluggable `cluster.Discovery`.
- Read [Observability & Operations](./observability_and_operations.md) for Kubernetes probes and containerized E2E testing.
