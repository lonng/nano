---
title: "配置参考"
description: "完整的 nano.Option、component.Option、session 方法、scheduler 原语及 codec/pipeline/nanotest API 配置参考手册。"
group: reference
order: 10
---

# 配置参考

本手册完整收录了 `nano` 包中的所有服务器配置项、`component` 包的组件注册选项，以及 `session`、`scheduler`、`codec`、`pipeline` 与 `nanotest` 的核心运行时 API。

## 服务器选项（`nano.Option`）

通过 `nano.Listen(addr, opts...)` 传入以下函数式配置项。

### 核心与序列化

| 配置项 | 默认值 | 说明 |
| --- | --- | --- |
| `WithComponent(comp component.Component, opts ...component.Option)` | 无 | 直接在节点上注册单个组件及其选项，无需手动创建 `component.Registry`。 |
| `WithRegistry(reg *component.Registry)` | 空 `Registry` | 注册预先构建好的本地 `component.Registry` 组件集合。 |
| `WithCodec(c codec.Codec)` | `codec.Protobuf()` | 指定处理器参数、响应及推送消息的编解码器（`codec.Protobuf()`、`codec.JSON()` 或自定义 `codec.Codec`）。 |
| `WithDictionary(dict map[string]uint16)` | 禁用 | 静态路由压缩字典，自动计算 16 位 SHA-256 `dictVersion` 摘要。 |
| `WithTimerPrecision(precision time.Duration)` | `1s` | 全局调度器定时器精度间隔；若 `< 1ms` 会触发 panic。 |
| `WithDebug()` | `false` | 开启详细的内部诊断日志。 |
| `WithLogger(l nano.Logger)` | 标准库 `log` | 替换 Nano 内部日志接口实现（`Println`、`Fatal`、`Fatalf` —— `*log.Logger` 已默认实现）。 |

### 传输层与 TLS

| 配置项 | 默认值 | 说明 |
| --- | --- | --- |
| `WithClientAddr(addr string)` | Unified 模式下为 `addr` | Unified 或 Edge 节点面向客户端的 TCP、TLS、WebSocket 或 Hybrid 监听地址。 |
| `WithWebSocket()` | `false` | 启用 WebSocket（`ws://` 或 `wss://`）传输替代裸 TCP。 |
| `WithHybridTransport()` | `false` | 启用单端口裸 TCP + WebSocket 混合协议复用。 |
| `WithWSPath(path string)` | `""`（`"/"`） | WebSocket HTTP 升级挂载路径（例如 `"/nano"`）。 |
| `WithCheckOrigin(fn func(*http.Request) bool)` | 允许全部来源 | WebSocket 握手升级请求的 Origin 校验函数。 |
| `WithTrustedWebSocketProxies(prefixes ...netip.Prefix)` | `nil` | 仅信任指定代理网段转发的 WebSocket 客户端地址。 |
| `WithTLS(certFile, keyFile string)` | 明文 | 为原生 TCP TLS 与 WSS 监听器统一启用 TLS 1.2+ 加密。 |
| `WithTransport(t cluster.Transport)` | `cluster.TCPTransport` | 注入基于 `net.Listener` 的自定义传输层（如 KCP、QUIC、Unix Socket）。 |

### 握手、连接治理与性能调优

| 配置项 | 默认值 | 说明 |
| --- | --- | --- |
| `WithHeartbeatInterval(d time.Duration)` | `30s` | 客户端心跳周期（超时时间为 `2 * d`）及集群成员心跳保活间隔（超时剔除时间为 `4 * d`）。 |
| `WithHandshakeTimeout(d time.Duration)` | `0`（禁用） | 对新建立连接施加读超时截止时间，直至收到 `HandshakeAck`。 |
| `WithHandshakeValidator(fn func(*session.Session, []byte) error)` | 空实现 | 在完成握手前校验客户端发来的握手 JSON 字节。 |
| `WithHandshakeHandler(fn func(*session.Session, []byte) (any, error))` | `nil` | 校验握手字节，并可返回自定义 `"user"` 元数据对象或 `*cluster.HandshakeError`（`500`/`501`）。 |
| `WithMaxConnections(maxConns int64)` | `0`（不限制） | 限制当前节点允许承载的最大并发客户端连接数。 |
| `WithIPFilter(fn func(net.Addr) bool)` | `nil` | 客户端接入 IP 过滤回调；返回 `false` 时立即拒绝连接。 |
| `WithSingleSession(reason ...string)` | 禁用 | 同一 UID 重复绑定时自动踢出旧会话（默认原因：`"duplicate login"`）。 |
| `WithWriteBacklog(size int)` | `16` | 单会话下行发送通道容量；`<= 0` 的值将被忽略。 |
| `WithWriteFlushInterval(d time.Duration)` | `0`（立即刷写） | 开启单会话 TCP 写合并缓冲，每隔 `d`（或缓冲达到 64 KiB 时）刷写一次。 |

