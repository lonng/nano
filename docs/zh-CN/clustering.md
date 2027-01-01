---
title: "分布式集群"
description: "通过 Coordinator、Gate 与 Backend 多节点架构实现 Nano 水平扩展，掌握 gRPC 路由、Session.Call、Session.Sync、自定义分片与可插拔服务发现。"
group: production
order: 10
---

# 分布式集群

Nano 无需重写业务组件处理器，即可从单机服务器平滑扩展为多节点分布式集群。客户端长连接统一由 **Gate** 网关节点承载，而游戏玩法与领域服务则运行在可水平扩展的 **Backend** 后端节点上，节点间通过 gRPC 高效通信。

![Nano 架构图](../../media/architecture.svg)

## 节点角色

| 角色 | 配置方式 | 核心职责 |
| --- | --- | --- |
| **Coordinator** | `nano.WithCoordinator()` | 维护集群成员拓扑，广播 `NewMember` / `DelMember` 成员变更，监控节点心跳（`4 * Heartbeat` 超时剔除），并支持 Coordinator 重启后成员自动重新注册。 |
| **Gate** | `nano.WithAdvertiseAddr(coordinator)` + `nano.WithClientAddr(addr)` | 承载客户端 TCP、TLS、WebSocket 或 Hybrid 连接，处理握手与心跳，分配 Snowflake 会话 ID，并将远端路由通过 gRPC 转发至后端节点。 |
| **Backend** | `nano.WithAdvertiseAddr(coordinator)`（不配置 `ClientAddr`） | 托管有状态或无状态业务组件（`Room`、`Match`、`Inventory`、`Chat` 等），并通过源 Gate 网关透明向客户端响应或推送消息。 |

> [!IMPORTANT]
> 部署多个 Gate 节点时，务必通过 `nano.WithNodeID(id)` 为每个网关分配唯一的 Snowflake 节点 ID，以确保整个集群内的会话 ID 全局唯一。

## 最小集群部署示例

> [!TIP]
> 你可以使用 [`nano init --template cluster`](./cli.md) 一键生成包含 `nano.yaml` 与 Docker Compose 配置的完整 Coordinator + Gate + Room 集群项目，并通过 `nano dev` 在本地运行全部节点。

```go
// 1. Coordinator 节点
nano.Listen("coordinator:34567",
	nano.WithCoordinator(),
	nano.WithLabel("coordinator"),
	nano.WithHealthAddr(":18080"),
)

// 2. Backend 节点（托管 "room" 组件）
nano.Listen("room-1:34580",
	nano.WithAdvertiseAddr("coordinator:34567", 500*time.Millisecond),
	nano.WithLabel("room-1"),
	nano.WithComponents(roomComponents),
	nano.WithHealthAddr(":18082"),
)

// 3. Gate 节点（在 :24590 接收客户端连接）
nano.Listen("gate-1:34570",
	nano.WithAdvertiseAddr("coordinator:34567", 500*time.Millisecond),
	nano.WithClientAddr(":24590"),
	nano.WithHybridTransport(true),
	nano.WithNodeID(11),
	nano.WithLabel("gate-1"),
	nano.WithComponents(gateComponents),
	nano.WithHealthAddr(":18081"),
)
```

## 真实会话镜像与 `Session.Sync()`

当 Gate 将客户端请求或通知转发到 Backend 节点时，Nano 会在后端构造保留客户端真实身份信息的 `*session.Session` 镜像：

- `s.ID()` 与 Gate 分配的 Snowflake 会话 ID 完全一致。
- `s.UID()` 反映当前已绑定的用户 ID。
- `s.RemoteAddr()` 返回客户端的真实网络地址（而非 `0.0.0.0:0`）。

如果后端节点调用了 `s.Bind(uid)` 或更新了需要持久化回源 Gate 节点的会话键值状态（如 `s.Set("tier", "vip")`），请显式调用 **`s.Sync()`**：

```go
func (r *Room) Join(s *session.Session, req *JoinReq) error {
	if err := s.Bind(req.UID); err != nil {
		return err
	}
	s.Set("room", req.Room)
	if err := s.Sync(); err != nil {
		return err
	}
	return s.Response(&JoinResp{UID: s.UID()})
}
```

## 会话级服务间 RPC：`Session.Call` 与 `Session.RPC`

Nano 中所有跨节点调用都锚定在 `*session.Session` 上，完整保留用户归属、路由亲和性与生命周期联动清理能力：

### 同步请求-响应（`s.Call`）

当你需要从其他服务（Gate -> Backend 或 Backend -> Backend）获取强类型响应或感知远端结构化错误时，使用 `s.Call(ctx, route, req, &resp)`：

```go
var resp ComputeResp
err := s.Call(ctx, "room.Compute", &ComputeReq{Text: "ping"}, &resp)
if err != nil {
	return err // 完整透传路由错误、RPC 超时及远端处理器业务错误
}
```

### 单向异步通知（`s.RPC`）

对于不需要响应载荷的异步通知，使用 `s.RPC(route, payload)`。路由与底层传输错误会直接返回给调用方：

```go
if err := s.RPC("audit.RecordLogin", &LoginEvent{UID: s.UID()}); err != nil {
	log.Printf("audit RPC failed: %v", err)
}
```

所有跨节点 gRPC 调用均遵循 `nano.WithRPCTimeout` 配置的超时时间（默认 `10s`）。

## 粘性路由与自定义分片

当一个会话首次与某个服务的后端实例通信后，Nano 会在 `s.Router()` 中记录该服务与目标节点的绑定关系，使后续同类请求自动路由到同一个有状态实例。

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

## 跨网关批量扇出推送

当后端组件调用 `group.Broadcast(route, v)` 或 `group.Multicast(route, v, filter)` 时：

1. Nano 仅对载荷 `v` 序列化一次。
2. 所有目标会话按其所属的 `gateAddr` 自动聚合（`session.BatchPusher`）。
3. Nano 向每个 Gate 节点仅发送**一次 `HandleBatchPush` gRPC 调用**，而非为每个玩家单独发起一次 RPC，大幅降低大房间或全服广播时的内网通信开销。

## 故障恢复与级联清理

- **后端宕机故障转移**：当某个后端节点超过 `4 * Heartbeat` 未上报心跳时，Coordinator 会将其剔除并向全集群广播 `DelMember`。所有 Gate 节点会自动清理 `s.Router()` 中指向失效地址的陈旧粘性绑定，使在线客户端无缝重新路由至存活的后端实例。
- **Coordinator 重启自愈**：现有 Gate 与 Backend 节点会持续发送周期性心跳，在 Coordinator 重启后自动完成重新注册，全程不中断已有客户端长连接。
- **级联 `SessionClosed` 通知**：当客户端断开连接，或 Gate 收到 `SIGTERM` 执行 `Node.Shutdown()` 时，Nano 仅向该会话实际访问过的后端节点下发 `SessionClosed`；后端节点还会将 `SessionClosed` 级联转发给 `s.Router()` 中记录的下游节点，确保多跳调用链中零会话泄漏。

## 可插拔服务发现（`cluster.Discovery`）

如需使用 etcd、Consul、NATS 或 Kubernetes Endpoints 等外部注册中心替代内置 Coordinator，只需实现 `cluster.Discovery` 接口并通过 `nano.WithDiscovery(d)` 注入：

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
