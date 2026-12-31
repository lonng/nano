# Nano Custom Remote Routing Example

## Overview

This example demonstrates how to configure a deterministic backend routing strategy with `nano.WithCustomerRemoteServiceRoute`.

When multiple `ChatRoomService` instances join the cluster, the gate node hashes each session's UID modulo the number of available chat nodes (`session.UID() % len(members)`) so users are deterministically sharded across backend rooms.

## Running the Example

Build the binary and start a master node, two chat backend nodes, and one gate node:

```bash
cd examples/customerroute
go build

# 1. Start the master node
./customerroute master

# 2. Start two chat backend shards
./customerroute chat --listen "127.0.0.1:34580"
./customerroute chat --listen "127.0.0.1:34581"

# 3. Start the gate node with custom routing
./customerroute gate --listen "127.0.0.1:34570" --gate-address "127.0.0.1:34590"
```

Open `http://127.0.0.1:12345/web/` in four separate browser tabs and send messages. Clients routed to the same `ChatRoomService` backend will exchange messages with one another.
