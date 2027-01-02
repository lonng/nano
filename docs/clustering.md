---
title: Distributed Clustering
description: "Scale Nano with the Unified Node Architecture across Unified, Seed, Edge, and Domain nodes with gRPC routing, Session.Call, Session.Sync, custom sharding, and pluggable Discovery."
group: production
order: 10
---

# Distributed Clustering & Unified Node Architecture

Nano implements a **Unified Node Architecture**: every process runs the same `cluster.Node` runtime, and your business logic is written once as standard `component.Component` types. Start by running all roles inside a single **Unified** process with zero RPC overhead, then split horizontally across **Seed**, **Edge**, and **Domain** nodes over gRPC without rewriting a single handler.

![Nano Unified Node Architecture](../media/architecture.svg)

## Node Roles

| Role | Configuration | Responsibility |
| --- | --- | --- |
| **Unified** | `nano.Listen(addr, nano.WithRegistry(...))` / `nano.WithComponent(...)` (or add `nano.WithSeed()` + `nano.WithClientAddr(...)` for elastic scale-out) | Runs client ingress and all domain components inside a single process. In default mode, no gRPC server is started and `s.Call` dispatches locally onto the target component's scheduler lane with zero RPC overhead. |
| **Seed** | `nano.WithSeed()` | Built-in cluster control plane: maintains cluster membership, broadcasts `NewMember` / `DelMember` updates, monitors peer heartbeats (`4 * Heartbeat` eviction, optional `nano.WithOnMemberRemoved` hook), and self-heals peers after a seed restart. Carries zero business traffic and can be replaced completely by `nano.WithDiscovery`. |
| **Edge** | `nano.WithSeedAddr(seed)` (or `nano.WithDiscovery`) + `nano.WithClientAddr(addr)` | Client-facing stateful transport ingress terminating TCP, TLS, WebSocket, WSS, Hybrid, or custom `cluster.Transport` connections. Runs handshakes/heartbeats, assigns Snowflake session IDs, forwards remote routes over gRPC, and fans out `HandleBatchPush` broadcasts. |
| **Domain** | `nano.WithSeedAddr(seed)` (or `nano.WithDiscovery`) + `nano.WithRegistry(...)` / `nano.WithComponent(...)` (no `ClientAddr`) | Internal cluster node hosting stateful or stateless domain components (`Room`, `Match`, `Inventory`, `Chat`) that reply, push, and collaborate transparently through originating Edge nodes. |

> [!IMPORTANT]
> When running multiple Edge nodes, assign every Edge a unique Snowflake node ID via `nano.WithNodeID(id)` to guarantee globally unique session IDs across the cluster.

## Supported Deployment Topologies

1. **Unified (Single-Process Full Stack)**: One process serves both client connections and all domain components with zero gRPC overhead. Ideal for local development, indie games, or sharded realm-per-process deployments.
2. **Elastic Unified (Single-Process Start, Scale-Out Ready)**: Combine `nano.WithSeed()` + `nano.WithClientAddr(addr)` + `nano.WithRegistry(...)` (or `nano.WithComponent(...)`) in one process. Run as a single binary initially, then attach additional `Edge` or `Domain` nodes pointing at its `ServiceAddr` whenever traffic grows.
3. **Seed Cluster (Zero-Dependency Three-Tier Cluster)**: Dedicated `Seed` control plane + horizontally scaled `Edge` ingress + horizontally sharded `Domain` nodes communicating directly over a gRPC mesh.
4. **Discovery Mesh (Cloud-Native / Zero-Seed Cluster)**: Omit built-in `Seed` completely and configure `nano.WithDiscovery(d)` (etcd, Consul, NATS, or Kubernetes endpoints) across `Edge` and `Domain` nodes.

## Minimal Cluster Setup

> [!TIP]
> You can scaffold a complete Seed + Edge + Room cluster with `nano.yaml` and Docker Compose using [`nano init --template cluster`](./cli.md) and run all nodes locally with `nano dev`.

```go
// 1. Seed node
nano.Listen("seed:24560",
	nano.WithSeed(),
	nano.WithLabel("seed"),
	nano.WithHealthAddr(":28080"),
)

// 2. Domain node (hosts "room" component)
nano.Listen("room-1:24562",
	nano.WithSeedAddr("seed:24560", 500*time.Millisecond),
	nano.WithLabel("room-1"),
	nano.WithComponent(&Room{}),
	nano.WithHealthAddr(":28082"),
)

// 3. Edge node (terminates client connections on :24590)
nano.Listen("edge-1:24561",
	nano.WithSeedAddr("seed:24560", 500*time.Millisecond),
	nano.WithClientAddr(":24590"),
	nano.WithHybridTransport(),
	nano.WithNodeID(1),
	nano.WithLabel("edge-1"),
	nano.WithRegistry(edgeRegistry),
	nano.WithHealthAddr(":28081"),
)
```

## Authentic Session Mirroring & Automatic `Session.Sync()`

When an Edge node forwards a client request or notification to a Domain node, Nano mirrors the client's authentic identity on the domain `*session.Session`:

