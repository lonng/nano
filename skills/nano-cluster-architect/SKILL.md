---
name: nano-cluster-architect
description: 'Design, configure, and deploy distributed Nano clusters with the Unified Node Architecture (Unified, Seed, Edge, Domain) using github.com/nano-ecosystem/nano. Use when wiring multi-edge Snowflake IDs, Session.Sync, Session.Call vs Session.RPC, custom shard routing, cross-edge Group.Broadcast, pluggable cluster.Discovery, health probes, nano.yaml topologies, or Docker Compose / Kubernetes deployments.'
---

# Architecting Distributed Nano Clusters (Unified Node Architecture)

Nano uses a **Unified Node Architecture** where every process runs the same `cluster.Node` runtime and scales seamlessly across four roles:

1. **Unified** (`nano.Listen(addr, nano.WithComponents(...))`, or add `WithSeed()` + `WithClientAddr(...)` for elastic scale-out): Runs client ingress and all domain components inside a single process with zero gRPC overhead.
2. **Seed** (`WithSeed()` — or replaced by pluggable `cluster.Discovery`): Runs the built-in cluster control plane (`clusterpb` `service Seed`) tracking cluster topology, registered services, and member heartbeats.
3. **Edge** (`WithSeedAddr` / `WithDiscovery` + `WithClientAddr`): Terminates client TCP/TLS/WebSocket/Hybrid connections, generates globally unique Snowflake session IDs, forwards remote routes over gRPC (carrying `edgeAddr`), and fans out `HandleBatchPush` broadcasts.
4. **Domain** (`WithSeedAddr` / `WithDiscovery`, no `WithClientAddr`): Hosts stateful or stateless domain components (`Room`, `Match`, `Chat`, `Inventory`), mirrors Edge sessions by SID, and pushes replies/broadcasts back through originating Edge nodes.

Resolve `references/` paths relative to this skill directory:
- [Cluster Topology & Production Recipes](references/topology-recipes.md) — multi-edge sharded routing, custom `Discovery`, observability, and Docker/Kubernetes readiness recipes

Online canonical references:
- Distributed Clustering Guide: `https://nanogg.dev/docs/clustering.md`
- Nano CLI (`nano init --template unified|cluster|ws-chat`, `nano add node --role seed|edge|domain`, `nano dev`, `nano stats`): `https://nanogg.dev/docs/cli.md`
- Observability & Operations: `https://nanogg.dev/docs/observability_and_operations.md`
- Third-party discovery/transport/metrics plugins: `https://github.com/nano-ecosystem`

## Non-Negotiable Cluster Rules

1. **Assign a distinct `nano.WithNodeID(id)` to every Edge node.** Default Snowflake node ID uses OS PID, which collides across containers (PID 1 in every container!). Always pass distinct `WithNodeID` values (`1`, `2`, `3`, ...) per Edge.
2. **Call `s.Sync()` after mutating session state on a Domain node.** When a Domain node calls `s.Bind(uid)` or `s.Set(key, val)`, call `if err := s.Sync(); err != nil { ... }` so the originating Edge updates its authoritative session metadata and future requests carry the bound UID and state.
3. **Choose `s.Call` vs `s.RPC` deliberately:**
   - Use `s.Call(ctx, "Service.Method", req, &resp)` for **synchronous request-response RPC** anchored to the session's identity, UID, and sticky `Router` (propagates remote errors cleanly).
   - Use `s.RPC("Service.Method", payload)` for **fire-and-forget notify forwarding** when no reply struct is needed.
