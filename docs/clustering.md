---
title: Distributed Clustering
description: "Scale Nano horizontally across Coordinator, Gate, and Backend nodes with gRPC routing, Session.Call, Session.Sync, custom sharding, and pluggable service discovery."
group: production
order: 10
---

# Distributed Clustering

Nano scales from a single standalone server to a multi-node distributed cluster without rewriting component handlers. Client connections terminate on **Gate** nodes, while gameplay and domain services run on horizontally scalable **Backend** nodes connected over gRPC.

![Nano Architecture](../media/architecture.svg)

## Node Roles

| Role | Configuration | Responsibility |
| --- | --- | --- |
| **Coordinator** | `nano.WithCoordinator()` | Maintains cluster membership, broadcasts `NewMember` / `DelMember` updates, monitors peer heartbeats (`4 * Heartbeat` eviction), and automatically re-registers peers after a coordinator restart. |
| **Gate** | `nano.WithAdvertiseAddr(coordinator)` + `nano.WithClientAddr(addr)` | Terminates TCP, TLS, WebSocket, or Hybrid client connections, runs handshakes/heartbeats, assigns Snowflake session IDs, and forwards remote routes to backend nodes over gRPC. |
| **Backend** | `nano.WithAdvertiseAddr(coordinator)` (no `ClientAddr`) | Hosts stateful or stateless domain components (`Room`, `Match`, `Inventory`, `Chat`) and replies/pushes back to clients transparently through the originating gate node. |

> [!IMPORTANT]
> When running multiple Gate nodes, assign every gate a unique Snowflake node ID via `nano.WithNodeID(id)` to guarantee globally unique session IDs across the cluster.

## Minimal Cluster Setup

> [!TIP]
> You can scaffold a complete Coordinator + Gate + Room cluster with `nano.yaml` and Docker Compose using [`nano init --template cluster`](./cli.md) and run all nodes locally with `nano dev`.

```go
// 1. Coordinator node
nano.Listen("coordinator:34567",
	nano.WithCoordinator(),
	nano.WithLabel("coordinator"),
	nano.WithHealthAddr(":18080"),
)

// 2. Backend node (hosts "room" component)
nano.Listen("room-1:34580",
	nano.WithAdvertiseAddr("coordinator:34567", 500*time.Millisecond),
	nano.WithLabel("room-1"),
	nano.WithComponents(roomComponents),
	nano.WithHealthAddr(":18082"),
)

// 3. Gate node (terminates client connections on :24590)
nano.Listen("gate-1:34570",
	nano.WithAdvertiseAddr("coordinator:34567", 500*time.Millisecond),
	nano.WithClientAddr(":24590"),
	nano.WithHybridTransport(true),
	nano.WithNodeID(11),
	nano.WithLabel("gate-1"),
	nano.WithComponents(gateComponents),
	nano.WithHealthAddr(":18081"),
)
```

## Authentic Session Mirroring & `Session.Sync()`

When a Gate forwards a client request or notification to a Backend node, Nano mirrors the client's authentic identity on the backend `*session.Session`:

- `s.ID()` matches the Gate's Snowflake session ID.
- `s.UID()` reflects the bound user ID.
- `s.RemoteAddr()` reports the real client network address (not `0.0.0.0:0`).

If a Backend node binds a UID (`s.Bind(uid)`) or updates session key-value state (`s.Set("tier", "vip")`) that must persist back to the originating Gate node, call **`s.Sync()`**:

```go
func (r *Room) Join(s *session.Session, req *JoinReq) error {
	if err := s.Bind(req.UID); err != nil {
		return err
	}
	s.Set("room", req.Room)
	if err := s.Sync(); err != nil {
		return err
	}
	return s.Response(&JoinResp{UID: s.UID()})
}
```

## Session-Scoped Inter-Service RPC: `Session.Call` vs. `Session.RPC`

All inter-node calls in Nano remain anchored to a `*session.Session`, preserving user ownership, routing affinity, and lifecycle cleanup:

### Synchronous Request-Response (`s.Call`)

