---
title: "配置参考"
description: "完整的 nano.Option、component.Option、session 方法与 scheduler 原语 API 配置参考手册。"
group: reference
order: 10
---

# 配置参考

本手册完整收录了 `nano` 包中的所有服务器配置项、`component` 包的组件注册选项，以及 `session` 与 `scheduler` 的核心运行时 API。

## 服务器选项（`nano.Option`）

通过 `nano.Listen(addr, opts...)` 传入以下函数式配置项。

### 核心与序列化

| 配置项 | 默认值 | 说明 |
| --- | --- | --- |
| `WithComponents(c *component.Components)` | 空 | 注册当前节点托管的本地业务组件集合。 |
| `WithSerializer(s serialize.Serializer)` | `protobuf.NewSerializer()` | 指定处理器参数、响应及推送消息的序列化器（`serialize/protobuf` 或 `serialize/json`）。 |
| `WithDictionary(dict map[string]uint16)` | 禁用 | 静态路由压缩字典，自动计算 16 位 SHA-256 `dictVersion` 摘要。 |
| `WithTimerPrecision(d time.Duration)` | `1s` | 全局调度器定时器精度间隔；若 `< 1ms` 会触发 panic。 |
| `WithDebugMode()` | `false` | 开启详细的内部连接与消息调试日志。 |
| `WithLogger(l log.Logger)` | 标准库 `log` | 替换 Nano 内部日志实现。 |

### 传输层与 TLS

| 配置项 | 默认值 | 说明 |
| --- | --- | --- |
| `WithClientAddr(addr string)` | 单机模式下为 `addr` | Gate 或单机节点面向客户端的 TCP/WebSocket 监听地址。 |
| `WithIsWebsocket(enable bool)` | `false` | 启用 WebSocket（`ws://` 或 `wss://`）传输替代裸 TCP。 |
| `WithHybridTransport(enable bool)` | `false` | 启用单端口裸 TCP + WebSocket 混合协议复用。 |
| `WithWSPath(path string)` | `""`（`"/"`） | WebSocket HTTP 升级挂载路径（例如 `"/nano"`）。 |
| `WithCheckOriginFunc(fn func(*http.Request) bool)` | 允许全部来源 | WebSocket 握手请求的 Origin 校验函数。 |
| `WithTLSConfig(cert, key string)` | 明文 | 为原生 TCP TLS 与 WSS 监听器统一启用 TLS 1.2+ 加密。（`WithTSLConfig` 作为向后兼容别名保留。） |
| `WithTransport(t cluster.Transport)` | `cluster.TCPTransport` | 注入基于 `net.Listener` 的自定义传输层（如 KCP、QUIC、Unix Socket）。 |

### 握手、连接治理与性能调优

| 配置项 | 默认值 | 说明 |
| --- | --- | --- |
| `WithHeartbeatInterval(d time.Duration)` | `30s` | 客户端心跳周期（超时时间为 `2 * d`）及集群成员心跳保活间隔（超时剔除时间为 `4 * d`）。 |
| `WithHandshakeTimeout(d time.Duration)` | `0`（不限制） | 对新建立连接施加读超时截止时间，直至收到 `HandshakeAck`。 |
| `WithHandshakeValidator(fn)` | 空实现 | 在完成握手前校验客户端发来的握手 JSON 字节。 |
| `WithHandshakeHandler(fn)` | `nil` | 校验握手字节，并可返回自定义 `"user"` 元数据对象或 `*cluster.HandshakeError`（`500`/`501`）。 |
| `WithMaxConnections(n int64)` | `0`（不限制） | 限制当前节点允许承载的最大并发客户端连接数。 |
| `WithIPFilter(fn func(net.Addr) bool)` | `nil` | 客户端接入 IP 过滤回调；返回 `false` 时立即拒绝连接。 |
| `WithSingleSession(reason ...string)` | 禁用 | 同一 UID 重复绑定时自动踢出旧会话（默认原因：`"duplicate login"`）。 |
| `WithWriteBacklog(size int)` | `16` | 单会话下行发送通道容量；`<= 0` 的值将被忽略。 |
| `WithWriteFlushInterval(d time.Duration)` | `0`（立即刷写） | 开启单会话 TCP 写合并缓冲，每隔 `d`（或缓冲达到 64 KiB 时）刷写一次。 |

### 拦截器、错误处理与可观测性

| 配置项 | 默认值 | 说明 |
| --- | --- | --- |
| `WithPipeline(p pipeline.Pipeline)` | `nil` | 挂载上行（Inbound）与下行（Outbound）消息拦截管道。 |
| `WithMiddleware(mw ...pipeline.Middleware)` | 无 | 追加环绕式中间件，作用于每个本地组件处理器执行前后。 |
| `WithErrorHandler(fn)` | 记录错误日志 | 当处理器返回错误或发生 panic 时，在处理器所在调度协程中触发调用。 |
| `WithMetrics(m cluster.Metrics)` | `nil` | 挂载连接生命周期与请求延迟监控回调（`cluster.MetricsHooks`）。 |
| `WithHealthAddr(addr string)` | 禁用 | 启动内置 HTTP 诊断服务，暴露 `/healthz`、`/readyz` 与 `/stats`。 |

