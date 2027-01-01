---
title: "设计模式"
description: "Nano 开箱即无竞态并发模型、四级组件调度、无竞态异步 I/O、Actor 与位置透明调用的权威实践指南。"
group: start
order: 20
---

# 设计模式

Nano 围绕**开箱即无竞态（Pit-of-Success）并发模型**构建：你以最自然、最地道的方式编写的业务代码，天然具备无数据竞态、无死锁、位置透明的特性——无论它运行在单个 Unified 进程内，还是跨 Edge 与 Domain 节点水平扩展。

本指南系统介绍使用 Nano 构建生产级服务器的核心架构模式。

## 1. 开箱即无竞态并发模型

实时游戏与即时通讯服务器传统上饱受三类典型并发缺陷困扰：
1. **共享状态数据竞态**：消息处理器、定时器回调、异步 I/O 完成回调与会话断线钩子并发读写同一份业务状态。
2. **请求关联（MID）错乱**：异步处理器仍在等待数据库或 RPC 返回时，同一连接又收到后续新请求，导致响应消息 ID 被覆盖。
3. **跨组件死锁**：一个组件在串行协程中同步调用另一个位于同一串行协程的组件。

Nano 从机制构造上彻底消除上述三类隐患：

- **不可变请求上下文（`ctx`）**：每条入站请求都会获得携带 `*session.Session`（`session.FromContext`）、不可变请求消息 ID（`session.MIDFromContext`）、路由（`session.RouteFromContext`）以及当前调度器（`scheduler.FromContext`）的 `context.Context`。返回 `(*Resp, error)` 将自动使用该精确 MID 回复；显式调用 `s.Respond(ctx, v)` 则严格保证至多回复一次（重复回复返回 `session.ErrReplyAlreadySent`），并拒绝在 `Notify` 请求上回复（返回 `session.ErrNoRequestMID`）。
- **自动取消的会话上下文**：当 `s.Close()`、`s.Kick()` 或 `session.Lifetime.Close()` 执行时，`s.Context()` 会自动取消，而所有请求 `ctx` 均派生自 `s.Context()`——一旦玩家掉线，下游数据库查询与 RPC 会立即中止。
- **组件级串行车道**：每个组件在注册时声明一次并发层级。其处理器、`component.SessionCloser` 断线钩子、绑定车道的定时器以及 `scheduler.Async(...).Then(...)` 回调全部在组件**自身的调度车道**上执行。
- **位置透明的 `s.Call`**：跨组件调用 `s.Call(ctx, "Svc.Method", req, &resp)` 在目标位于本地时会分发至目标组件的调度车道（若当前已处于同一条精确车道，则**内联执行**以杜绝自死锁），在目标位于远端时则自动经由 gRPC 转发。

## 2. 组件生命周期与同车道断线清理

按业务领域将代码拆分为高内聚的组件（`Auth`、`Lobby`、`Room`、`Inventory`、`Guild`），嵌入 `component.Base`，并清晰划分各生命周期阶段的职责：

- **`Init()`**：分配内部 map、队列或 `scheduler.Actor` 实例并注入依赖。
- **`AfterInit()`**：启动定时器（`scheduler.Every`、`lane.Every`、`actor.Every`），并完成已初始化组件间的相互引用。
- **`BeforeShutdown()`**：停止定时器、刷写脏状态，并向在线玩家发送停服通知。
- **`Shutdown()`**：关闭外部资源连接池（数据库、缓存、消息队列）以及自定义 `scheduler.Lane` / `KeyedQueue` / `Actor` 实例。

Nano 会严格按照组件注册顺序的**逆序**依次调用 `BeforeShutdown` 和 `Shutdown`，与 Go 的 `defer` 语义保持一致。

### 优先使用 `component.SessionCloser` 而非全局 `OnClosed`

当组件采用专属车道或按 Key 调度器时，在全局 `session.Lifetime.OnClosed` 回调中修改组件内部 map 会引发跨协程数据竞态。请改为实现 `component.SessionCloser`：

```go
type Room struct {
	component.Base
	group   *nano.Group
	players map[int64]*Player
}

// OnSessionClosed 在 Room 自身的精确调度车道上运行——无需加锁。
func (r *Room) OnSessionClosed(s *session.Session) {
	delete(r.players, s.ID())
	_ = r.group.Leave(s)
}
```

> [!TIP]
> `session.Lifetime.OnClosed` 与 `session.Lifetime.OnBound` 仅应用于状态本身已并发安全的横切基础设施（如监控指标、审计日志、全局连接表）。组件自持状态请始终使用 `component.SessionCloser`。

## 3. 四级组件绑定调度

在通过 `nano.WithComponent` 或 `component.NewRegistry().Register` 注册组件时，按业务特征选择合适的并发隔离层级：

