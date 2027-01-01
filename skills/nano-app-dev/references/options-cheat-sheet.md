# Nano Options Cheat Sheet

Verified directly against `options.go` and `component/options.go` in `github.com/nano-ecosystem/nano`.

## Node Entry Points (`package nano`)

- `nano.Listen(addr string, opts ...nano.Option)` — starts the node and blocks until `nano.Shutdown()` or `SIGINT`/`SIGQUIT`/`SIGTERM`. Runs in singleton mode when none of `WithMaster`, `WithAdvertiseAddr`, `WithDiscovery`, or `WithClientAddr` is set.
- `nano.Shutdown()` — triggers graceful shutdown (idempotent).

## Transports & Networking

| Option | Purpose |
| --- | --- |
| `WithClientAddr(addr string)` | Client TCP/WS listen address on a Gate node |
| `WithIsWebsocket(enable bool)` | Enable WebSocket transport |
| `WithWSPath(path string)` | WebSocket HTTP upgrade path (e.g. `"/nano"`) |
| `WithCheckOriginFunc(fn func(*http.Request) bool)` | WebSocket CORS / origin validator |
| `WithHybridTransport(enable bool)` | Multiplex raw TCP and WebSocket on a single port |
| `WithTLSConfig(cert, key string)` | Enable TLS 1.2+ for native TCP TLS and WSS (alias: `WithTSLConfig`) |
| `WithTransport(t cluster.Transport)` | Inject a custom transport listener (e.g. KCP/QUIC from `nano-ecosystem`) |
| `WithWriteBacklog(size int)` | Per-session outbound queue capacity (default `16`) |
| `WithWriteFlushInterval(d time.Duration)` | Coalesce TCP writes up to interval or 64 KiB (`<= 0` writes immediately) |

## Protocol, Serialization & Handshake

| Option | Purpose |
| --- | --- |
| `WithSerializer(s serialize.Serializer)` | Set payload serializer (`protobuf.NewSerializer()` default, `json.NewSerializer()`) |
| `WithDictionary(dict map[string]uint16)` | Enable 2-byte route compression dictionary with SHA-256 `dictVersion` |
| `WithHeartbeatInterval(d time.Duration)` | Client and cluster keepalive heartbeat interval |
| `WithHandshakeTimeout(d time.Duration)` | Read deadline until `HandshakeAck` completes |
| `WithHandshakeValidator(fn func(*session.Session, []byte) error)` | Validate client handshake payload |
| `WithHandshakeHandler(fn func(*session.Session, []byte) (any, error))` | Return custom `"user"` handshake JSON payload or `*cluster.HandshakeError` (e.g. `501`) |

## Governance & Security

| Option | Purpose |
| --- | --- |
| `WithMaxConnections(n int64)` | Limit concurrent client connections (`<= 0` disables) |
| `WithIPFilter(fn func(net.Addr) bool)` | Reject disallowed client IPs at accept time |
| `WithSingleSession(reason ...string)` | Enforce one active session per bound UID, kicking older sessions |

## Components, Scheduling & Interceptors

| Option | Purpose |
| --- | --- |
| `WithComponents(c *component.Components)` | Register component set |
| `WithMiddleware(mw ...pipeline.Middleware)` | Attach around-style handler middlewares |
| `WithPipeline(p pipeline.Pipeline)` | Attach inbound/outbound message pipelines |
| `WithErrorHandler(fn func(*session.Session, string, error))` | Handle handler errors and recovered panics on the scheduler goroutine |
| `WithTimerPrecision(d time.Duration)` | Scheduler timer tick precision (panics if `< 1ms`) |

## Clustering & Service Discovery

| Option | Purpose |
| --- | --- |
| `WithMaster()` | Run this node as the built-in cluster Master |
| `WithAdvertiseAddr(addr string, retry ...time.Duration)` | Register with the Master node at `addr` (default retry `3s`) |
| `WithDiscovery(d cluster.Discovery)` | Use an external discovery backend (etcd, Consul, NATS, Kubernetes) instead of built-in Master |
| `WithNodeId(id uint64)` | Set Snowflake node ID for unique session IDs across multiple Gates |
| `WithLabel(label string)` | Human-readable node label in cluster metadata and `/stats` |
| `WithCustomerRemoteServiceRoute(fn cluster.CustomerRemoteServiceRoute)` | Custom backend shard selection per service and session |
| `WithRPCTimeout(d time.Duration)` | Timeout for inter-node gRPC calls (`<= 0` disables) |
| `WithGrpcOptions(opts ...grpc.DialOption)` | Additional gRPC dial options for inter-node calls |
| `WithUnregisterCallback(fn func(cluster.Member))` | Master hook invoked when a member unregisters or times out |

## Observability & Diagnostics

| Option | Purpose |
| --- | --- |
| `WithHealthAddr(addr string)` | Start HTTP diagnostics server serving `/healthz`, `/readyz`, and `/stats` |
| `WithMetrics(m cluster.Metrics)` | Attach telemetry callbacks (or `&cluster.MetricsHooks{...}`) |
| `WithLogger(l log.Logger)` | Override internal logger |
| `WithDebugMode()` | Enable verbose diagnostic logging |

## Component Options (`package component`)

| Option | Purpose |
| --- | --- |
| `component.WithName(name string)` | Override service route prefix |
| `component.WithNameFunc(fn func(string) string)` | Transform handler method names (e.g. `strings.ToLower`) |
| `component.WithSchedulerName(name string)` | Dispatch service calls to a session-stored `scheduler.LocalScheduler` |
