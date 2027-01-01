# Nano Custom Remote Routing Example

## Overview

This example demonstrates how to configure a deterministic domain sharding strategy with `nano.WithRemoteServiceRoute`.

When multiple `ChatRoomService` domain nodes join the cluster, the edge node hashes each session's UID modulo the number of available chat nodes (`session.UID() % len(members)`) so users are deterministically sharded across domain room shards.

## Running the Example

Build the binary and start a seed node, two chat domain shards, and one edge node:

```bash
cd examples/customerroute
go build

# 1. Start the seed node
./customerroute seed

# 2. Start two chat domain shards
./customerroute chat --listen "127.0.0.1:34580"
./customerroute chat --listen "127.0.0.1:34581"

# 3. Start the edge node with custom routing
./customerroute edge --listen "127.0.0.1:34570" --client-addr "127.0.0.1:34590"
```

Open `http://127.0.0.1:12345/web/` in four separate browser tabs and send messages. Clients routed to the same `ChatRoomService` domain shard will exchange messages with one another.
