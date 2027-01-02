---
title: "分布式集群"
description: "通过 Unified Node 架构跨 Unified、Seed、Edge 与 Domain 节点水平扩展 Nano，掌握 gRPC 路由、Session.Call、Session.Sync、自定义分片与可插拔服务发现。"
group: production
order: 10
---

# 分布式集群与 Unified Node 架构

Nano 采用 **Unified Node 架构**：每个进程运行同一套 `cluster.Node` 运行时，业务逻辑只需编写一次标准 `component.Component`。你可以从零 RPC 开销的单个 **Unified** 进程起步，随后无需重写任何处理器，即可按需水平拆分为通过 gRPC 协作的 **Seed**、**Edge** 与 **Domain** 节点。

![Nano Unified Node 架构图](../../media/architecture.svg)

## 节点角色

| 角色 | 配置方式 | 核心职责 |
| --- | --- | --- |
| **Unified** | `nano.Listen(addr, nano.WithRegistry(...))` / `nano.WithComponent(...)`（或叠加 `nano.WithSeed()` + `nano.WithClientAddr(...)` 实现弹性扩容） | 在单进程内同时承载客户端接入与全部领域组件。默认模式下不启动 gRPC 服务器，`s.Call` 直接分发至本地目标组件的调度车道，零 RPC 开销。 |
| **Seed** | `nano.WithSeed()` | 内置集群控制面：维护集群成员拓扑，广播 `NewMember` / `DelMember` 成员变更，监控节点心跳（`4 * Heartbeat` 超时剔除，可选 `nano.WithOnMemberRemoved` 钩子），并在 Seed 重启后引导各节点自愈重新注册。不承载业务流量，且可被 `nano.WithDiscovery` 完全替代。 |
| **Edge** | `nano.WithSeedAddr(seed)`（或 `nano.WithDiscovery`）+ `nano.WithClientAddr(addr)` | 面向客户端的有状态传输接入层，终结 TCP、TLS、WebSocket、WSS、Hybrid 或自定义 `cluster.Transport` 连接；处理握手与心跳、分配 Snowflake 会话 ID、通过 gRPC 转发远端路由，并扇出 `HandleBatchPush` 批量广播。 |
| **Domain** | `nano.WithSeedAddr(seed)`（或 `nano.WithDiscovery`）+ `nano.WithRegistry(...)` / `nano.WithComponent(...)`（不配置 `ClientAddr`） | 集群内部业务节点，托管有状态或无状态领域组件（`Room`、`Match`、`Inventory`、`Chat` 等），并通过源 Edge 节点透明向客户端响应、推送及协同通信。 |

> [!IMPORTANT]
> 部署多个 Edge 节点时，务必通过 `nano.WithNodeID(id)` 为每个 Edge 节点分配唯一的 Snowflake 节点 ID，以确保整个集群内的会话 ID 全局唯一。

## 支持的部署拓扑

1. **Unified（单进程全栈）**：单进程同时处理客户端连接与全部领域组件，零 gRPC 开销。非常适合本地开发、独立游戏或按区服单进程分片部署。
2. **Elastic Unified（单进程起步，弹性扩容就绪）**：在同一进程中组合使用 `nano.WithSeed()` + `nano.WithClientAddr(addr)` + `nano.WithRegistry(...)`（或 `nano.WithComponent(...)`）。初期作为单二进制运行，流量增长后可随时将额外的 `Edge` 或 `Domain` 节点指向其 `ServiceAddr` 无缝并入集群。
3. **Seed Cluster（零外部依赖三层集群）**：独立 `Seed` 控制面 + 水平扩展的 `Edge` 接入层 + 水平分片的 `Domain` 业务节点，节点间通过 gRPC 网格直接通信。
4. **Discovery Mesh（云原生 / 无 Seed 集群）**：完全省略内置 `Seed` 节点，在所有 `Edge` 与 `Domain` 节点上配置 `nano.WithDiscovery(d)`（对接 etcd、Consul、NATS 或 Kubernetes Endpoints）。

