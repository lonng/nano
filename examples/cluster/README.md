# Nano Cluster Example

## Overview

This example demonstrates a multi-node Nano cluster composed of three node types communicating over gRPC:

- **Master (`master`)**: Manages cluster membership, tracks user balances in `TopicService`, serves `/healthz` + `/readyz` + `/stats`, and optionally serves the demo web UI on `http://127.0.0.1:12345/web/`.
- **Chat (`chat`)**: Hosts `RoomService` to sync session UIDs back to the gate (`Session.Sync`) and broadcast chat messages across connected sessions.
- **Gate (`gate`)**: Accepts client TCP, WebSocket, or single-port Hybrid (`--transport=hybrid`) connections (`BindService`), attaches around-style logging middleware and error handlers, and forwards remote calls over gRPC.

## Running with Docker Compose

Start the full `master + chat + gate` cluster with health checks in one command:

```bash
cd examples/cluster
docker compose up --build
```

Inspect live node health and runtime diagnostics:

```bash
curl http://127.0.0.1:18080/stats  # master
curl http://127.0.0.1:18081/stats  # gate
curl http://127.0.0.1:18082/stats  # chat
```

## Running Locally

Build the binary and start each node in its own terminal:

```bash
cd examples/cluster
go build

# 1. Start the master node
./cluster master --health-addr :18080

# 2. Start the chat backend node
./cluster chat --listen "127.0.0.1:34580" --health-addr :18082

# 3. Start the gate node (supports --transport ws|tcp|hybrid)
./cluster gate --listen "127.0.0.1:34570" --gate-address "127.0.0.1:24590" --transport hybrid --node-id 2 --health-addr :18081
```

Open `http://127.0.0.1:12345/web/` in multiple browser tabs to chat across the cluster.