### 拦截器、错误处理与可观测性

| 配置项 | 默认值 | 说明 |
| --- | --- | --- |
| `WithPipeline(p pipeline.Pipeline)` | `nil` | 挂载上行（Inbound）与下行（Outbound）消息拦截管道。 |
| `WithMiddleware(mw ...pipeline.Middleware)` | 无 | 追加环绕式中间件，作用于每个本地组件处理器执行前后。 |
| `WithErrorHandler(fn func(ctx context.Context, s *session.Session, route string, err error))` | 记录错误日志 | 每当处理器或 `Result.Then` 续延回调返回错误或发生 panic 时，在处理器所在调度车道上触发调用。 |
| `WithMetrics(m cluster.Metrics)` | `nil` | 挂载连接生命周期与请求延迟监控回调（`cluster.MetricsHooks`）。 |
| `WithHealthAddr(addr string)` | 禁用 | 启动内置 HTTP 诊断服务，暴露 `/healthz`、`/readyz` 与 `/stats`。 |

### 集群与服务发现

| 配置项 | 默认值 | 说明 |
| --- | --- | --- |
| `WithSeed()` | `false` | 启用内置 Seed 控制面，负责集群成员注册、心跳保活与拓扑广播。 |
| `WithSeedAddr(addr string, retryInterval ...time.Duration)` | `""`（重试间隔 `3s`） | Edge 与 Domain 节点注册连接的 Seed 节点地址。 |
| `WithLabel(label string)` | `""` | 可读的节点标签，展示于集群元数据与 `/stats` 快照中。 |
| `WithNodeID(nodeID uint64)` | 操作系统 PID | 多 Edge 集群中用于 Snowflake 会话 ID 生成的唯一节点 ID（内部调用 `session.ResetNodeID`）。 |
| `WithRemoteServiceRoute(route cluster.RemoteServiceRoute)` | 随机选择 | 自定义确定性 Domain 节点路由函数，用于有状态分片。 |
| `WithRPCTimeout(d time.Duration)` | `10s` | 跨节点 gRPC 调用的上下文超时时间（`<= 0` 表示禁用超时）。 |
| `WithGRPCOptions(opts ...grpc.DialOption)` | 明文凭据 | 只影响拨号，不保护 gRPC 服务端。 |
| `WithClusterMTLS(caFile, certFile, keyFile string)` | 关闭 | 集群 RPC 双向认证；传入三个 PEM 文件。 [TLS 1.3](./transports_and_security.md) |
| `WithOnMemberRemoved(fn func(member cluster.Member))` | `nil` | 当集群成员主动注销或心跳超时下线时，在 Seed 节点触发的回调。 |
| `WithDiscovery(d cluster.Discovery)` | 内置 Seed | 注入外部服务发现实现（etcd、Consul、NATS、Kubernetes 等）。 |

### 哨兵错误与核心类型（`nano`）

| 符号 | 说明 |
| --- | --- |
| `nano.Logger` | `WithLogger` 接收的日志接口（`Println`、`Fatal`、`Fatalf`）。 |
| `nano.Group` / `nano.NewGroup(name)` | 并发安全会话分组（`Add`、`Leave`、`LeaveAll`、`Broadcast`、`Multicast`、`Member`、`Members`、`FindMember`、`Contains`、`Count`、`Close`）。 |
| `nano.ErrGroupClosed` | 对已关闭的 `Group` 执行操作或重复关闭时返回。 |
| `nano.ErrMemberNotFound` | 请求的会话或 UID 不存在于 `Group` 中时返回。 |
| `nano.ErrSessionDuplication` | 向 `Group` 中重复添加已存在的会话时返回。 |

