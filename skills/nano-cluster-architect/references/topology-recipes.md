# Cluster Topology & Production Recipes

## 1. Deterministic Sharding (`WithCustomerRemoteServiceRoute`)

Route requests for a sharded service (`room`) deterministically across backend replicas using session state or UID:

```go
routeFn := func(service string, s *session.Session, members []*cluster.Member) *cluster.Member {
	if len(members) == 0 {
		return nil
	}
	// Sort members by ServiceAddr for stable hashing across all gates.
	sorted := slices.Clone(members)
	slices.SortFunc(sorted, func(a, b *cluster.Member) int {
		return strings.Compare(a.MemberInfo().ServiceAddr, b.MemberInfo().ServiceAddr)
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
	nano.WithAdvertiseAddr(masterAddr),
	nano.WithClientAddr(clientAddr),
	nano.WithCustomerRemoteServiceRoute(routeFn),
)
```

## 2. Pluggable Service Discovery (`cluster.Discovery`)

Replace Nano's built-in Master node with etcd, Consul, NATS, or Kubernetes by implementing `cluster.Discovery` (`cluster/discovery.go`) and passing `nano.WithDiscovery(d)`:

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
- `/stats` returns `StatsSnapshot` (`serviceAddr`, `label`, `ready`, `connections`, `activeSessions`, `schedulerQueueDepth`, `localServices`, `remoteServices`, `clusterMembers`).

## 4. Graceful Shutdown Order

Send `SIGTERM` to Gate nodes first so `/readyz` flips to `503`, active client sessions drain, and `SessionClosed` notifications propagate to Backends before Backends receive `SIGTERM`.