| 层级 | 配置选项 | 底层原语 | 适用场景 | 状态加锁要求 |
| --- | --- | --- | --- | --- |
| **1. 全局串行** | *（默认）* | `scheduler.Global()` | 大多数游戏逻辑、中小型服务器、同一循环内跨组件共享状态 | 无需加锁（单协程） |
| **2. 专属车道** | `component.WithDedicatedScheduler()` | `scheduler.Lane` | 独立热点子系统（匹配器、聊天中心、排行榜） | 组件内部无需加锁 |
| **3. 按 Key 串行车道** | `component.WithKeyedScheduler(fn)`<br>`component.WithUIDScheduler()`<br>`component.WithSessionScheduler()` | `scheduler.KeyedQueue[string]` | 按房间、按玩家或按公会跨多核并行扩展 | 同一 Key 内无需加锁 |
| **4. 无状态并发** | `component.WithConcurrent()` | 每请求独立协程 | 纯 I/O 网关、鉴权校验、只读数据库/HTTP 代理 | 必须无状态或自行并发安全 |
| **自定义解析器** | `component.WithSchedulerResolver(fn)` | 任意 `scheduler.Scheduler` | 动态按会话路由车道（例如直接路由至外部 `scheduler.Lane` 或 `actor.Lane(roomID)`） | 目标车道内无需加锁 |

```go
reg := component.NewRegistry()

// 第 1 级：全局单协程循环（默认）
reg.Register(NewLobby())

// 第 2 级：为匹配服务分配专属串行协程
reg.Register(NewMatchMaker(), component.WithDedicatedScheduler())

// 第 3 级：按会话上存储的 room_id 为每个房间分配独立串行车道
reg.Register(NewRoomService(), component.WithKeyedScheduler(func(s *session.Session) string {
	return s.String("room_id")
}))

// 第 3 级快捷方式：严格按 UID 或按会话 ID 串行化
reg.Register(NewInventory(), component.WithUIDScheduler())
reg.Register(NewSessionGate(), component.WithSessionScheduler())

// 第 4 级：无状态 I/O 每请求独立协程并发执行
reg.Register(NewAuthProxy(), component.WithConcurrent())

// 自定义解析器：直接路由到外部 Actor 或房间 Lane
reg.Register(NewArena(), component.WithSchedulerResolver(func(s *session.Session) scheduler.Scheduler {
	return arenaActor.Lane(s.String("arena_id"))
}))
```

### 车道绑定定时器

全局定时器（`scheduler.Every`、`scheduler.After`、`scheduler.Repeat`、`scheduler.ScheduleCondition`）统一在 `scheduler.Global()` 上触发。当你持有专属的 `scheduler.Lane`、`scheduler.KeyedQueue[K]` 或 `scheduler.Actor[K, S]` 时，务必通过车道自身创建定时器（`lane.Every`、`lane.After`、`queue.Every`、`queue.After`、`actor.Every`、`actor.After`），以确保定时回调与实体状态变更运行在**同一条串行车道**上。

## 4. 使用 `scheduler.Async` 与 `Result[T]` 实现无竞态异步 I/O

**串行车道（第 1–3 级）黄金法则**：严禁在共享串行协程上阻塞执行 SQL、Redis、HTTP 或磁盘 I/O。

Nano 提供 `scheduler.Async[T](ctx, fn) *scheduler.Result[T]`，并支持两种优雅的消费模式：

### 模式 A：非阻塞同车道续延（`.Then` / `ThenMap`）

在共享串行车道（`Global()`、`WithDedicatedScheduler()` 或按房间分片的车道）上，应使用 `.Then(...)`，这样在后台 I/O 执行期间车道可以继续处理其他玩家的请求。后台任务完成后，Nano 会将 `.Then(...)` 自动投递回从 `ctx` 捕获的**原发起请求的精确调度车道**：

```go
func (a *Account) LoadProfile(ctx context.Context, s *session.Session, req *LoadProfileReq) error {
	scheduler.Async(ctx, func(ctx context.Context) (*Profile, error) {
		// 在工作协程中执行；若客户端断开，ctx 会自动取消。
		return a.repo.Fetch(ctx, req.UserID)
	}).Then(func(profile *Profile, err error) error {
		// 自动切回 Account 的精确串行车道执行！
		if err != nil {
			return err // 自动在当前车道交由 nano.WithErrorHandler 处理。
		}
		a.online[req.UserID] = profile
		return s.Respond(ctx, &LoadProfileResp{Profile: profile})
	})
	return nil
}
```

可使用 `scheduler.ThenMap(res, transformFn)` 在最终 `.Then(...)` 或 `.Await(ctx)` 之前串联强类型结果转换。