Use `s.Call(ctx, route, req, &resp)` when you need a typed response or structured remote error from another service (Gate -> Backend or Backend -> Backend):

```go
var resp ComputeResp
err := s.Call(ctx, "room.Compute", &ComputeReq{Text: "ping"}, &resp)
if err != nil {
	return err // surfaces routing errors, RPC timeouts, and remote handler errors
}
```

### Fire-and-Forget Notification (`s.RPC`)

Use `s.RPC(route, payload)` for asynchronous notifications that do not return a response payload. Routing and transport errors are returned directly to the caller:

```go
if err := s.RPC("audit.RecordLogin", &LoginEvent{UID: s.UID()}); err != nil {
	log.Printf("audit RPC failed: %v", err)
}
```

All inter-node gRPC calls honor the deadline configured via `nano.WithRPCTimeout` (default `10s`).

## Sticky Routing & Custom Sharding

Once a session communicates with a backend instance for a given service name, Nano records that binding in `s.Router()` so subsequent requests stick to the same stateful instance.

To implement deterministic sharding (for example, hashing by `s.UID()` or match ID across multiple `room` shards), register `nano.WithRemoteServiceRoute`:

```go
nano.WithRemoteServiceRoute(func(
	service string,
	s *session.Session,
	members []*clusterpb.MemberInfo,
) *clusterpb.MemberInfo {
	if len(members) == 0 {
		return nil
	}
	sorted := append([]*clusterpb.MemberInfo(nil), members...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].ServiceAddr < sorted[j].ServiceAddr
	})
	key := s.UID()
	if key <= 0 {
		key = s.ID()
	}
	return sorted[key%int64(len(sorted))]
})
```

To migrate a live session to a new shard (for instance, switching rooms), delete its sticky entry with `s.Router().Delete("room")`.

## Cross-Gate Batch Fan-Out

When a backend component calls `group.Broadcast(route, v)` or `group.Multicast(route, v, filter)`:

1. Nano serializes `v` once.
2. Sessions are grouped by their originating `gateAddr` (`session.BatchPusher`).
3. Nano sends **one `HandleBatchPush` gRPC call per Gate node** instead of one RPC per player, dramatically reducing inter-node traffic during large room or world broadcasts.

## Fault Recovery & Graceful Cleanup

- **Backend crash failover**: When a backend stops sending heartbeats for `4 * Heartbeat`, the Coordinator evicts it and broadcasts `DelMember` to all peers. Every Gate automatically invalidates stale sticky bindings in `s.Router()` pointing at the dead address, allowing live client sessions to reroute transparently to surviving backends.
- **Coordinator restart self-healing**: Existing Gate and Backend peers continue sending periodic heartbeats and automatically re-register with a restarted Coordinator without dropping active client connections.
- **Cascading `SessionClosed`**: When a client disconnects—or when a Gate receives `SIGTERM` and runs `Node.Shutdown()`—Nano delivers `SessionClosed` only to backend nodes actually visited by that session, and backends cascade `SessionClosed` to any downstream peers in `s.Router()`, guaranteeing zero leaked sessions across multi-hop call chains.

## Pluggable Service Discovery (`cluster.Discovery`)

To replace Nano's built-in Coordinator node with an external registry such as etcd, Consul, NATS, or Kubernetes endpoints, implement `cluster.Discovery` and pass `nano.WithDiscovery(d)`:

```go
type Discovery interface {
	Register(ctx context.Context, self *clusterpb.MemberInfo) ([]*clusterpb.MemberInfo, error)
	Unregister(ctx context.Context, serviceAddr string) error
	Watch(onAdd func(*clusterpb.MemberInfo), onRemove func(serviceAddr string))
	Close() error
}
```

When `WithDiscovery` is configured, nodes register directly with your discovery implementation and react dynamically to `onAdd` and `onRemove` callbacks with automatic sticky-route invalidation.

Community and official third-party discovery plugins (etcd, Consul, NATS, Kubernetes) are hosted under the [Nano Ecosystem](https://github.com/nano-ecosystem) organization to keep core `nano-ecosystem/nano` free of external registry dependencies.
