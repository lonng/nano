# Cluster Topology & Production Recipes

## 1. Deterministic Sharding (`WithRemoteServiceRoute`)

Route requests for a sharded service (`room`) deterministically across Domain replicas using session state or UID (see also `examples/customroute` for a runnable Seed + Edge + sharded Domain demo):

```go
routeFn := func(service string, s *session.Session, members []*clusterpb.MemberInfo) *clusterpb.MemberInfo {
	if len(members) == 0 {
		return nil
	}
	// Sort members by ServiceAddr for stable hashing across all Edge nodes.
	sorted := slices.Clone(members)
	slices.SortFunc(sorted, func(a, b *clusterpb.MemberInfo) int {
		return strings.Compare(a.ServiceAddr, b.ServiceAddr)
	})
	key := s.UID()
	if key == 0 {
		key = s.ID()
	}
	idx := int(key % int64(len(sorted)))
	if idx < 0 {
		idx = -idx
	}
	return sorted[idx]
}

nano.Listen(serviceAddr,
	nano.WithSeedAddr(seedAddr),
	nano.WithClientAddr(clientAddr),
	nano.WithRemoteServiceRoute(routeFn),
)
```

## 2. Pluggable Service Discovery (`cluster.Discovery`)

Replace Nano's built-in Seed node (`clusterpb` `service Seed`) with etcd, Consul, NATS, or Kubernetes by implementing `cluster.Discovery` (`cluster/discovery.go`) and passing `nano.WithDiscovery(d)`:

```go
type Discovery interface {
	Register(ctx context.Context, self *clusterpb.MemberInfo) ([]*clusterpb.MemberInfo, error)
	Unregister(ctx context.Context, serviceAddr string) error
	Watch(onAdd func(*clusterpb.MemberInfo), onRemove func(serviceAddr string))
	Close() error
}
```

Share reusable discovery, transport, and telemetry plugins via [`github.com/nano-ecosystem`](https://github.com/nano-ecosystem).

## 3. Telemetry & Health Probes

Wire `cluster.MetricsHooks` to Prometheus or OpenTelemetry and expose `/healthz`, `/readyz`, and `/stats` with `WithHealthAddr`:

```go
metrics := &cluster.MetricsHooks{
	ConnectionOpened: func() { activeConns.Inc() },
	ConnectionClosed: func() { activeConns.Dec() },
	HandlerCompleted: func(route string, d time.Duration, err error) {
		handlerLatency.WithLabelValues(route).Observe(d.Seconds())
	},
	RPCCallCompleted: func(route string, d time.Duration, err error) {
		rpcLatency.WithLabelValues(route).Observe(d.Seconds())
	},
}

nano.Listen(serviceAddr,
	nano.WithMetrics(metrics),
	nano.WithHealthAddr(":8080"),
)
```

### Kubernetes Probe Mapping

```yaml
livenessProbe:
  httpGet:
    path: /healthz
    port: 8080
  initialDelaySeconds: 5
  periodSeconds: 10
readinessProbe:
  httpGet:
    path: /readyz
    port: 8080
  initialDelaySeconds: 2
  periodSeconds: 5
```

- `/healthz` returns `200 {"status":"ok"}` while the process is alive.
- `/readyz` returns `503 {"status":"not_ready"}` until cluster registration succeeds, then `200 {"status":"ready"}`, and flips back to `503` during graceful shutdown.
- `/stats` returns `StatsSnapshot` (`serviceAddr`, `label`, `role`, `ready`, `connections`, `activeSessions`, `schedulerQueueDepth`, `localServices`, `remoteServices`, `clusterMembers`). `nano stats` displays the live `role` column directly from this payload.

## 4. Graceful Shutdown Order (`edge`/`unified` -> `domain` -> `seed`)

Send `SIGTERM` to Edge (and Unified) nodes first so `/readyz` flips to `503`, active client sessions drain, and `SessionClosed` notifications propagate to Domain nodes before Domain nodes receive `SIGTERM`, stopping the Seed node last (`edge`/`unified` -> `domain` -> `seed`, matching `nano dev`).
