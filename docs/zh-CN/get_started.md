---
title: "快速开始"
description: "从零构建你的第一个 Nano 实时服务器，掌握组件、三参数处理器、会话、分组与中间件等核心能力。"
group: start
order: 10
---

# 快速开始

Nano 是一个用 Go 编写的实时游戏服务器框架。你可以在单个进程中运行组件，也可以把组件分布到通过 gRPC 通信的多个节点上。 可以直接使用 [CLI](./cli.md) 和测试，也可以让 AI 助手协作。[运维指南](./observability_and_operations.md) 说明了如何检查就绪状态、哪些功能需要适配器。开发时不依赖 AI 服务或 Kubernetes。

## 前置要求

- **Go 1.26 或更高版本**
- 熟悉基本的 Go Modules 使用方式

本教程的完整可运行版本位于 [`examples/demo/chat`](../../examples/demo/chat)。

## 安装

```bash
go get github.com/nano-ecosystem/nano
```

安装 [CLI](./cli.md) 生成带测试的项目：

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano init --template unified mygame
```

## 核心概念

### 组件

Nano 应用由一组低耦合的**组件（Component）**拼装而成。每个组件均实现 `component.Component` 接口，提供四个生命周期钩子：

- `Init()` — 在服务器启动阶段、开始接收客户端流量之前执行。
- `AfterInit()` — 在所有已注册组件的 `Init()` 均执行完毕后调用。
- `BeforeShutdown()` — 服务器开始优雅退出时，按注册顺序的**逆序**执行。
- `Shutdown()` — 在所有 `BeforeShutdown()` 钩子完成后，按注册顺序的**逆序**执行。

只需嵌入 `component.Base` 即可获得默认的空实现，按需重写对应钩子。如果你的组件维护了连接级状态（如房间成员或玩家映射表），请实现 `component.SessionCloser`（`OnSessionClosed(s *session.Session)`），这样断线清理会自动在组件**自身的调度车道**上运行，无需手动加互斥锁：

```go
type Room struct {
	component.Base
	group *nano.Group
}

func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}
```

你可以使用 `nano.WithComponent(comp, opts...)` 逐个注册组件，或先通过 `component.NewRegistry()` 组装注册表再传入 `nano.WithRegistry(reg)`。

### 处理器

**处理器（Handler）**是组件上用于响应客户端消息的导出方法。只要方法符合以下四种标准三参数签名之一，Nano 即可在启动时通过反射自动发现并注册：

```go
// 请求-响应处理器：返回 (*Resp, error) 将使用 ctx 中携带的不可变请求消息 ID 自动回复。
func (r *Room) Join(ctx context.Context, s *session.Session, req *JoinReq) (*JoinResp, error) {
	return &JoinResp{Result: "success"}, nil
}

