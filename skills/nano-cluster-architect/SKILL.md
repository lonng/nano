---
name: nano-cluster-architect
description: 'Design, configure, and deploy distributed multi-node Nano clusters (Coordinator/Discovery, Gate, and Backend nodes) using github.com/nano-ecosystem/nano. Use when wiring multi-gate Snowflake IDs, Session.Sync, Session.Call vs Session.RPC, custom shard routing, cross-gate Group.Broadcast, pluggable cluster.Discovery, health probes, nano.yaml topologies, or Docker Compose / Kubernetes cluster deployments.'
---

# Architecting Distributed Nano Clusters

Nano scales transparently from a single process to a multi-node cluster composed of:

1. **Coordinator (or pluggable `cluster.Discovery`)**: Tracks cluster topology, registered services, and member heartbeats.
2. **Gate nodes (`WithClientAddr`)**: Terminate client TCP/TLS/WebSocket/Hybrid connections, generate globally unique Snowflake session IDs, and forward remote routes over gRPC.
3. **Backend nodes (no `WithClientAddr`)**: Host stateful or stateless domain components (`Room`, `Match`, `Chat`, `Inventory`), mirror gate sessions by SID, and push replies/broadcasts back through gates.

Resolve `references/` paths relative to this skill directory:
- [Cluster Topology & Production Recipes](references/topology-recipes.md) — multi-gate sharded routing, custom `Discovery`, observability, and Docker/Kubernetes readiness recipes

Online canonical references:
- Distributed Clustering Guide: `https://nanogg.dev/docs/clustering.md`
- Nano CLI (`nano init --template cluster`, `nano dev`, `nano stats`): `https://nanogg.dev/docs/cli.md`
- Observability & Operations: `https://nanogg.dev/docs/observability_and_operations.md`
- Third-party discovery/transport/metrics plugins: `https://github.com/nano-ecosystem`

## Non-Negotiable Cluster Rules

1. **Assign a unique `nano.WithNodeID(id)` to every Gate node.** Default Snowflake node ID uses OS PID, which collides across containers (PID 1 in every container!). Always pass distinct `WithNodeID` values (`1`, `2`, `3`, ...) per Gate.
2. **Call `s.Sync()` after mutating session state on a Backend node.** When a backend calls `s.Bind(uid)` or `s.Set(key, val)`, call `if err := s.Sync(); err != nil { ... }` so the originating Gate updates its authoritative session metadata and future requests carry the bound UID and state.
3. **Choose `s.Call` vs `s.RPC` deliberately:**
   - Use `s.Call(ctx, "Service.Method", req, &resp)` for **synchronous request-response RPC** anchored to the session's identity, UID, and sticky `Router` (propagates remote errors cleanly).
   - Use `s.RPC("Service.Method", payload)` for **fire-and-forget notify forwarding** when no reply struct is needed.
4. **Clean up backend state on `session.Lifetime.OnClosed`.** When a client disconnects from a Gate, Nano propagates `SessionClosed` to backends and invokes `session.Lifetime.OnClosed(s)`. Backends must remove `s` from all `nano.Group`s and player maps to prevent session leaks.
5. **Keep custom shard routes deterministic.** When using `nano.WithRemoteServiceRoute`, route by a stable key (`s.UID()`, room ID stored in `s.String("room")`, or `s.ID()`), falling back cleanly when a shard is evicted. Nano automatically invalidates sticky `session.Router` entries when a backend fails heartbeat checks.
6. **Use `nano-ecosystem` for external infrastructure adapters.** Keep `nano-ecosystem/nano` lightweight; implement etcd, Consul, NATS, or Kubernetes `cluster.Discovery` adapters, Prometheus/OTel `cluster.Metrics` exporters, or KCP/QUIC `cluster.Transport` plugins in external modules or [`github.com/nano-ecosystem`](https://github.com/nano-ecosystem).
7. **Always expose `nano.WithHealthAddr(":8080")`** on every node in production so orchestrators (and `nano dev` / `nano stats`) can probe `/healthz` (liveness), `/readyz` (readiness after registration), and `/stats` (connections, active sessions, scheduler queue depth, cluster members).

## Minimal 3-Role Cluster Wiring

### Coordinator Node
```go
nano.Listen("0.0.0.0:34560",
	nano.WithCoordinator(),
	nano.WithLabel("coordinator"),
	nano.WithHeartbeatInterval(5*time.Second),
	nano.WithHealthAddr(":8080"),
)
```

### Gate Node (unique `WithNodeID` per Gate)
```go
nano.Listen("0.0.0.0:34561",
	nano.WithAdvertiseAddr("coordinator:34560"),
	nano.WithClientAddr("0.0.0.0:3250"),
	nano.WithHybridTransport(true),
	nano.WithWSPath("/nano"),
	nano.WithNodeID(1), // Gate-2 uses 2, Gate-3 uses 3, ...
	nano.WithLabel("gate-1"),
	nano.WithSingleSession("signed in from another device"),
	nano.WithRPCTimeout(5*time.Second),
	nano.WithHealthAddr(":8080"),
)
```

### Backend Node (e.g. Room / Chat service)
```go
comps := &component.Components{}
comps.Register(NewRoom(), component.WithName("room"), component.WithNameFunc(strings.ToLower))

nano.Listen("0.0.0.0:34562",
	nano.WithAdvertiseAddr("coordinator:34560"),
	nano.WithComponents(comps),
	nano.WithLabel("room-1"),
	nano.WithRPCTimeout(5*time.Second),
	nano.WithHealthAddr(":8080"),
)
```

## Inter-Service Communication Inside a Backend Handler

```go
func (r *Room) Join(s *session.Session, req *JoinReq) error {
	if err := s.Bind(req.UID); err != nil {
		return err
	}
	s.Set("room", req.RoomID)
	if err := s.Sync(); err != nil {
		return err
	}

	// Synchronous session-scoped RPC to another backend ("auth" or "economy")
	var balance BalanceResp
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.Call(ctx, "economy.getbalance", &BalanceReq{UID: req.UID}, &balance); err != nil {
		return err
	}

	if err := r.group.Add(s); err != nil {
		return err
	}
	// Cross-gate Group.Broadcast automatically coalesces per Gate via HandleBatchPush
	_ = r.group.Broadcast("onJoin", &JoinNotice{UID: req.UID})
	return s.Response(&JoinResp{Balance: balance.Coins})
}
```

## Verification Checklist

- Distinct `WithNodeID` configured for every Gate replica.
- `s.Sync()` called whenever a Backend changes `s.Bind` or `s.Set`.
- `WithHealthAddr` wired to `/healthz` and `/readyz` probes.
- After disconnecting all test clients, `/stats` reports `connections == 0`, `activeSessions == 0`, and `schedulerQueueDepth == 0` on every Gate and Backend node.
