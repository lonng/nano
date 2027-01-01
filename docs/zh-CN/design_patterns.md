---
title: "设计模式"
description: "基于 Nano 构建无锁、高可扩展生产级游戏服务器的推荐架构模式与最佳实践。"
group: start
order: 20
---

# 设计模式

本指南总结了使用 Nano 构建结构清晰、高吞吐量生产级服务器的推荐架构模式。

## 1. 组件生命周期与依赖装配

按业务领域将代码拆分为高内聚的组件（如 `Auth`、`Lobby`、`Room`、`Inventory`），嵌入 `component.Base`，并合理划分各个生命周期阶段的职责：

- **`Init()`**：初始化内部数据结构（如 map、索引）并注入依赖。
- **`AfterInit()`**：注册 `session.Lifetime.OnClosed` / `OnBound` 回调，启动 `scheduler.NewTimer` 定时任务，并完成已初始化组件之间的相互引用。
- **`BeforeShutdown()`**：停止定时器、落盘脏数据，并向在线玩家发送停服通知。
- **`Shutdown()`**：关闭外部资源连接池（数据库、缓存、消息队列等）。

Nano 会严格按照组件注册顺序的**逆序**依次调用 `BeforeShutdown` 和 `Shutdown`，与 Go 的 `defer` 语义保持一致。

## 2. 单协程逻辑模型与异步 I/O

默认情况下，Nano 将所有组件处理器以及 `scheduler.Timer` 回调统一调度到单一主逻辑协程（`scheduler.Sched`）中顺序执行。

- **核心收益**：玩家表、房间状态、对局数据等业务内存状态可以直接在处理器与定时器中读写，无需加锁，从根本上杜绝锁竞争与死锁隐患。
- **黄金法则**：严禁在主调度协程中执行阻塞式 I/O（如 SQL 查询、Redis 访问、外部 HTTP 请求）。应当在独立工作协程中执行阻塞调用，再通过 `scheduler.PushTask` 将后续逻辑切回主调度协程：

```go
func (a *Account) LoadProfile(s *session.Session, req *LoadProfileReq) error {
	mid := s.LastMid()
	go func() {
		profile, err := a.repo.Fetch(req.UserID)
		scheduler.PushTask(func() {
			if err != nil {
				_ = s.ResponseMID(mid, &LoadProfileResp{Err: err.Error()})
				return
			}
			a.online[req.UserID] = profile
			_ = s.ResponseMID(mid, &LoadProfileResp{Profile: profile})
		})
	}()
	return nil
}
```

> [!TIP]
> 在启动异步协程前，务必先捕获 `mid := s.LastMid()`，并在回调中使用 `s.ResponseMID(mid, ...)` 回复，避免在异步操作尚未完成期间同一会话收到新请求而覆盖当前消息 ID。

## 3. 使用 `LocalScheduler` 扩展热点组件

当单逻辑协程成为 CPU 瓶颈（例如数百个活跃对战房间同时运行物理帧或 AI Tick）时，可以通过 `component.WithSchedulerName` 将特定组件绑定至会话级的独立调度器：

1. 注册组件时指定 `component.WithSchedulerName("room_sched")`。
2. 实现 `scheduler.LocalScheduler` 接口（`Schedule(task scheduler.Task)`），通常由单个协程持续消费带缓冲的任务通道（channel）。
3. 玩家加入房间时，将该房间的调度器挂载到会话上：`s.Set("room_sched", roomSched)`。

此后，Nano 会将该组件的请求直接分发到会话绑定的 `LocalScheduler` 上执行，既实现了房间级多核并发，又保留了单个房间内部的无锁编程体验。

## 4. 使用 `scheduler.KeyedQueue[K]` 实现按 Key 串行化

在多协程或多线程并行处理业务（包括多个 `LocalScheduler` 协作）时，如果针对**同一业务实体 Key**（如玩家钱包、公会仓库、对局结算）的操作必须严格按 FIFO 顺序串行执行，可以使用泛型队列 `scheduler.KeyedQueue[K comparable]`：

```go
q := scheduler.NewKeyedQueue[int64]()
defer q.Close()

err := q.Enqueue(s.UID(), func() {
	// 相同 UID 的任务严格串行执行；不同 UID 之间完全并发。
	// 任务内部的 panic 会被自动捕获，不会卡死当前队列通道。
})
```

`KeyedQueue` 原生支持带上下文取消的入队（`EnqueueContext`）、panic 隔离以及空闲 Key 队列的自动回收。

## 5. 横切关注点：中间件 vs. 消息管道

Nano 提供两层互补的拦截机制：

- **环绕式中间件（`nano.WithMiddleware`）**：包裹本地组件处理器执行（`func(next pipeline.HandlerFunc) pipeline.HandlerFunc`），非常适合统计接口耗时、结构化日志、链路追踪 Span、错误上下文增强以及路由级鉴权。
- **消息管道（`nano.WithPipeline`）**：
  - `Inbound()`：在路由分发前执行，返回非 nil 错误将短路后续处理器调用。
  - `Outbound()`：在 `Push`/`Response` 编码发送前执行，适用于载荷压缩、加密或下行流量统计。
- **集中式错误处理（`nano.WithErrorHandler`）**：统一接收处理器返回的非 nil 错误**以及**被捕获的处理器 panic，且运行在处理器所在的调度协程中，可直接安全调用 `s.Response` 向客户端返回统一格式的错误响应。

## 6. 使用 `nano.Group` 进行高效广播扇出

向多个会话推送消息时，应优先使用 `nano.Group`：

- `Group.Broadcast(route, v)` 仅对 `v` 序列化一次，再分发给分组内所有成员。
- `Group.Multicast(route, v, filter)` 同样仅序列化一次，只推送给满足 `filter(s) == true` 的会话。
- 在分布式集群中，`Group` 会按源 Edge 节点对 Domain 会话自动分组，每个 Edge 节点仅发送一次 `HandleBatchPush` RPC，而非逐一发送 `N` 次单推 RPC。
- 务必在 `session.Lifetime.OnClosed` 回调中调用 `group.Leave(s)`，及时清理断开的会话引用。

## 7. 分布式会话归属与跨节点调用

在多节点集群架构下：

- 当 Domain 节点调用 `s.Bind(uid)` 或修改需要持久同步回源 Edge 节点的会话键值数据时，务必调用 `s.Sync()` 完成同步。
- 需要获取强类型返回值或感知远端业务错误时，使用会话级同步 RPC：`s.Call(ctx, "Service.Method", req, &resp)`。
- 无需返回值的单向通知，使用 `s.RPC("Service.Method", payload)`（路由与传输层错误会直接返回给调用方）。
- 关于自定义分片、故障转移及可插拔服务发现，请参阅[分布式集群](./clustering.md)。