## 最小集群部署示例

> [!TIP]
> 你可以使用 [`nano init --template cluster`](./cli.md) 一键生成包含 `nano.yaml` 与 Docker Compose 配置的完整 Seed + Edge + Room 集群项目，并通过 `nano dev` 在本地运行全部节点。

```go
// 1. Seed 节点
nano.Listen("seed:24560",
	nano.WithSeed(),
	nano.WithLabel("seed"),
	nano.WithHealthAddr(":28080"),
)

// 2. Domain 节点（托管 "room" 组件）
nano.Listen("room-1:24562",
	nano.WithSeedAddr("seed:24560", 500*time.Millisecond),
	nano.WithLabel("room-1"),
	nano.WithComponent(&Room{}),
	nano.WithHealthAddr(":28082"),
)

// 3. Edge 节点（在 :24590 接收客户端连接）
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

## 真实会话镜像与自动 `Session.Sync()`

当 Edge 节点将客户端请求或通知转发到 Domain 节点时，Nano 会在 Domain 侧构造保留客户端真实身份信息的 `*session.Session` 镜像：

- `s.ID()` 与 Edge 节点分配的 Snowflake 会话 ID 完全一致。
- `s.UID()` 反映当前已绑定的用户 ID。
- `s.RemoteAddr()` 返回客户端的真实网络地址（而非 `0.0.0.0:0`）。

每当 Domain 处理器绑定 UID（`s.Bind(uid)`）或更新会话键值状态（`s.Set`、`s.Delete`、`s.Restore`、`s.Clear`）时，会话会自动将自身标记为脏，并在处理器执行结束后由 Nano 自动调用 **`s.SyncIfDirty()`** 将变更持久化回源 Edge 节点。仅当你需要在处理器中途立即同步（例如在调用下一个下游服务前），或在定时器／异步回调中修改了会话状态时，才需要手动调用 **`s.Sync()`**：

```go
func (r *Room) Join(ctx context.Context, s *session.Session, req *JoinReq) (*JoinResp, error) {
	if err := s.Bind(req.UID); err != nil {
		return nil, err
	}
	s.Set("room", req.Room)
	// 处理器完成后，Nano 会自动调用 s.SyncIfDirty() 同步至 Edge。
	return &JoinResp{UID: s.UID()}, nil
}
```

Domain 镜像初始只有身份信息，不会复制 Edge 的键值表。同步时与该镜像上次确认的 JSON 值比较，只发送变化的键和明确的删除项。JSON null 不等于删除。Clear 只移除该镜像曾同步的键，UID 0 不会解绑 Edge。每个键以最后应用的变更为准，不保证多键事务。同步失败或重叠时请重试。房间关系和恢复数据需要业务单独保存。

**滚动升级：** 先升级所有 Edge，再升级 Domain；回滚时先回退 Domain。旧 Domain 仍会发送完整快照。旧 Edge 不确认增量时，新 Domain 会返回错误。

## 位置透明调用与通知：`Session.Call` 与 `Session.Notify`

Nano 中所有跨服务调用都锚定在 `*session.Session` 上，完整保留用户归属、路由亲和性与生命周期联动清理能力——无论目标组件位于同一进程内还是远端 Domain 节点上：

### 同步请求-响应（`s.Call`）

当你需要从其他组件获取强类型响应或感知结构化错误时（Unified 进程内、Edge -> Domain 或 Domain -> Domain），使用 `s.Call(ctx, route, req, &resp)`：

- **本地目标**：分发至目标组件配置的调度车道（若当前已处于同一车道则直接内联执行，避免自死锁），保持与远端调用完全一致的串行隔离语义。
- **远端目标**：携带当前会话的身份、已绑定 UID 与粘性路由器信息，经由 gRPC 转发至目标节点。

```go
var resp ComputeResp
err := s.Call(ctx, "room.Compute", &ComputeReq{Text: "ping"}, &resp)
if err != nil {
	return err // 完整透传路由错误、RPC 超时及远端处理器业务错误
}
```

### 单向异步通知（`s.Notify`）

对于不需要响应载荷的异步通知，使用 `s.Notify(route, payload)`。路由与底层传输错误会直接返回给调用方：

```go
if err := s.Notify("audit.RecordLogin", &LoginEvent{UID: s.UID()}); err != nil {
	log.Printf("audit notify failed: %v", err)
}
```

所有跨节点 gRPC 调用均遵循 `nano.WithRPCTimeout` 配置的超时时间（默认 `10s`）。

## 粘性路由与自定义分片

当一个会话首次与某个服务的 Domain 实例通信后，Nano 会在 `s.Router()` 中记录该服务与目标节点的绑定关系，使后续同类请求自动路由到同一个有状态实例。

如需实现确定性分片（例如按 `s.UID()` 或对局 ID 哈希路由至多个 `room` 分片），可注册 `nano.WithRemoteServiceRoute`：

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

如需将在线会话迁移至新分片（例如玩家切换房间），只需调用 `s.Router().Delete("room")` 清除原有的粘性绑定即可。

## 跨 Edge 批量扇出推送

当 Domain 组件调用 `group.Broadcast(route, v)` 或 `group.Multicast(route, v, filter)` 时：

1. Nano 仅对载荷 `v` 序列化一次。
2. 所有目标会话按其所属的 `edgeAddr` 自动聚合（`session.BatchPusher`）。
3. Nano 向每个 Edge 节点仅发送**一次 `HandleBatchPush` gRPC 调用**，而非为每个玩家单独发起一次 RPC，大幅降低大房间或全服广播时的内网通信开销。

## 故障恢复与优雅清理

- **Domain 宕机故障转移**：当某个 Domain 节点超过 `4 * Heartbeat` 未上报心跳时，Seed 节点会将其剔除（触发可选的 `nano.WithOnMemberRemoved` 钩子）并向全集群广播 `DelMember`。所有 Edge 节点会自动清理 `s.Router()` 中指向失效地址的陈旧粘性绑定，使在线客户端无缝重新路由至存活的 Domain 实例。
- **Seed 重启自愈**：现有 Edge 与 Domain 节点会持续发送周期性心跳，在 Seed 节点重启后自动完成重新注册，全程不中断已有客户端长连接。
- **级联 `SessionClosed` 与同车道清理**：当客户端断开连接，或 Edge 节点收到 `SIGTERM` 执行 `Node.Shutdown()` 时，Nano 仅向该会话实际访问过的 Domain 节点下发 `SessionClosed`；Domain 节点还会将 `SessionClosed` 级联转发给 `s.Router()` 中记录的下游节点，确保多跳调用链中零会话泄漏。在每个节点上，实现了 `component.SessionCloser` 的组件会在与其消息处理器完全相同的串行调度车道上收到 `OnSessionClosed(s *session.Session)` 回调，实现无竞态的会话级状态清理。

## 可插拔服务发现（`cluster.Discovery`）

如需使用 etcd、Consul、NATS 或 Kubernetes Endpoints 等外部注册中心替代内置 Seed 节点，只需实现 `cluster.Discovery` 接口并通过 `nano.WithDiscovery(d)` 注入：

```go
type Discovery interface {
	Register(ctx context.Context, self *clusterpb.MemberInfo) ([]*clusterpb.MemberInfo, error)
	Unregister(ctx context.Context, serviceAddr string) error
	Watch(onAdd func(*clusterpb.MemberInfo), onRemove func(serviceAddr string))
	Close() error
}
```

配置 `WithDiscovery` 后，各节点将直接向自定义服务发现后端注册，并通过 `onAdd` / `onRemove` 回调实时响应拓扑变化与失效粘性路由清理。

官方与社区维护的第三方服务发现插件（如 etcd、Consul、NATS、Kubernetes）统一归属 [Nano Ecosystem](https://github.com/nano-ecosystem) 组织，以确保核心库 `nano-ecosystem/nano` 不引入外部注册中心依赖。