### 集群与服务发现

| 配置项 | 默认值 | 说明 |
| --- | --- | --- |
| `WithMaster()` | `false` | 将当前节点配置为内置集群 Master 节点。 |
| `WithAdvertiseAddr(addr string, retry ...time.Duration)` | `""`（重试间隔 `3s`） | Gate 与 Backend 节点注册连接的 Master 服务地址。 |
| `WithLabel(label string)` | `""` | 可读的节点标签，展示于集群元数据与 `/stats` 快照中。 |
| `WithNodeId(id uint64)` | 进程 PID | 多 Gate 集群中用于 Snowflake 会话 ID 生成的唯一节点 ID。 |
| `WithCustomerRemoteServiceRoute(fn)` | 随机选择 | 自定义确定性远端服务路由函数，用于有状态分片。 |
| `WithRPCTimeout(d time.Duration)` | `10s` | 跨节点 gRPC 调用的上下文超时时间（`<= 0` 表示不设超时）。 |
| `WithGrpcOptions(opts ...grpc.DialOption)` | 明文凭据 | 追加跨节点 gRPC 拨号选项（如配置 mTLS 证书）。 |
| `WithUnregisterCallback(fn)` | `nil` | 当集群成员主动注销或心跳超时下线时，在 Master 节点触发的回调。 |
| `WithDiscovery(d cluster.Discovery)` | 内置 Master | 注入外部服务发现实现（etcd、Consul、NATS、Kubernetes 等）。 |

## 组件注册选项（`component.Option`）

通过 `components.Register(comp, opts...)` 传入以下选项：

| 选项 | 说明 |
| --- | --- |
| `component.WithName(name string)` | 覆盖默认由结构体类型名推导的服务名。 |
| `component.WithNameFunc(fn func(string) string)` | 转换导出的处理器方法名（例如 `strings.ToLower`）。 |
| `component.WithSchedulerName(key string)` | 将该组件的请求分发至会话中键名为 `key` 的 `scheduler.LocalScheduler`。 |

## 核心运行时 API

### `*session.Session`

| 方法 | 说明 |
| --- | --- |
| `ID() int64` / `UID() int64` | 返回 Snowflake 会话 ID 以及已绑定的业务用户 ID。 |
| `Bind(uid int64) error` | 为会话绑定正整数 UID，并触发 `session.Lifetime.OnBound`（若开启 `WithSingleSession` 则自动顶号踢出旧会话）。 |
| `Response(v any) error` / `ResponseMID(mid uint64, v any) error` | 回复当前请求，或向显式捕获的指定消息 ID 发送响应。 |
| `Push(route string, v any) error` | 向客户端推送服务端主动事件。 |
| `Call(ctx, route, req, resp) error` | 向本地或远端服务发起会话级同步 RPC，并自动解码强类型响应。 |
| `RPC(route string, v any) error` | 向远端服务发送会话级单向通知，直接返回路由与传输错误。 |
| `Sync() error` | 将后端节点上修改的绑定 UID 与会话 KV 状态同步回源 Gate 节点。 |
| `Kick(reason string) error` | 发送协议级 `packet.Kick` 通知并关闭客户端连接。 |
| `Close()` | 直接关闭会话，不发送 `Kick` 帧。 |
| `RemoteAddr() net.Addr` | 返回客户端真实远端地址（在后端节点同样完整保留）。 |
| `Router() *session.Router` | 访问服务到后端节点的粘性路由表（`Bind`、`Find`、`Delete`、`DeleteAddress`、`Addresses`）。 |
| `Set` / `Remove` / `Clear` / `State` / `Restore` | 并发安全的类型化会话 KV 存取方法（`Int`、`Int64`、`String`、`Bool`、`Float64`、`Value` 等）。 |

### `scheduler`

| 符号 | 说明 |
| --- | --- |
| `scheduler.PushTask(task)` | 将闭包任务投递到 Nano 单一主逻辑协程队列中执行。 |
| `scheduler.QueueLen() int` | 返回全局调度队列当前的待处理任务深度。 |
| `scheduler.NewTimer(interval, fn)` / `NewAfterTimer(delay, fn)` | 创建在主调度协程中执行的周期性或一次性定时器。 |
| `scheduler.LocalScheduler` | 支持房间级或实体级并发调度的扩展接口（`Schedule(Task)`）。 |
| `scheduler.NewKeyedQueue[K]()` | 泛型按 Key 串行化 FIFO 队列，支持 `Enqueue`、`EnqueueContext`、panic 隔离及空闲队列回收。 |