> [!IMPORTANT]
> 由于 `ctx` 携带了不可变的请求 MID，在 `.Then(...)` 内调用 `s.Respond(ctx, ...)` 始终准确回复原发起请求——即便查询在途期间客户端又连续发送了五条新请求。从 `.Then(...)` 返回的非 nil 错误也会携带相同的 `ctx`、`s` 与 `route` 直接路由至 `nano.WithErrorHandler`。

### 模式 B：直线式等待（`Await(ctx)`）

在无状态并发处理器（`component.WithConcurrent()`）中，或在按 UID / 按会话隔离的车道里需要等待单个用户的并发 I/O 而不阻塞其他用户时，可以并发扇出多个异步任务并通过 `.Await(ctx)` 汇聚结果：

```go
func (p *ProfileGateway) Dashboard(ctx context.Context, s *session.Session, req *DashReq) (*DashResp, error) {
	profileRes := scheduler.Async(ctx, func(ctx context.Context) (*Profile, error) {
		return p.profiles.Fetch(ctx, req.UserID)
	})
	walletRes := scheduler.Async(ctx, func(ctx context.Context) (*Wallet, error) {
		return p.wallets.Fetch(ctx, req.UserID)
	})

	profile, err := profileRes.Await(ctx)
	if err != nil {
		return nil, err
	}
	wallet, err := walletRes.Await(ctx)
	if err != nil {
		return nil, err
	}
	return &DashResp{Profile: profile, Wallet: wallet}, nil
}
```

如需底层手动向全局循环投递任务，也可使用 `scheduler.Post(task)` 与 `scheduler.PostContext(ctx, task)`。

## 5. 使用 `KeyedQueue[K]` 与 `Actor[K, S]` 管理实体状态归属

### `scheduler.KeyedQueue[K]`

当需要在组件处理器之外实现按实体的严格 FIFO 顺序执行（例如后台 Webhook、跨服务回调或玩家钱包变更）时，可使用 `scheduler.KeyedQueue[K comparable]`：

```go
q := scheduler.NewKeyedQueue[int64]()
defer q.Close()

err := q.Submit(ctx, s.UID(), func() {
	// 相同 UID 的任务严格串行执行；不同 UID 之间完全并发。
	// 任务内部的 panic 会被自动捕获，不会卡死当前车道。
})
```

`KeyedQueue` 支持单向入队 `Enqueue(key, fn)`、上下文感知等待 `Submit(ctx, key, fn)`、车道绑定定时器 `After`/`Every`、`Lane(key)`、`ActiveKeys()`、panic 隔离以及空闲 Key 车道的自动回收。

### `scheduler.Actor[K, S]`

对于有状态的领域实体（对局、房间、公会、拍卖行），`scheduler.Actor[K, S]` 将 `KeyedQueue[K]` 与工厂函数惰性初始化结合在一起。调用方**绝不会**在 Actor 车道之外持有 `S` 的裸指针——从结构上彻底消除数据竞态：

```go
type RoomState struct {
	ID      string
	Players map[int64]string
	Tick    int
}

rooms := scheduler.NewActor(func(roomID string) *RoomState {
	return &RoomState{ID: roomID, Players: make(map[int64]string)}
})
defer rooms.Close()

// 在实体串行车道上执行强类型请求-响应操作：
count, err := scheduler.Do(ctx, rooms, "room-42", func(st *RoomState) (int, error) {
	st.Players[s.UID()] = "ready"
	return len(st.Players), nil
})

// 单向异步变更、返回 error 的 Exec、车道绑定定时器以及实体淘汰：
_ = rooms.Post("room-42", func(st *RoomState) { st.Tick++ })
_ = rooms.Exec(ctx, "room-42", func(st *RoomState) error { return nil })
tickTimer := rooms.Every("room-42", 100*time.Millisecond, func(st *RoomState) { st.Tick++ })
defer tickTimer.Stop()
_ = rooms.Delete("room-42")
```

## 6. 位置透明的跨组件调用（`s.Call` 与 `s.Notify`）

无论目标 `"Service"` 位于同一个 Unified 进程内，还是部署在集群另一端的独立 Domain 节点上，Nano 的 `s.Call(ctx, "Service.Method", req, &resp)` 调用方式完全一致：

```go
func (l *Lobby) QuickMatch(ctx context.Context, s *session.Session, req *QuickMatchReq) (*QuickMatchResp, error) {
	var invResp InventoryResp
	if err := s.Call(ctx, "Inventory.CheckTicket", &TicketReq{UID: s.UID()}, &invResp); err != nil {
		return nil, err
	}
	if !invResp.Valid {
		return nil, ErrNoTicket
	}
	s.Set("ticket_id", invResp.TicketID)
	// 在 Domain 节点上，QuickMatch 返回后会话变更会自动同步回 Edge！
	return &QuickMatchResp{Matched: true}, nil
}
```

