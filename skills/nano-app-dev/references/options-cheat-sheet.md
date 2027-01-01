# Nano Options Cheat Sheet

Verified directly against `options.go` and `component/options.go` in `github.com/nano-ecosystem/nano`.

## Node Entry Points (`package nano`)

- `nano.Listen(addr string, opts ...nano.Option)` — starts the node and blocks until `nano.Shutdown()` or `SIGINT`/`SIGQUIT`/`SIGTERM`. Runs in **Unified** mode (accepting client connections on `addr`) when none of `WithSeed`, `WithSeedAddr`, `WithDiscovery`, or `WithClientAddr` is set.
- `nano.Shutdown()` — triggers graceful shutdown (idempotent).
- `nano.Logger` — exported logging interface (`Println(v ...any)`, `Fatal(v ...any)`, `Fatalf(format string, v ...any)`) accepted by `nano.WithLogger` without importing internal packages.

## Transports & Networking

| Option | Purpose |
| --- | --- |
| `WithClientAddr(addr string)` | Client TCP/TLS/WS/Hybrid listen address on a Unified or Edge node |
| `WithWebSocket()` | Enable WebSocket transport |
| `WithWSPath(path string)` | WebSocket HTTP upgrade path (e.g. `"/nano"`) |
| `WithCheckOrigin(fn func(*http.Request) bool)` | WebSocket CORS / origin validator |
| `WithHybridTransport()` | Multiplex raw TCP and WebSocket on a single port |
| `WithTLS(certFile, keyFile string)` | Enable TLS 1.2+ for native TCP TLS and WSS |
| `WithTransport(t cluster.Transport)` | Inject a custom transport listener (e.g. KCP/QUIC from `nano-ecosystem`) |
| `WithWriteBacklog(size int)` | Per-session outbound queue capacity (default `16`) |
| `WithWriteFlushInterval(d time.Duration)` | Coalesce TCP writes up to interval or 64 KiB (`<= 0` writes immediately) |

## Protocol, Codec & Handshake

| Option | Purpose |
| --- | --- |
| `WithCodec(c codec.Codec)` | Set payload codec (`codec.Protobuf()` default, `codec.JSON()`) |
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
| `WithComponent(comp component.Component, opts ...component.Option)` | Register a single component and its options directly on the node |
| `WithRegistry(reg *component.Registry)` | Register a pre-built `*component.Registry` (`component.NewRegistry()`) |
| `WithMiddleware(mw ...pipeline.Middleware)` | Attach around-style handler middlewares |
| `WithPipeline(p pipeline.Pipeline)` | Attach inbound/outbound message pipelines |
| `WithErrorHandler(fn func(ctx context.Context, s *session.Session, route string, err error))` | Handle handler and `Result.Then` errors/panics on the handler's scheduler lane |
| `WithTimerPrecision(d time.Duration)` | Scheduler timer tick precision (panics if `< 1ms`) |

## Clustering & Service Discovery

| Option | Purpose |
| --- | --- |
| `WithSeed()` | Run this node as the built-in cluster Seed control plane (`clusterpb` `service Seed`) |
| `WithSeedAddr(addr string, retry ...time.Duration)` | Register this Edge or Domain node with the Seed node at `addr` (default retry `3s`) |
| `WithDiscovery(d cluster.Discovery)` | Use an external discovery provider (etcd, Consul, NATS, Kubernetes) instead of the built-in Seed node |
| `WithNodeID(id uint64)` | Set Snowflake node ID via `session.ResetNodeID` for unique session IDs across multiple Edge nodes |
| `WithLabel(label string)` | Human-readable node label in cluster metadata and `/stats` |
| `WithRemoteServiceRoute(fn cluster.RemoteServiceRoute)` | Custom Domain shard selection per service and session (`func(string, *session.Session, []*clusterpb.MemberInfo) *clusterpb.MemberInfo`) |
| `WithRPCTimeout(d time.Duration)` | Timeout for inter-node gRPC calls (`<= 0` disables) |
| `WithGRPCOptions(opts ...grpc.DialOption)` | Additional gRPC dial options for inter-node calls |
| `WithOnMemberRemoved(fn func(member cluster.Member))` | Seed hook invoked when a member unregisters or times out |

## Observability & Diagnostics

| Option | Purpose |
| --- | --- |
| `WithHealthAddr(addr string)` | Start HTTP diagnostics server serving `/healthz`, `/readyz`, and `/stats` (including live `role`) |
| `WithMetrics(m cluster.Metrics)` | Attach telemetry callbacks (or `&cluster.MetricsHooks{...}`) |
| `WithLogger(l nano.Logger)` | Override internal logger using exported `nano.Logger` |
| `WithDebug()` | Enable verbose diagnostic logging |

## Component Options (`package component`)

| Option | Purpose |
| --- | --- |
| `component.WithName(name string)` | Override service route prefix |
| `component.WithNameFunc(fn func(string) string)` | Transform handler method names (e.g. `strings.ToLower`) |
| `component.WithDedicatedScheduler()` | Assign a dedicated serial `scheduler.Lane` owned by this component |
| `component.WithKeyedScheduler(keyFn component.KeyFunc)` | Partition handlers and `SessionCloser` across per-key serial lanes (`scheduler.KeyedQueue[string]`) |
| `component.WithUIDScheduler()` | Partition by bound UID (falling back to session ID when unbound) |
| `component.WithSessionScheduler()` | Partition by session ID (`s.ID()`) |
| `component.WithConcurrent()` | Execute each incoming request in its own goroutine (stateless, I/O-bound services) |
| `component.WithSchedulerResolver(fn component.SchedulerResolverFunc)` | Delegate lane resolution to a custom `func(*session.Session) scheduler.Scheduler` |