## 组件注册与选项（`component`）

使用 `component.NewRegistry()` 创建注册表，并在调用 `reg.Register(comp, opts...)` 或 `nano.WithComponent(comp, opts...)` 时传入以下选项：

| 符号 | 说明 |
| --- | --- |
| `component.Base` | `component.Component`（`Init`、`AfterInit`、`BeforeShutdown`、`Shutdown`）的空操作默认实现。 |
| `component.SessionCloser` | 可选接口（`OnSessionClosed(s *session.Session)`），在会话关闭时于组件自身的调度车道上触发调用。 |
| `component.NewRegistry() *Registry` | 创建有序组件注册表，供 `nano.WithRegistry` 使用。 |
| `component.WithName(name string)` | 覆盖默认由结构体类型名推导的服务名。 |
| `component.WithNameFunc(fn func(string) string)` | 转换导出的处理器方法名（例如 `strings.ToLower`）。 |
| `component.WithDedicatedScheduler()` | 将组件绑定至其专属的单协程 `scheduler.Lane`。 |
| `component.WithKeyedScheduler(keyFn component.KeyFunc)` | 将组件绑定至按 `keyFn(s)` 分片的 `scheduler.KeyedQueue[string]`。 |
| `component.WithUIDScheduler()` | 按已绑定 UID 串行化的快捷方式（未绑定 UID 时回退到会话 ID）。 |
| `component.WithSessionScheduler()` | 按会话 ID 串行化的快捷方式。 |
| `component.WithConcurrent()` | 为无状态 I/O 组件的每次处理器调用启动独立协程并发执行。 |
| `component.WithSchedulerResolver(fn component.SchedulerResolverFunc)` | 在分发时按会话动态解析目标 `scheduler.Scheduler`。 |

## 核心运行时 API

### `session` 与 `*session.Session`

| 符号 / 方法 | 说明 |
| --- | --- |
| `s.ID() int64` / `s.UID() int64` | 返回 Snowflake 会话 ID 以及已绑定的业务用户 ID。 |
| `s.Bind(uid int64) error` | 为会话绑定正整数 UID（若 `uid < 1` 返回 `session.ErrInvalidUID`），标记会话为脏，并触发 `session.Lifetime.OnBound`（若开启 `WithSingleSession` 则自动顶号踢出旧会话）。 |
| `s.Context() context.Context` | 返回在 `Close()`、`Kick()` 或 `Lifetime.Close()` 执行时自动取消的上下文。 |
| `s.Respond(ctx context.Context, v any) error` | 使用 `ctx` 中携带的不可变请求 MID 回复客户端（重复回复返回 `session.ErrReplyAlreadySent`，Notify 请求返回 `session.ErrNoRequestMID`）。 |
| `s.Push(route string, v any) error` | 向客户端推送服务端主动事件。 |
| `s.Call(ctx, route, req, resp) error` | 位置透明 RPC：目标在本地时分发至目标组件车道（同车道调用直接内联以避免自死锁），在远端时经由 gRPC 转发。 |
| `s.Notify(route string, v any) error` | 向本地或远端服务发送会话级单向异步通知，直接返回路由与传输错误。 |
| `s.Sync() error` / `s.SyncIfDirty() error` / `s.MarkClean()` | 将 Domain 节点上修改的绑定 UID 与会话 KV 状态同步回源 Edge 节点；处理器完成后集群分发器会自动调用 `SyncIfDirty()`。 |
| `s.Kick(reason string) error` / `s.Close()` | 发送协议级 `packet.Kick` 并关闭连接，或静默关闭；两者均会取消 `s.Context()`。 |
| `s.RemoteAddr() net.Addr` / `s.Router() *session.Router` | 客户端真实远端地址及服务到 Domain 节点的粘性路由表（`Bind`、`Find`、`Delete`、`DeleteAddress`、`Addresses`）。 |
| `s.Set` / `s.Has` / `s.Delete` / `s.Clear` / `s.State` / `s.Restore` | 并发安全键值存储（`Set` 与 `Delete` 自动标脏）及类型化读取方法（`Int`、`Int8`..`Int64`、`Uint`、`Uint8`..`Uint64`、`Float32`、`Float64`、`String`、`Value`）。 |
| `session.FromContext(ctx)` / `MIDFromContext(ctx)` / `RouteFromContext(ctx)` | 从处理器 `context.Context` 中提取 `*Session`、不可变请求 MID 与路由名。 |
| `session.Connections` / `session.ResetNodeID(id uint64)` | 实时连接数追踪器与分布式 Snowflake ID 生成器（取代已移除的 `service` 包）。 |
| `session.Lifetime` | 全局生命周期钩子（`OnClosed`、`OnBound`、`Close`）。 |