4. **Clean up Domain state on `session.Lifetime.OnClosed`.** When a client disconnects from an Edge, Nano propagates `SessionClosed` to visited Domain nodes and invokes `session.Lifetime.OnClosed(s)`. Domain components must remove `s` from all `nano.Group`s and player maps to prevent session leaks.
5. **Keep custom shard routes deterministic.** When using `nano.WithRemoteServiceRoute`, route by a stable key (`s.UID()`, room ID stored in `s.String("room")`, or `s.ID()`), falling back cleanly when a shard is evicted. Nano automatically invalidates sticky `session.Router` entries when a Domain node fails heartbeat checks.
6. **Use `nano-ecosystem` for external infrastructure adapters.** Keep `nano-ecosystem/nano` lightweight; implement etcd, Consul, NATS, or Kubernetes `cluster.Discovery` adapters, Prometheus/OTel `cluster.Metrics` exporters, or KCP/QUIC `cluster.Transport` plugins in external modules or [`github.com/nano-ecosystem`](https://github.com/nano-ecosystem).
7. **Always expose `nano.WithHealthAddr(":8080")`** on every node in production so orchestrators (and `nano dev` / `nano stats`) can probe `/healthz` (liveness), `/readyz` (readiness after registration), and `/stats` (live `role`, connections, active sessions, scheduler queue depth, cluster members).

## Minimal 3-Role Cluster Wiring

> Scaffold this topology automatically with `nano init --template cluster`, add nodes via `nano add node --role seed|edge|domain`, run locally with `nano dev` (which injects `NANO_SEED_ADDR` and shuts down in `edge`/`unified` -> `domain` -> `seed` order), and inspect live roles with `nano stats`.

### Seed Node
```go
nano.Listen("0.0.0.0:34560",
	nano.WithSeed(),
	nano.WithLabel("seed"),
	nano.WithHeartbeatInterval(5*time.Second),
	nano.WithUnregisterCallback(func(m cluster.Member) {
		log.Printf("member removed: %s", m.MemberInfo().ServiceAddr)
	}),
	nano.WithHealthAddr(":8080"),
)
```

### Edge Node (distinct `WithNodeID` per Edge)
```go
nano.Listen("0.0.0.0:34561",
	nano.WithSeedAddr("seed:34560"), // or os.Getenv("NANO_SEED_ADDR")
	nano.WithClientAddr("0.0.0.0:3250"),
	nano.WithHybridTransport(true),
	nano.WithWSPath("/nano"),
	nano.WithNodeID(1), // Edge-2 uses 2, Edge-3 uses 3, ...
	nano.WithLabel("edge-1"),
	nano.WithSingleSession("signed in from another device"),
	nano.WithRPCTimeout(5*time.Second),
	nano.WithHealthAddr(":8080"),
)
```

### Domain Node (e.g. Room / Chat service)
```go
comps := &component.Components{}
comps.Register(NewRoom(), component.WithName("room"), component.WithNameFunc(strings.ToLower))

nano.Listen("0.0.0.0:34562",
	nano.WithSeedAddr("seed:34560"), // or os.Getenv("NANO_SEED_ADDR")
	nano.WithComponents(comps),
	nano.WithLabel("room-1"),
	nano.WithRPCTimeout(5*time.Second),
	nano.WithHealthAddr(":8080"),
)
```

## Inter-Service Communication Inside a Domain Handler

```go
func (r *Room) Join(s *session.Session, req *JoinReq) error {
	if err := s.Bind(req.UID); err != nil {
		return err
	}
	s.Set("room", req.RoomID)
	if err := s.Sync(); err != nil {
		return err
	}

	// Synchronous session-scoped RPC to another Domain service ("auth" or "economy")
	var balance BalanceResp
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.Call(ctx, "economy.getbalance", &BalanceReq{UID: req.UID}, &balance); err != nil {
		return err
	}

	if err := r.group.Add(s); err != nil {
		return err
	}
	// Cross-edge Group.Broadcast automatically coalesces per Edge (by edgeAddr) via HandleBatchPush
	_ = r.group.Broadcast("onJoin", &JoinNotice{UID: req.UID})
	return s.Response(&JoinResp{Balance: balance.Coins})
}
```

## Verification Checklist

- Distinct `WithNodeID` configured for every Edge replica.
- `s.Sync()` called whenever a Domain node changes `s.Bind` or `s.Set`.
- `WithHealthAddr` wired to `/healthz` and `/readyz` probes, and `nano stats` reports the expected live `role` column (`unified`, `seed`, `edge`, or `domain`).
- After disconnecting all test clients, `/stats` reports `connections == 0`, `activeSessions == 0`, and `schedulerQueueDepth == 0` on every Edge and Domain node.