// 通知（或手动回复）处理器：仅返回 error，或显式调用 s.Respond(ctx, resp)。
func (r *Room) Message(ctx context.Context, s *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

// 原始载荷处理器：直接接收网络层字节切片（返回 ([]byte, error) 或 error）。
func (r *Room) Ping(ctx context.Context, s *session.Session, raw []byte) ([]byte, error) {
	return raw, nil
}
```

Nano 默认采用 Protocol Buffers（`codec.Protobuf()`）。如需使用 JSON，可传入 `nano.WithCodec(codec.JSON())`，也可提供任意自定义 `codec.Codec` 实现。

### 路由

**路由（Route）**用于定位服务端处理器或客户端推送事件：

- **客户端到服务端路由**采用 `<Service>.<Handler>` 格式（例如 `room.message` 或 `Room.Message`），可通过 `component.WithName` 与 `component.WithNameFunc` 自定义命名规则。
- **服务端到客户端路由**用于标识服务端主动推送的事件名称（例如 `onMessage`、`onNewUser`）。

### 会话

`*session.Session` 代表一个活跃的客户端连接，提供以下能力：

- 全局唯一的 Snowflake 会话 ID（`s.ID()`）以及可选的业务用户绑定（`s.Bind(uid)` / `s.UID()`，当 `uid < 1` 时返回 `session.ErrInvalidUID`）。
- 并发安全的连接级键值存储（`s.Set`、`s.Has`、`s.Delete`、`s.String`、`s.Int64`、`s.State`、`s.Restore`）。
- 请求上下文集成：`s.Context()`（在 `Close()` / `Kick()` 时自动取消）、`s.Respond(ctx, v)`（防重复回复返回 `session.ErrReplyAlreadySent`，在 Notify 上下文中调用返回 `session.ErrNoRequestMID`）、`session.MIDFromContext(ctx)`、`session.RouteFromContext(ctx)` 与 `session.FromContext(ctx)`。
- 客户端消息收发（`s.Push`、`s.Kick("reason")`）以及位置透明的服务调用（`s.Call(ctx, "Service.Method", req, &resp)`、`s.Notify("Service.Method", payload)`）。
- Domain 节点自动脏会话同步：`s.Bind`、`s.Set` 与 `s.Delete` 会自动标记会话为脏，集群分发器会在处理器执行结束后自动调用 `s.SyncIfDirty()`（如需在处理器中途立即同步，也可显式调用 `s.Sync()`）。
- 全局生命周期事件钩子（`session.Lifetime.OnClosed`、`session.Lifetime.OnBound`）。

### 分组

`*nano.Group` 用于维护一组具名会话集合，提供高效的广播（`Broadcast`）和条件组播（`Multicast`）扇出能力（在调用 `Close()` 后继续操作将返回 `nano.ErrGroupClosed`）。每次调用仅序列化一次消息载荷，并分发至所有匹配的会话。在分布式集群模式下，发往同一 Edge 节点的推送会自动合并为单次批量 RPC（`HandleBatchPush`）。

### 消息类型

| 类型 | 方向 | 说明 |
| --- | --- | --- |
| **Request** | 客户端 -> 服务端 | 通过 `ctx` 中不可变的消息 ID 关联；返回 `(*Resp, error)` / `([]byte, error)` 或通过 `s.Respond(ctx, v)` 回复。 |
| **Response** | 服务端 -> 客户端 | 携带相同消息 ID，用于回复客户端的 `Request`。 |
| **Notify** | 客户端 -> 服务端 | 单向通知消息（Fire-and-Forget），无需服务端响应（调用 `s.Respond` 会返回 `session.ErrNoRequestMID`）。 |
| **Push** | 服务端 -> 客户端 | 服务端主动推送的事件消息，通过 `s.Push`、`Group.Broadcast` 或 `Group.Multicast` 发送。 |

## 构建聊天室服务器

下面的示例通过 `nano.WithHybridTransport()` 在 `:3250` 单端口同时接入裸 TCP 和 WebSocket 客户端，结合 `nano.WithMiddleware` 记录处理器耗时，通过 `component.SessionCloser` 在同车道清理断线会话，并通过 `nano.WithErrorHandler` 返回结构化错误响应：

```go
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
)

type (
	Room struct {
		component.Base
		group *nano.Group
		timer *scheduler.Timer
	}

	UserMessage struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	}

	NewUser struct {
		Content string `json:"content"`
	}

	AllMembers struct {
		Members []int64 `json:"members"`
	}

	JoinResponse struct {
		Code   int    `json:"code"`
		Result string `json:"result"`
	}

	ErrorResponse struct {
		Error string `json:"error"`
	}
)

func NewRoom() *Room {
	return &Room{group: nano.NewGroup("room")}
}

func (r *Room) AfterInit() {
	r.timer = scheduler.Every(time.Minute, func() {
		log.Printf("active room members: %d", r.group.Count())
	})
}

func (r *Room) BeforeShutdown() {
	if r.timer != nil {
		r.timer.Stop()
	}
}

// OnSessionClosed 实现 component.SessionCloser，并在 Room 自身的调度车道上执行。
func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}

func (r *Room) Join(_ context.Context, s *session.Session, _ []byte) (*JoinResponse, error) {
	if err := s.Bind(s.ID()); err != nil {
		return nil, err
	}
	if err := s.Push("onMembers", &AllMembers{Members: r.group.Members()}); err != nil {
		return nil, err
	}
	if err := r.group.Broadcast("onNewUser", &NewUser{
		Content: fmt.Sprintf("User %d joined the room", s.UID()),
	}); err != nil {
		return nil, err
	}
	if err := r.group.Add(s); err != nil {
		return nil, err
	}
	return &JoinResponse{Result: "success"}, nil
}