`s.Call` 底层的安全分发机制：

1. **本地组件，不同车道**：Nano 将调用投递至目标组件的调度车道，并在遵循 `ctx` 取消的前提下等待其返回。
2. **本地组件，相同车道**：Nano 会比对 `scheduler.LaneIDFromContext(ctx)` 与目标车道 ID。若调用方**已运行在同一条精确串行车道**（例如两个均采用默认层级的组件共享 `scheduler.Global()`），Nano 会直接**内联执行**，而非向已阻塞的车道重新入队——自动杜绝自死锁。
3. **远端组件（集群模式）**：Nano 选择目标 Domain 节点（通过粘性 `s.Router()`、`WithRemoteServiceRoute` 或负载均衡），携带 `ctx` 超时截止时间通过 gRPC 转发请求，并解码强类型响应或远端业务错误。

### 自动脏会话同步与 `s.Notify`

- **自动脏状态同步**：调用 `s.Bind(uid)`、`s.Set(k, v)` 或 `s.Delete(k)` 会自动将当前会话标记为脏。在 Domain 节点上处理器执行完毕后，集群分发器会自动调用 `s.SyncIfDirty()` 将更新后的 UID 与 KV 状态推送回源 Edge 节点。仅当你需要在处理器中途、调用下一个依赖该状态的远端服务前立即同步时，才需要显式调用 `s.Sync()`。
- **单向异步通知**：无需响应载荷时请使用 `s.Notify("Analytics.Track", event)`（路由与传输层错误仍会直接返回给调用方）。

关于自定义分片、故障转移与可插拔 `cluster.Discovery`，请参阅[分布式集群](./clustering.md)。

## 7. 横切关注点：中间件、消息管道与统一错误处理

Nano 清晰区分传输层帧拦截与处理器级拦截：

- **环绕式中间件（`nano.WithMiddleware`）**：使用三参数 `pipeline.HandlerFunc`（`func(ctx context.Context, s *session.Session, msg *pipeline.Message) error`）包裹本地处理器执行。非常适合耗时统计、结构化日志、OpenTelemetry Span、限流以及路由级鉴权。
- **消息管道（`nano.WithPipeline`）**：
  - `Inbound()`：在处理器分发前执行；返回错误将直接短路后续执行。
  - `Outbound()`：在下行 `Push`/`Respond` 编码发送前执行；适用于载荷压缩、加密或下行带宽统计。
- **集中式错误处理（`nano.WithErrorHandler`）**：

```go
nano.WithErrorHandler(func(ctx context.Context, s *session.Session, route string, err error) {
	log.Printf("route=%s sid=%d err=%v", route, s.ID(), err)
	if _, ok := session.MIDFromContext(ctx); ok {
		_ = s.Respond(ctx, &ErrorResp{Message: err.Error()})
	}
})
```

`WithErrorHandler` 会统一接收处理器返回的非 nil 错误、被捕获的处理器 panic，**以及** `Result.Then` 回调返回的非 nil 错误——且始终运行在处理器对应的调度车道上，因此直接调用 `s.Respond(ctx, ...)` 回复客户端完全安全。

## 8. 广播扇出（`nano.Group`）与单元测试（`nanotest`）

### 使用 `nano.Group` 实现合并广播

向多个会话推送消息时，应优先使用 `nano.Group`：

- `Group.Broadcast(route, v)` 通过已配置的 `codec.Codec` 仅对 `v` 序列化一次，再分发给分组内所有成员。
- `Group.Multicast(route, v, filter)` 同样仅序列化一次，只推送给满足 `filter(s)` 的会话。
- 在分布式集群中，`Group` 会按源 Edge 节点对 Domain 会话自动分组，每个 Edge 节点仅发送一次 `HandleBatchPush` RPC，而非逐一发送 `N` 次单推 RPC。
- 在 `OnSessionClosed(s *session.Session)`（`component.SessionCloser`）中清理分组关系，避免残留失效引用。

### 使用 `nanotest` 编写毫秒级无套接字单元测试

借助 `nanotest` 包，无需启动真实网络监听即可在毫秒内确定性地测试处理器、中间件与异步流程：

```go
s, entity := nanotest.NewSession()
ctx := nanotest.NewRequestContext(s, 42, "room.join", scheduler.Global())

resp, err := room.Join(ctx, s, &JoinReq{Room: "alpha"})
// 可直接断言 resp、entity.FindResponseByMID(42)、entity.FindResponseByRoute("onMembers")、
// entity.Kicked()、entity.KickReason() 或 entity.Closed()。
```
