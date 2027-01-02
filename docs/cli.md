---
title: Nano CLI
description: "Scaffold unified or multi-node Nano projects, generate components and cluster nodes, orchestrate local topologies with hot reload, and inspect live /stats with the Cobra-powered nano CLI."
group: start
order: 15
---

# Nano CLI (`nano`)

The official **`nano`** command-line tool lives inside `github.com/nano-ecosystem/nano` (`cmd/nano`) and is built on **[Cobra](https://github.com/spf13/cobra)** (`spf13/cobra`). It streamlines scaffolding new projects, adding components and cluster nodes (`unified`, `seed`, `edge`, `domain`), compiling `.proto` files, running multi-node topologies locally with hot reload, inspecting live `/healthz`, `/readyz`, and `/stats` endpoints, and generating shell completions.

## Installation

### Using `go install` (Recommended)

Requires Go 1.26 or later:

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano version
```

### Prebuilt Binaries

Every tagged release (`v0.11.0` and later) publishes prebuilt archives and SHA-256 `checksums.txt` for `darwin`, `linux`, and `windows` (`amd64` and `arm64`) on [GitHub Releases](https://github.com/nano-ecosystem/nano/releases).

For releases with `provenance.sigstore.json`, verify the downloaded archive **before unpacking**. Replace the example tag and platform with yours. Stop if verification fails. Versions 0.11 and 0.12 have checksums only; these check integrity, not who built the archive.

```bash
tag=vX.Y.Z
gh attestation verify "nano_${tag}_linux_amd64.tar.gz" \
  -R nano-ecosystem/nano --bundle provenance.sigstore.json \
  --signer-workflow nano-ecosystem/nano/.github/workflows/release.yml \
  --source-ref "refs/tags/$tag"
```

### From Source

```bash
git clone https://github.com/nano-ecosystem/nano.git
cd nano
make cli          # builds ./bin/nano
make cli-install  # installs into $GOBIN / $GOPATH/bin
```

## Check a generated project

With Go 1.26+ and the CLI installed, run this in a new directory. To review a change to the room join handler, read [nano-app-dev](https://nanogg.dev/skills/nano-app-dev.md) yourself or give the guide to an AI assistant. Add an assertion to `TestRoomJoinAndMessage` and rerun the tests. The [guide index](https://nanogg.dev/llms.txt) is for development; Nano does not host models or implement game AI.

```bash
nano init arena --template unified -m example.com/arena
cd arena
go mod tidy
go test ./...
```

## Quick Workflow

```bash
# 1. Verify local Go, protoc, and Docker tooling
nano doctor

# 2. Scaffold a multi-node cluster project (Seed + Edge + Room domain)
nano init --template cluster --module github.com/acme/mygame mygame
cd mygame
go mod tidy

# 3. Generate a new component and add another domain or edge node
nano add component inventory
nano add node --role domain chat
nano add node --role edge edge-2

# 4. Run the entire local topology with readiness gating and hot reload
nano dev

# 5. In another terminal, inspect live health, roles, sessions, and queue depth
nano stats --watch 2s
```

> [!TIP]
> Built on Cobra (`spf13/cobra`), `nano` supports POSIX-style short flags (`-t`, `-m`, `-r`, `-f`, `-w`), flags in any position (`nano init mygame -t cluster -m github.com/acme/mygame`), per-command `--help`, and shell autocompletion via `nano completion bash|zsh|fish|powershell`.

## Commands Reference

| Command | Purpose |
| --- | --- |
| `nano init [flags] <dir>` | Scaffold a new Nano project from a built-in or custom template |
| `nano template list` / `export` | List embedded templates or export one for local customization |
| `nano add component [flags] <Name>` | Generate a Nano component (`component.Base` + 3-arg handler + `nanotest` unit test) |
| `nano add node [flags] <name>` | Add a `seed`, `edge`, or `domain` entrypoint and update `nano.yaml` |
| `nano dev [flags]` | Build and run the `nano.yaml` topology locally with `/readyz` gating and hot reload |
| `nano stats [flags] [addr...]` | Poll `/healthz`, `/readyz`, and `/stats` across `nano.yaml` nodes or explicit addresses |
| `nano proto [flags]` | Compile `.proto` definitions via `protoc` (`protoc-gen-go` + optional `protoc-gen-go-grpc`) |
| `nano doctor [--json]` | Check Go version, `protoc` plugins, Docker Compose, and `nano.yaml` validity |
| `nano version [--json]` | Print CLI version, Go runtime, platform, commit, and build timestamp |
| `nano completion <shell>` | Generate autocompletion scripts for `bash`, `zsh`, `fish`, or `powershell` |

---

## Scaffolding Projects (`nano init` & `nano template`)

Nano ships with three embedded, CI-verified templates:

| Template | Mode | What You Get |
| --- | --- | --- |
| `unified` (default) | `unified` | Single-process **Unified** Hybrid TCP + WebSocket node with `nano.WithCodec`, `component.SessionCloser`, logging middleware, unified error handler, `/healthz`/`/readyz`/`/stats`, `nano.yaml`, `AGENTS.md`, and `nanotest`-based unit tests |
| `cluster` | `cluster` | Multi-node **Seed + Edge + Room domain** topology with unique edge `node_id`, automatic dirty-session sync, `component.SessionCloser`, `nano.yaml`, `Dockerfile`, `docker-compose.yml`, and `nanotest`-based unit tests |
| `ws-chat` | `unified` | Minimal WebSocket chat Unified node (`nano.WithComponent` + `codec.JSON()`) with an embedded browser debug client and `nanotest` tests |

### Common Flags

```bash
nano init --template unified --module github.com/acme/chat ./chat
nano init --template cluster --serializer protobuf ./rpg-cluster
nano init --template ws-chat --no-ai ./quick-demo
```

- `--template <name>`: Built-in template (`unified`, `cluster`, `ws-chat`).
- `--module <path>`: Go module path written to `go.mod` and `nano.yaml` (defaults to the directory name).
- `--serializer <json|protobuf>`: Default payload codec wired via `nano.WithCodec(codec.JSON())` or `nano.WithCodec(codec.Protobuf())` (`json` by default in scaffolded projects).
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

Every project created by `nano init` includes a `nano.yaml` file describing its runnable nodes, roles, dependencies, ports, and Snowflake edge IDs:

```yaml
name: mygame
module: github.com/acme/mygame
mode: cluster
serializer: json

nodes:
  - name: seed
    role: seed
    cmd: ./cmd/seed
    service_addr: 127.0.0.1:24560
    health_addr: 127.0.0.1:28080
  - name: room-1
    role: domain
    cmd: ./cmd/room
    depends_on: [seed]
    service_addr: 127.0.0.1:24562
    health_addr: 127.0.0.1:28082
  - name: edge-1
    role: edge
    cmd: ./cmd/edge
    depends_on: [seed, room-1]
    node_id: 1
    service_addr: 127.0.0.1:24561
    client_addr: 127.0.0.1:24590
    health_addr: 127.0.0.1:28081
```

`nano` validates `nano.yaml` automatically before starting or mutating topologies:
- Rejects duplicate node names, duplicate edge `node_id` values, and colliding listen addresses (`service_addr`, `client_addr`, `health_addr`).
- Detects cycles or unknown references in `depends_on`.
- Computes deterministic topological startup order (`seed` -> `domain` -> `edge`) and graceful shutdown order (`edge`/`unified` -> `domain` -> `seed`).

---

## Generating Components, Nodes & Protobufs

### `nano add component`

Generates a ready-to-register component embedding `component.Base` with canonical 3-argument handlers alongside a `nanotest`-based unit test (`nanotest.NewSession` and `nanotest.NewRequestContext`):

```bash
nano add component MatchMaker
# Creates:
#   internal/service/match_maker.go
#   internal/service/match_maker_test.go
```

Optional flags: `--dir <path>` (default `internal/service`), `--pkg <name>`, `--force`.

### `nano add node`

Generates `cmd/<name>/main.go` (wired with `nano.WithCodec`, `nano.WithRegistry`, and `nano.WithNodeID` for edges) and appends the node to `nano.yaml` with non-conflicting ports, appropriate `depends_on`, and an automatically incremented Snowflake `node_id` for edge nodes:

```bash
nano add node --role domain chat
nano add node --role edge edge-2
```

Valid roles are `seed`, `edge`, and `domain` (default `domain`).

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
2. Starts each node in `depends_on` order and injects environment variables (`NANO_NODE_NAME`, `NANO_NODE_ROLE`, `NANO_LABEL`, `NANO_SERVICE_ADDR`, `NANO_CLIENT_ADDR`, `NANO_HEALTH_ADDR`, `NANO_SEED_ADDR`, `NANO_NODE_ID`, plus any explicit `env:` overrides in `nano.yaml`).
3. Polls each node's `http://<health_addr>/readyz` endpoint until it returns HTTP `200` before starting dependent nodes.
4. Multiplexes all stdout/stderr streams with color-coded `[node-name]` prefixes (disable with `--no-color` or `NO_COLOR=1`).
5. Watches `.go`, `go.mod`, `go.sum`, and `nano.yaml` for edits, debounces rapid saves, rebuilds, and cleanly restarts the topology (keeping the watcher alive if a transient compile error occurs).
6. On `Ctrl+C` (`SIGINT`/`SIGTERM`), drains and stops nodes in graceful order (`edge`/`unified` -> `domain` -> `seed`).

Useful flags:
- `--no-watch`: Disable file watching and hot reload.
- `--only seed,edge-1`: Run a subset of nodes from `nano.yaml`. Omit the flag to run every node. An explicit empty list (for example, `--only ", ,"`) is rejected before any node is built.
- `--poll 500ms`: Adjust the file-watcher polling interval.
- `--ready-timeout 30s`: Adjust the per-node `/readyz` readiness wait timeout.
- `--docker`: Delegate topology execution to `docker compose up --build`.

### `nano dev --mtls` (v0.13+)

Use the v0.13 cluster template and matching runtime on Linux or macOS. For an older project, migrate the generated entrypoints and ignore files first. Use one Seed and loopback addresses only, without `--docker`, `--only`, command arguments or `NANO_*` overrides.

```bash
nano init arena --template cluster -m example.com/arena
cd arena
go mod tidy
nano dev --mtls
```

The CLI reuses a project CA (30 days) and distinct node keys (24-hour certificates) under `.nano/mtls/`. Restart to renew leaves within one hour of expiry or issue credentials after `nano add node`. To replace the CA, stop all nodes and run `nano dev --mtls --mtls-reset`. Old key directories are not overwritten. Keep `.nano/` out of Git and Docker; do not deploy it or trust the CA system-wide. Local processes under the same account are not isolated.

`-nano-mtls` → `NANO_CLUSTER_CA_FILE`, `NANO_CLUSTER_CERT_FILE`, `NANO_CLUSTER_KEY_FILE` · [gRPC mTLS](./transports_and_security.md)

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

# Query remote or ad-hoc nodes without a nano.yaml (live role read from /stats)
nano stats 127.0.0.1:28080 127.0.0.1:28081 127.0.0.1:28082
```

Example table output:

```text
NODE    ROLE    ADDR             STATUS  CONNS  SESSIONS  QUEUE  MEMBERS  SERVICES
seed    seed    127.0.0.1:28080  ready   0      0         0      3        -
room-1  domain  127.0.0.1:28082  ready   2      42        0      3        room
edge-1  edge    127.0.0.1:28081  ready   42     42        0      3        -
```

In single-shot mode (without `--watch`), `nano stats` exits `0` only when every target node is reachable, healthy, and ready—making it easy to embed in deployment and CI smoke checks.

## Next Steps

- Read [Getting Started](./get_started.md) to dive deeper into components, 3-argument handlers, sessions, and groups.
- Read [Design Patterns](./design_patterns.md) to learn 4-tier scheduling, `scheduler.Async`/`Result`, `scheduler.Actor`, and location-transparent `Session.Call`.
- Read [Distributed Clustering](./clustering.md) to configure sharding, `Session.Call`, auto dirty sync (`Session.SyncIfDirty` / `Session.Sync`), and pluggable `cluster.Discovery`.
- Read [Observability & Operations](./observability_and_operations.md) for Kubernetes probes and containerized E2E testing.
