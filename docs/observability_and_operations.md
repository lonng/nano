---
title: Observability & Operations
description: "Monitor Nano in production with Metrics hooks, /healthz /readyz /stats probes, Kubernetes manifests, graceful shutdown, and containerized E2E testing."
group: production
order: 30
---

# Observability & Operations

To check a deployment, start with a request, not just a green probe. From a clean Nano checkout with Go 1.26+, Make, Docker and Compose v2, run the [cluster example](https://github.com/nano-ecosystem/nano/tree/v0.12.0/examples/cluster) smoke test below. It starts a Seed, an Edge and a chat Domain, tests client traffic and removes the test stack. Use an isolated environment with the example ports free.

```bash
make e2e-examples-cluster
```

| Status | Capability and evidence |
| --- | --- |
| Built in | [Client TLS](./transports_and_security.md) · [Seed / Edge / Domain](./clustering.md) · [`/readyz`](./configuration_reference.md) |
| Ecosystem release | [Go SDK v0.1.0](https://github.com/nano-ecosystem/nano-client-go/releases/tag/v0.1.0) |
| Requires an adapter | [External registry (`cluster.Discovery`)](./clustering.md) |
| Planned | [Operator](https://github.com/nano-ecosystem/nano/issues/275) · [Seed HA](https://github.com/nano-ecosystem/nano/issues/277) · [KCP / QUIC](https://github.com/nano-ecosystem/nano/issues/280) |

Inter-node gRPC is plaintext by default. Set `WithClusterMTLS` on **every** Seed, Edge and Domain for mutual TLS 1.3, including discovery peers, reverse pushes and calls. `WithTLS` protects only client ingress. Do not combine cluster mTLS with `WithGRPCOptions`.

Check `clusterMTLS: true` in `/stats` and verify a real request and push. Mixed-mode peers cannot join. Migrate via a separate secured pool, validate it, drain the old pool and switch ingress; switch back for rollback. To rotate, distribute both roots, replace leaves, then remove the old root. Restart each node at every stage to reload files and reconnect.

## Health, Readiness & Runtime Stats (`WithHealthAddr`)

Enable Nano's built-in HTTP diagnostics server with `nano.WithHealthAddr(":18080")`:

| Endpoint | Purpose | Response |
| --- | --- | --- |
| `GET /healthz` | Liveness probe | Always `200 OK` (`{"status":"ok"}`) while the process is running. |
| `GET /readyz` | Readiness probe | `200 OK` (`{"status":"ready"}`) once started; flips to `503 Service Unavailable` (`{"status":"not_ready"}`) immediately upon `Node.Shutdown()`. |
| `GET /stats` | Live JSON snapshot | Serialized `cluster.StatsSnapshot` for dashboards, alerting, and leak verification. |

Sample `/stats` payload:

```json
{
  "serviceAddr": "edge-1:24561",
  "label": "edge-1",
  "role": "edge",
  "ready": true,
  "connections": 1420,
  "activeSessions": 1420,
  "schedulerQueueDepth": 0,
  "localServices": ["edge"],
  "remoteServices": ["chat", "room"],
  "clusterMembers": 5
}
```

Use [`nano stats`](./cli.md#live-topology-diagnostics-nano-stats) (`nano stats --watch 2s` or `nano stats --json`) to poll `/healthz`, `/readyz`, and `/stats` across every node in your `nano.yaml` topology at once.

## Metrics Integration (`WithMetrics`)

Attach `nano.WithMetrics(&cluster.MetricsHooks{...})` to export counters and latency histograms to Prometheus, OpenTelemetry, or StatsD without adding third-party dependencies to Nano:

```go
nano.WithMetrics(&cluster.MetricsHooks{
	ConnectionOpened: func() { activeConnsGauge.Inc() },
	ConnectionClosed: func() { activeConnsGauge.Dec() },
	HandlerCompleted: func(route string, d time.Duration, err error) {
		status := "ok"
		if err != nil {
			status = "error"
		}
		handlerLatency.WithLabelValues(route, status).Observe(d.Seconds())
	},
	RPCCallCompleted: func(route string, d time.Duration, err error) {
		rpcLatency.WithLabelValues(route).Observe(d.Seconds())
	},
})
```

You can also inspect global scheduler backpressure at any time with `scheduler.QueueLen()` and live connection counts with `session.Connections.Count()`. Reusable Prometheus and OpenTelemetry exporters belong in the [Nano Ecosystem](https://github.com/nano-ecosystem) organization.

## Graceful Shutdown Sequence

When a Nano process receives `SIGINT`, `SIGQUIT`, or `SIGTERM` (or when `nano.Shutdown()` is called), `Node.Shutdown()` executes a deterministic teardown sequence:

1. Sets `ready = false` so `/readyz` immediately returns `503 Service Unavailable` and load balancers stop routing new traffic.
2. Runs component `BeforeShutdown()` and `Shutdown()` hooks in reverse registration order.
3. Stops cluster heartbeat goroutines.
4. On Edge/Unified nodes, drains active client sessions, delivers `SessionClosed` to all visited Domain nodes (triggering same-lane `component.SessionCloser` cleanup), and closes client connections.
5. Unregisters the node from the Seed node (or external `cluster.Discovery`).
6. Closes outbound gRPC connection pools, client listeners, HTTP health server, calls `grpc.Server.GracefulStop()`, and drains component scheduler lanes alongside `scheduler.Close()`.

## Kubernetes Deployment Example

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: nano-edge
spec:
  replicas: 2
  selector:
    matchLabels:
      app: nano-edge
  template:
    metadata:
      labels:
        app: nano-edge
    spec:
      terminationGracePeriodSeconds: 30
      containers:
        - name: edge
          image: ghcr.io/your-org/nano-game:latest
          args:
            - --role=edge
            - --seed=nano-seed:24560
            - --client-addr=:24590
            - --health-addr=:28081
          ports:
            - name: client
              containerPort: 24590
            - name: health
              containerPort: 28081
          livenessProbe:
            httpGet:
              path: /healthz
              port: health
            initialDelaySeconds: 5
            periodSeconds: 10
          readinessProbe:
            httpGet:
              path: /readyz
              port: health
            initialDelaySeconds: 2
            periodSeconds: 5
```

## Containerized E2E, Chaos & Concurrency Testing

Nano ships a complete containerized end-to-end test framework under [`tests/e2e`](../tests/e2e/README.md) with 5 Docker Compose topologies and 4 parallel GitHub Actions workflows:

```bash
# Unified TCP, TLS 1.2+, IPFilter, MaxConnections, HandshakeTimeout, SingleSession, Hybrid TCP+WS
make e2e-unified-tcp-tls
make e2e-unified-hybrid

# Multi-node cluster routing, Session.Sync, Session.Call, cross-edge batch push, KeyedQueue
make e2e-cluster-minimal
make e2e-cluster-sharded
make e2e-examples-cluster

# Live container fault injection (docker kill, seed restart, edge SIGTERM) & 48-client stress/leak checks
make e2e-chaos
make e2e-stress
```