### `scheduler`

| 符号 | 说明 |
| --- | --- |
| `scheduler.Run()` / `scheduler.Close()` | 启动（支持重启）与停止 Nano 全局主逻辑协程循环。 |
| `scheduler.Global()` / `scheduler.Concurrent()` | 返回全局 `IdentifiedScheduler` 或无状态每任务并发 `Scheduler`。 |
| `scheduler.Post(task)` / `scheduler.PostContext(ctx, task)` / `scheduler.QueueLen()` | 将闭包任务投递到全局调度器循环，并查询当前待处理队列深度。 |
| `scheduler.Every(interval, fn)` / `After(delay, fn)` / `Repeat(interval, count, fn)` / `ScheduleCondition(cond, fn)` | 在全局调度器上创建周期性、一次性、固定次数或自定义条件定时器。 |
| `scheduler.NewLane() *Lane` | 专属的带 panic 保护的单协程串行车道（`Schedule`、`After`、`Every`、`QueueLen`、`LaneID`、`Close`、`Closed`）。 |
| `scheduler.NewKeyedQueue[K]() *KeyedQueue[K]` | 泛型按 Key 串行化 FIFO 队列（`Enqueue`、`Submit`、`After`、`Every`、`Lane`、`ActiveKeys`、`Close`），支持 panic 隔离及空闲车道回收。 |
| `scheduler.Async[T](ctx, fn) *Result[T]` | 在车道外发起异步任务并返回强类型 Future，支持 `.Await(ctx)`、`.Then(fn)`、`scheduler.ThenMap`、`.Done()` 与 `scheduler.ReadyResult`。 |
| `scheduler.NewActor[K, S](factory) *Actor[K, S]` | 在串行车道上管理按 Key 划分的实体状态 `S`，提供 `scheduler.Do`、`Exec`、`Post`、`Delete`、`After`、`Every`、`Lane`、`ActiveKeys` 与 `Close`。 |
| `scheduler.FromContext(ctx)` / `WithScheduler(ctx, s)` / `LaneID(s)` / `LaneIDFromContext(ctx)` | 从上下文读取或附加当前活跃的 `Scheduler` 及车道标识。 |

### `codec`、`pipeline` 与 `nanotest`

| 包 / 符号 | 说明 |
| --- | --- |
| `codec.Protobuf()` / `codec.JSON()` | 内置无状态 `codec.Codec` 实现（默认为 `Protobuf()`），通过 `nano.WithCodec` 注入。 |
| `pipeline.New()` / `pipeline.HandlerFunc` / `pipeline.Middleware` | 可组合的 `Inbound()`/`Outbound()` 通道与基于 `func(ctx context.Context, s *session.Session, msg *pipeline.Message) error` 的环绕式中间件。 |
| `nanotest.NewSession()` / `nanotest.NewNetworkEntity()` | 创建并发安全的内存级 `*session.Session` 与可记录下发消息的 `*nanotest.NetworkEntity`，便于单元测试。 |
| `nanotest.NewRequestContext(s, mid, route, sched)` | 构造不可变请求 `context.Context`，用于单元测试中直接调用组件处理器。 |