- `s.ID()` matches the Edge node's Snowflake session ID.
- `s.UID()` reflects the bound user ID.
- `s.RemoteAddr()` reports the real client network address (not `0.0.0.0:0`).

Whenever a Domain handler binds a UID (`s.Bind(uid)`) or updates session key-value state (`s.Set`, `s.Delete`, `s.Restore`, `s.Clear`), the session marks itself dirty and Nano automatically invokes **`s.SyncIfDirty()`** after the handler finishes to persist those changes back to the originating Edge node. You only need to call **`s.Sync()`** manually if you want changes synchronized immediately mid-handler (for example, before a downstream call) or from a timer/async callback:

```go
func (r *Room) Join(ctx context.Context, s *session.Session, req *JoinReq) (*JoinResp, error) {
	if err := s.Bind(req.UID); err != nil {
		return nil, err
	}
	s.Set("room", req.Room)
	// Nano calls s.SyncIfDirty() automatically after this handler completes.
	return &JoinResp{UID: s.UID()}, nil
}
```

A Domain mirror starts with identity, not a copy of the Edge key-value store. Sync compares JSON values with that mirror’s last acknowledged state and sends changed keys and explicit deletions only. A JSON null is not a deletion. Clear removes only keys previously synchronized by that mirror; UID 0 does not unbind the Edge. The last update applied per key wins, not an atomic multi-key transaction. Retry a failed or overlapping sync. Persist room membership and recovery data separately.

**Rolling updates:** Upgrade all Edges before Domains; roll back Domains first. Old Domains still send full snapshots. New Domains report an error if an old Edge does not acknowledge a delta.

## Location-Transparent Calls & Notifications: `Session.Call` vs. `Session.Notify`

All inter-service calls in Nano remain anchored to a `*session.Session`, preserving user ownership, routing affinity, and lifecycle cleanup—whether the target component runs in the same process or on a remote Domain node:

### Synchronous Request-Response (`s.Call`)

Use `s.Call(ctx, route, req, &resp)` when you need a typed response or structured error from another component (Unified in-process, Edge -> Domain, or Domain -> Domain):

- **Local target**: Dispatches onto the target component's configured scheduler lane (executing inline if already on the same lane to avoid self-deadlock), preserving the exact same serial isolation as remote calls.
- **Remote target**: Forwards over gRPC anchored to this session's identity, bound UID, and sticky router.

```go
var resp ComputeResp
err := s.Call(ctx, "room.Compute", &ComputeReq{Text: "ping"}, &resp)
if err != nil {
	return err // surfaces routing errors, RPC timeouts, and remote handler errors
}
```

### Fire-and-Forget Notification (`s.Notify`)

Use `s.Notify(route, payload)` for asynchronous notifications that do not return a response payload. Routing and transport errors are returned directly to the caller:

```go
if err := s.Notify("audit.RecordLogin", &LoginEvent{UID: s.UID()}); err != nil {
	log.Printf("audit notify failed: %v", err)
}
```

All inter-node gRPC calls honor the deadline configured via `nano.WithRPCTimeout` (default `10s`).

## Sticky Routing & Custom Sharding

Once a session communicates with a Domain instance for a given service name, Nano records that binding in `s.Router()` so subsequent requests stick to the same stateful instance.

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

## Cross-Edge Batch Fan-Out

When a Domain component calls `group.Broadcast(route, v)` or `group.Multicast(route, v, filter)`:

1. Nano serializes `v` once.
2. Sessions are grouped by their originating `edgeAddr` (`session.BatchPusher`).
3. Nano sends **one `HandleBatchPush` gRPC call per Edge node** instead of one RPC per player, dramatically reducing inter-node traffic during large room or world broadcasts.

## Fault Recovery & Graceful Cleanup

- **Domain crash failover**: When a Domain node stops sending heartbeats for `4 * Heartbeat`, the Seed node evicts it (invoking any `nano.WithOnMemberRemoved` hook) and broadcasts `DelMember` to all peers. Every Edge automatically invalidates stale sticky bindings in `s.Router()` pointing at the dead address, allowing live client sessions to reroute transparently to surviving Domain nodes.
- **Seed restart self-healing**: Existing Edge and Domain peers continue sending periodic heartbeats and automatically re-register with a restarted Seed node without dropping active client connections.
- **Cascading `SessionClosed` & same-lane cleanup**: When a client disconnects—or when an Edge receives `SIGTERM` and runs `Node.Shutdown()`—Nano delivers `SessionClosed` only to Domain nodes actually visited by that session, and Domain nodes cascade `SessionClosed` to any downstream peers in `s.Router()`, guaranteeing zero leaked sessions across multi-hop call chains. On each node, components implementing `component.SessionCloser` receive `OnSessionClosed(s *session.Session)` on the exact same serial scheduler lane as their message handlers, enabling race-free cleanup of per-session state.

## Pluggable Service Discovery (`cluster.Discovery`)

To replace Nano's built-in Seed node with an external registry such as etcd, Consul, NATS, or Kubernetes endpoints, implement `cluster.Discovery` and pass `nano.WithDiscovery(d)`:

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