func (r *Room) Message(_ context.Context, _ *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

func main() {
	reg := component.NewRegistry()
	reg.Register(
		NewRoom(),
		component.WithName("room"),
		component.WithNameFunc(strings.ToLower),
	)

	nano.Listen(":3250",
		nano.WithHybridTransport(),
		nano.WithWSPath("/nano"),
		nano.WithCheckOrigin(func(_ *http.Request) bool { return true }),
		nano.WithCodec(codec.JSON()),
		nano.WithRegistry(reg),
		nano.WithHealthAddr(":18080"),
		nano.WithMiddleware(func(next pipeline.HandlerFunc) pipeline.HandlerFunc {
			return func(ctx context.Context, s *session.Session, msg *pipeline.Message) error {
				start := time.Now()
				err := next(ctx, s, msg)
				log.Printf("route=%s sid=%d duration=%s err=%v", msg.Route, s.ID(), time.Since(start), err)
				return err
			}
		}),
		nano.WithErrorHandler(func(ctx context.Context, s *session.Session, _ string, err error) {
			if _, ok := session.MIDFromContext(ctx); ok {
				_ = s.Respond(ctx, &ErrorResponse{Error: err.Error()})
			}
		}),
	)
}
```

## 测试你的服务器

### 使用 `nanotest` 编写处理器单元测试

借助 `nanotest.NewSession()` 与 `nanotest.NewRequestContext(...)`，无需打开真实网络套接字即可直接对组件处理器进行单元测试：

```go
func TestRoomJoin(t *testing.T) {
	room := NewRoom()
	s, entity := nanotest.NewSession()
	ctx := nanotest.NewRequestContext(s, 1, "room.join", nil)

	resp, err := room.Join(ctx, s, nil)
	if err != nil {
		t.Fatalf("Join failed: %v", err)
	}
	if resp.Result != "success" || entity.FindResponseByRoute("onMembers") == nil {
		t.Fatalf("unexpected join result: %+v", resp)
	}
}
```

### 真实客户端连接与运行态诊断

你可以使用任意官方 Nano 客户端 SDK——[Go](https://github.com/nano-ecosystem/nano-client-go)、[TypeScript/JavaScript](https://github.com/nano-ecosystem/nano-client-ts)、[Python](https://github.com/nano-ecosystem/nano-client-python)、[C#/.NET & Unity](https://github.com/nano-ecosystem/nano-client-csharp) 或 [Rust](https://github.com/nano-ecosystem/nano-client-rust)——编写集成测试、压测机器人或游戏客户端。例如在 Go 中使用 `github.com/nano-ecosystem/nano-client-go`：

```go
ctx := context.Background()
c, err := nanoclient.DialWS(ctx, "ws://127.0.0.1:3250/nano")
// 或在同一端口通过裸 TCP 连接：
// c, err := nanoclient.DialTCP(ctx, "127.0.0.1:3250")
```

通过 `nano.WithHealthAddr(":18080")` 开启的健康检查服务，你可以随时查看运行时诊断信息：

```bash
curl http://127.0.0.1:18080/healthz
curl http://127.0.0.1:18080/readyz
curl http://127.0.0.1:18080/stats
```

## 下一步

- 阅读 [Nano CLI](./cli.md)，了解如何快速初始化 Unified 或多节点集群并通过 `nano dev`、`nano stats` 在本地运行调试。
- 阅读[设计模式](./design_patterns.md)，深入掌握 Nano 的四级调度、`scheduler.Async`/`Result`、`scheduler.Actor`、`SessionCloser` 与位置透明 `s.Call`。
- 阅读[通信协议](./communication_protocol.md)与[路由压缩](./route_compression.md)，掌握底层二进制报文结构。
- 阅读[分布式集群](./clustering.md)，了解如何水平扩展至 `Unified`、`Seed`、`Edge` 与 `Domain` 节点架构。
