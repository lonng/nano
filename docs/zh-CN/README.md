# Nano

[![CI][ci-badge]][ci-url]
[![Go Reference][pkg-badge]][pkg-url]
[![Go Report Card][report-badge]][report-url]
[![Website][site-badge]][site-url]
[![License: MIT][license-badge]][license-url]

[English](../../README.md) | **简体中文** | [繁體中文](../zh-TW/README.md) | [日本語](../ja/README.md) | [한국어](../ko/README.md) | [Español](../es/README.md)

[ci-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml/badge.svg?branch=main
[ci-url]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml
[pkg-badge]: https://pkg.go.dev/badge/github.com/nano-ecosystem/nano.svg
[pkg-url]: https://pkg.go.dev/github.com/nano-ecosystem/nano
[report-badge]: https://goreportcard.com/badge/github.com/nano-ecosystem/nano
[report-url]: https://goreportcard.com/report/github.com/nano-ecosystem/nano
[site-badge]: https://img.shields.io/badge/docs-nanogg.dev-0d9488.svg
[site-url]: https://nanogg.dev
[license-badge]: https://img.shields.io/badge/license-MIT-blue.svg
[license-url]: ../../LICENSE

Nano 是一个轻量级、高性能的 Go 游戏服务器网络框架。它提供清晰的组件化架构、紧凑的二进制通信协议、开箱即无竞态（Pit-of-Success）的组件级并发调度以及内置的 gRPC 分布式集群能力，让你专注于玩法与业务逻辑，而无需反复编写繁琐的网络底层代码。

完整在线文档请访问 **[nanogg.dev](https://nanogg.dev)**，或直接在仓库中阅读 [`docs/zh-CN/`](./get_started.md)（支持六种语言）。

Nano 非常适合实时多人在线游戏、社交游戏、手游后端以及各类规模的交互式 WebSocket 服务。

欢迎加入社区交流：[Discord](https://discord.gg/eHEDrBH5PV) | [Reddit](https://www.reddit.com/r/nanolabs/)

## 核心特性

- **组件化架构**：将业务处理函数组织为可复用的组件，提供完整的生命周期钩子（`Init`、`AfterInit`、`BeforeShutdown`、`Shutdown`）、同车道断线清理（`component.SessionCloser`）、上下文感知的环绕式中间件（`WithMiddleware`）、统一错误处理（`WithErrorHandler`）以及基于反射的标准三参数路由自动发现。
- **开箱即无竞态并发与四级调度**：默认在可重启的单一主逻辑协程（`scheduler.Global()`）上顺序执行处理器——天然消除游戏业务逻辑中的锁竞争；也可按组件灵活扩展为专属串行车道（`component.WithDedicatedScheduler()`）、按 Key 串行车道（`component.WithKeyedScheduler`、`WithUIDScheduler`、`WithSessionScheduler`）或无状态并发执行（`component.WithConcurrent()`），并由 `scheduler.Async`/`Result`、`scheduler.KeyedQueue[K]` 与 `scheduler.Actor[K, S]` 提供支撑。
- **灵活的传输层与连接治理**：原生支持裸 TCP（明文及通过 `WithTLS` 启用的 TLS）、WebSocket（`WithWebSocket`）、单端口 TCP+WebSocket 混合复用（`WithHybridTransport`）、可插拔 `cluster.Transport`（如 KCP/QUIC），并内置最大连接数限制（`WithMaxConnections`）、握手超时控制与 IP 过滤。
- **Unified Node 架构与内置分布式集群**：既可在单个零 RPC 开销的 **Unified** 进程内运行全部角色，也可通过 gRPC 水平扩展至 **Seed**（或可插拔 `cluster.Discovery`）、**Edge** 与 **Domain** 节点——支持位置透明的 `s.Call`、单向异步通知 `s.Notify`、自动脏会话同步（`s.SyncIfDirty` / `s.Sync`）、粘性会话路由、跨 Edge 批量推送及服务端主动踢人（`s.Kick`）。
- **官方 CLI（`nano`）**：基于 Cobra（`spf13/cobra`）构建并内置 Shell 自动补全；支持快速初始化 Unified 或集群项目（`nano init`）、生成组件与集群节点（`nano add`）、在本地通过 `/readyz` 就绪门控与热重载运行多节点拓扑（`nano dev`），以及实时查看 `/stats` 状态（`nano stats`）。
- **可插拔编解码、管道与可观测性**：通过 `nano.WithCodec` 内置 Protocol Buffers（`codec.Protobuf()`，默认）与 JSON（`codec.JSON()`）编解码器、带版本缓存的路由字典压缩、支持合并组播/广播的会话分组、上下文感知的上下行消息管道、指标采集钩子（`WithMetrics`）以及 `/healthz` / `/readyz` / `/stats` 探针端点（`WithHealthAddr`）。

## 架构概览

Nano 将传输层分帧、消息拦截管道、组件级调度器与可选的 gRPC 集群路由清晰解耦：

![Nano 架构图](../../media/architecture.svg)

一个 Nano 服务器由一个或多个[组件](./get_started.md#组件)构成，每个组件通过 `<Component>.<Handler>` 路由对外暴露处理方法。当客户端发送请求（Request）或通知（Notify）时，Nano 会解码数据包、执行上行管道钩子、通过已配置的 `codec.Codec` 反序列化载荷，并将调用分发至目标组件的调度车道，或通过 gRPC 转发至远端 Domain 节点。

处理器采用标准的 Go 三参数签名：

- `ctx context.Context`：携带 `*session.Session`、不可变的请求消息 ID（`session.MIDFromContext`）、路由（`session.RouteFromContext`）以及当前活跃的 `scheduler.Scheduler`，并在会话关闭时自动取消。
- `s *session.Session`：代表已连接的客户端会话，保存并发安全的连接级状态数据。
- `req *PayloadType` 或 `raw []byte`：反序列化后的请求载荷结构体，或原始网络层二进制字节切片。

在处理器中直接返回 `(*Resp, error)` 即可自动使用 `ctx` 中的不可变消息 ID 回复客户端，也可通过 `s.Respond(ctx, payload)` 显式回复；使用 `s.Push("eventName", payload)` 主动推送服务端事件；使用 `s.Call(ctx, "Service.Method", req, &resp)` 或 `s.Notify("Service.Method", payload)` 位置透明地调用本地或远端服务；使用 `s.Kick("reason")` 优雅踢出客户端。

## 环境要求

- Go 1.26 或更高版本

## 安装

安装 Go 框架库：

```bash
go get github.com/nano-ecosystem/nano
```

你还可以选装官方 `nano` CLI，用于快速初始化项目、本地编排多节点集群（`nano dev`）以及查看实时 `/stats`（`nano stats`）：

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano init --template cluster --module github.com/acme/mygame mygame
cd mygame && go mod tidy && nano dev
```

完整命令列表（`init`、`add`、`dev`、`stats`、`proto`、`template`、`doctor`）请参阅 [Nano CLI 指南](./cli.md)。

## 快速上手

```go
package main

import (
	"context"
	"net/http"
	"strings"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/session"
)

type (
	Room struct {
		component.Base
		group *nano.Group
	}

	UserMessage struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	}

	JoinResponse struct {
		Code   int    `json:"code"`
		Result string `json:"result"`
	}
)

func NewRoom() *Room {
	return &Room{group: nano.NewGroup("room")}
}

// OnSessionClosed 在客户端断开时于 Room 自身的调度车道上执行。
func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}

func (r *Room) Join(_ context.Context, s *session.Session, _ []byte) (*JoinResponse, error) {
	if err := s.Bind(s.ID()); err != nil {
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
	nano.Listen(":3250",
		nano.WithWebSocket(),
		nano.WithWSPath("/nano"),
		nano.WithCheckOrigin(func(_ *http.Request) bool { return true }),
		nano.WithCodec(codec.JSON()),
		nano.WithComponent(
			NewRoom(),
			component.WithName("room"),
			component.WithNameFunc(strings.ToLower),
		),
	)
}
```

### 处理异步耗时任务

切勿在串行调度车道上直接执行阻塞式 I/O（如数据库查询或外部 HTTP 请求）。使用 `scheduler.Async` 发起异步操作，并通过 `.Then(...)` 自动切回**原发起请求的精确调度车道**继续执行——无需手动启动 goroutine、加互斥锁或手动记录 MID：

```go
func (m *PlayerManager) Login(ctx context.Context, s *session.Session, req *LoginRequest) error {
	scheduler.Async(ctx, func(ctx context.Context) (*Player, error) {
		return db.QueryPlayer(ctx, req.PlayerID)
	}).Then(func(player *Player, err error) error {
		if err != nil {
			return err // 自动在当前调度车道上交由 nano.WithErrorHandler 处理
		}
		m.players[player.ID] = player
		return s.Respond(ctx, &LoginResponse{Player: player})
	})
	return nil
}
```

### 分布式集群

Nano 采用 **Unified Node 架构**（`Unified`、`Seed`、`Edge`、`Domain`）。你可以从单个 Unified 进程起步，随后无需重写组件处理器，即可将有状态的 **Edge** 接入节点与 **Domain** 业务服务节点拆分为基于 gRPC 通信的水平扩展集群——`s.Call` 会位置透明地在本地目标车道执行或经由 gRPC 转发至远端，且会话变更在处理器返回时自动同步回 Edge。

完整可运行的集群代码请参考[分布式聊天室集群示例](../../examples/cluster)与[自定义远端服务路由示例](../../examples/customroute)。

## 包结构一览

| 包名 | 职责说明 |
| --- | --- |
| `nano` | 服务器启动与优雅退出入口（`Listen`、`Shutdown`）、函数式配置项 `Option`、`Logger` 及会话分组 `Group` |
| `cluster` | 集群节点 `Node` 生命周期、TCP/WebSocket/Hybrid 接入处理、gRPC 成员管理与连接池 |
| `component` | 组件生命周期接口（`Base`、`SessionCloser`）、`Registry` 注册表、四级调度选项及处理器自动发现 |
| `session` | 客户端会话状态管理、UID 绑定、不可变请求上下文、自动脏状态同步、Snowflake `Connections`、粘性路由器及关闭回调钩子 |
| `scheduler` | 可重启的全局调度器（`Run`、`Post`）、定时器（`Every`、`After`、`Repeat`、`ScheduleCondition`）、`Lane`、`KeyedQueue[K]`、`Actor[K, S]` 与 `Async`/`Result` |
| `pipeline` | 可组合的上下文感知上行/下行拦截器（`HandlerFunc`）与环绕式中间件 `Middleware` |
| `codec` | 可插拔 `Codec` 编解码接口，内置 `Protobuf()`（默认）与 `JSON()` 实现 |
| `nanotest` | 并发安全的内存级 `NetworkEntity`、`NewSession` 与 `NewRequestContext`，便于编写处理器单元测试 |
| `cmd/nano` | 官方基于 Cobra 的 `nano` CLI 工具（`init`、`add`、`dev`、`stats`、`proto`、`template`、`doctor`、`completion`） |

## 文档导航

你可以访问交互式文档站点 **[nanogg.dev](https://nanogg.dev)**，或直接在仓库中查阅以下指南：

| 指南 | 内容概览 |
| --- | --- |
| [快速开始](./get_started.md) | 核心概念、三参数处理器、组件、会话、分组及完整聊天室实战 |
| [Nano CLI](./cli.md) | 项目脚手架（`init`）、代码生成（`add`）、本地集群编排（`dev`）、`stats` 与 `doctor` |
| [设计模式](./design_patterns.md) | 开箱即无竞态并发、四级调度、`Async`/`Result`、`Actor`、`SessionCloser` 与位置透明 `s.Call` |
| [通信协议](./communication_protocol.md) | 报文分帧、握手协商（`user`、`500`/`501`、`dictVersion`）、心跳与 `Kick` |
| [路由压缩](./route_compression.md) | 2 字节路由字典编码与基于 SHA-256 `dictVersion` 的重连缓存 |
| [分布式集群](./clustering.md) | Unified Node 架构（`Unified`/`Seed`/`Edge`/`Domain`）、自动脏状态同步、`Session.Call`、自定义分片、批量推送与 `Discovery` |
| [传输层与安全](./transports_and_security.md) | TCP、原生 TCP TLS 1.2+、WS/WSS、单端口混合传输、自定义 `Transport`、连接治理与 `SingleSession` |
| [可观测性与运维](./observability_and_operations.md) | `MetricsHooks`、`/healthz`/`/readyz`/`/stats`、Kubernetes 部署、优雅退出与 E2E 测试 |
| [配置参考](./configuration_reference.md) | 完整的 `nano.Option`、`component.Option`、`session`、`scheduler`、`codec`、`pipeline` 与 `nanotest` API 参考 |
| [API 参考（pkg.go.dev）](https://pkg.go.dev/github.com/nano-ecosystem/nano) | 自动生成的 Go 包文档 |

## 客户端 SDK 与示例项目

### 客户端 SDK

- **JavaScript**：[nano-websocket-client](https://github.com/nano-ecosystem/nano-websocket-client)、[nano-egret-client](https://github.com/nano-ecosystem/nano-egret-client)
- **TypeScript / Cocos Creator**：[nano-client-ts](https://github.com/adoontheway/nano-client-ts)

### 生态与第三方插件

官方第三方插件、外部集成（如基于 etcd / Consul / NATS / Kubernetes 的 `cluster.Discovery` 服务发现插件、KCP / QUIC 等自定义 `cluster.Transport` 传输插件、Prometheus / OpenTelemetry `cluster.Metrics` 导出器以及自定义编解码器）和客户端 SDK 统一维护在 **[Nano Ecosystem](https://github.com/nano-ecosystem)** 组织下，以确保核心库 `github.com/nano-ecosystem/nano` 始终保持轻量与极简依赖。

### 示例项目

- [WebSocket 聊天室](../../examples/demo/chat) — 约 100 行 Go 代码实现的完整聊天服务器
- [小蝌蚪实时互动 Demo](../../examples/demo/tadpole) — 实时多人浏览器互动示例
- [分布式集群聊天室](../../examples/cluster) — 多节点 Seed、Edge 与 Chat Domain 服务协作示例
- [自定义远端服务路由](../../examples/customroute) — 自定义 Domain 分片路由选择示例
- [Nano 麻将服务器](https://github.com/nano-ecosystem/nanoserver) — 真实生产级多人游戏服务器

## 开发指南

### 运行单元测试

```bash
make test
# 或直接执行：
go test -v -race -count=1 ./...
```

### 容器化端到端（E2E）测试

Nano 在 [`tests/e2e`](../../tests/e2e/README.md) 中提供了一套多拓扑容器化 E2E 测试套件，覆盖 Unified 节点 TCP/TLS/Hybrid 传输、多节点分片集群、`examples/cluster`、容器故障注入混沌测试以及高并发压测：

```bash
make e2e-unified-tcp-tls
make e2e-cluster-sharded
make e2e-chaos
# 或依次运行全部拓扑：
make e2e
```

### 代码检查与格式化

```bash
make vet
make lint
```

### 重新生成 Protocol Buffers 代码

安装 Protocol Buffers 编译器及 Go 插件：

```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
```

执行以下命令重新生成集群 gRPC 定义：

```bash
make proto
```

### 性能基准测试

```bash
make bench
# 或直接执行：
go test -v -tags benchmark ./benchmark/io
```

## AI 与 Agent 适配

Nano 为使用框架的应用开发者以及参与仓库建设的贡献者均提供了原生 AI 友好支持：

- **仓库级 AI 指南**：[AGENTS.md](../../AGENTS.md)（由 [CLAUDE.md](../../CLAUDE.md) 自动引入，并同步提供 [.github/copilot-instructions.md](../../.github/copilot-instructions.md)）
- **Agent Skills（`skills/`）**：浏览 [Skills 目录](../../skills/README.md) 或执行 `npx skills add nano-ecosystem/nano` 一键安装（涵盖 Nano 应用与集群开发，以及符合规范的 PR、Issue、E2E 测试与多语言文档协作）
- **机器可读站点端点**：[nanogg.dev/llms.txt](https://nanogg.dev/llms.txt)、[nanogg.dev/agents.md](https://nanogg.dev/agents.md) 与 [nanogg.dev/skills.json](https://nanogg.dev/skills.json)

## 参与贡献

欢迎提交 Issue 和 Pull Request！提交前请先阅读 [CONTRIBUTING.md](../../CONTRIBUTING.md)。

## 开源协议

Nano 基于 [MIT License](../../LICENSE) 开源发布。
