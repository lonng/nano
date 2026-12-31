# Nano Cluster Example

## Overview

This example demonstrates a multi-node Nano cluster composed of three node types communicating over gRPC:

- **Master (`master`)**: Manages cluster membership, tracks user balances in `TopicService`, and serves the demo web UI on `http://127.0.0.1:12345/web/`.
- **Chat (`chat`)**: Hosts `RoomService` to broadcast messages to connected room members.
- **Gate (`gate`)**: Accepts client WebSocket connections (`BindService`) and forwards requests to the master and chat nodes.

## Running the Example

Build the binary and start each node in its own terminal:

```bash
cd examples/cluster
go build

# 1. Start the master node
./cluster master

# 2. Start the chat backend node
./cluster chat --listen "127.0.0.1:34580"

# 3. Start the gate node
./cluster gate --listen "127.0.0.1:34570" --gate-address "127.0.0.1:34590"
```

Open `http://127.0.0.1:12345/web/` in multiple browser tabs to chat across the cluster.
