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

Nano 是一个轻量级、高性能的 Go 游戏服务器网络框架。它提供清晰的组件化架构、紧凑的二进制通信协议、单协程逻辑调度以及开箱即用的 gRPC 分布式集群能力，让你专注于玩法与业务逻辑，而无需反复编写繁琐的网络底层代码。

完整在线文档请访问 **[nanogg.dev](https://nanogg.dev)**，或直接在仓库中阅读 [`docs/zh-CN/`](./get_started.md)（支持六种语言）。

Nano 非常适合实时多人在线游戏、社交游戏、手游后端以及各类高并发交互式 WebSocket 服务。

欢迎加入社区交流：[Discord](https://discord.gg/eHEDrBH5PV) | [Reddit](https://www.reddit.com/r/nanolabs/)

## 核心特性

- **组件化架构**：将业务处理函数组织为可复用的组件，提供完整的生命周期钩子（`Init`、`AfterInit`、`BeforeShutdown`、`Shutdown`）、环绕式中间件（`WithMiddleware`）、统一错误处理（`WithErrorHandler`）以及基于反射的自动路由注册。
- **单协程顺序调度**：默认在单一主逻辑协程中顺序执行所有处理器与定时器，天然消除游戏业务逻辑中的锁竞争；同时提供按组件绑定的 `scheduler.LocalScheduler` 和 `scheduler.KeyedQueue`，满足高并发场景的横向扩展需求。
- **灵活的传输层与连接治理**：原生支持裸 TCP（明文与 TLS）、WebSocket（WS/WSS）、单端口 TCP+WebSocket 混合复用（`WithHybridTransport`）以及可插拔 `cluster.Transport`（如 KCP/QUIC），并内置最大连接数限制（`WithMaxConnections`）、握手超时控制与 IP 过滤。
- **Unified Node 架构与内置分布式集群**：既可在单个零 RPC 开销的 **Unified** 进程内运行全部角色，也可通过 gRPC 水平扩展至 **Seed**（或可插拔 `cluster.Discovery`）、**Edge** 与 **Domain** 节点，提供粘性会话路由、会话状态同步（`s.Sync`）、会话级请求-响应 RPC（`s.Call`）、跨 Edge 批量推送及服务端主动踢人（`s.Kick`）。
- **官方 CLI（`nano`）**：基于 Cobra（`spf13/cobra`）构建并内置 Shell 自动补全；支持快速初始化 Unified 或集群项目（`nano init`）、生成组件与集群节点（`nano add`）、在本地通过 `/readyz` 就绪门控与热重载运行多节点拓扑（`nano dev`），以及实时查看 `/stats` 状态（`nano stats`）。
- **可插拔序列化、管道与可观测性**：内置 Protocol Buffers（默认）与 JSON 序列化器、带版本缓存的路由字典压缩、支持合并广播/组播的会话分组、上下行消息管道、指标采集钩子（`WithMetrics`）以及 `/healthz` / `/readyz` / `/stats` 探针端点（`WithHealthAddr`）。

## 架构概览

Nano 将传输层分帧、消息拦截管道、单协程组件执行引擎与可选的 gRPC 集群路由清晰解耦：

![Nano 架构图](../../media/architecture.svg)

一个 Nano 服务器由一个或多个[组件](./get_started.md#组件)构成，每个组件通过 `<Component>.<Handler>` 路由对外暴露处理方法。当客户端发送请求（Request）或通知（Notify）时，Nano 会解码数据包、执行上行管道钩子、将载荷反序列化为处理器参数类型，并分发至本地调度器执行，或通过 gRPC 转发至远端 Domain 节点：

- `*session.Session`：代表已连接的客户端会话，维护连接级状态数据。
- `*PayloadType` 或 `[]byte`：反序列化后的请求结构体，或原始二进制字节切片。

在处理器内部，你可以使用 `s.Response(payload)` 响应客户端、使用 `s.Push("eventName", payload)` 主动推送事件、使用 `s.Call(ctx, "Service.Method", req, &resp)` 或 `s.RPC("Service.Method", payload)` 发起会话级远端服务调用，或使用 `s.Kick("reason")` 优雅踢出客户端。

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
	"net/http"
	"strings"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/serialize/json"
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

func (r *Room) AfterInit() {
	session.Lifetime.OnClosed(func(s *session.Session) {
		_ = r.group.Leave(s)
	})
}

func (r *Room) Join(s *session.Session, _ []byte) error {
	if err := s.Bind(s.ID()); err != nil {
		return err
	}
	if err := r.group.Add(s); err != nil {
		return err
	}
	return s.Response(&JoinResponse{Result: "success"})
}

func (r *Room) Message(_ *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

func main() {
	components := &component.Components{}
	components.Register(
		NewRoom(),
		component.WithName("room"),
		component.WithNameFunc(strings.ToLower),
	)

	nano.Listen(":3250",
		nano.WithWebSocket(true),
		nano.WithWSPath("/nano"),
		nano.WithCheckOriginFunc(func(_ *http.Request) bool { return true }),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithComponents(components),
	)
}
```

### 处理异步耗时任务

请勿在主逻辑协程中直接执行阻塞 I/O（如数据库查询或外部 HTTP 请求）。应当在独立协程中完成耗时操作，再通过 `scheduler.PushTask` 将状态变更安全切回主调度协程：

```go
func (m *PlayerManager) Login(s *session.Session, req *LoginRequest) error {
	go func() {
		player, err := db.QueryPlayer(req.PlayerID)
		scheduler.PushTask(func() {
			if err != nil {
				_ = s.Response(&LoginResponse{Error: err.Error()})
				return
			}
			m.players[player.ID] = player
			_ = s.Push("Player.LoginSuccess", &LoginResponse{Player: player})
		})
	}()
	return nil
}
```

### 分布式集群

Nano 采用 **Unified Node 架构**（`Unified`、`Seed`、`Edge`、`Domain`）。你可以从单个 Unified 进程起步，随后无需重写组件处理器，即可将有状态的 **Edge** 接入节点与 **Domain** 业务服务节点拆分为基于 gRPC 通信的水平扩展集群。

完整可运行的集群代码请参考[分布式聊天室集群示例](../../examples/cluster)与[自定义远端服务路由示例](../../examples/customerroute)。

## 包结构一览

| 包名 | 职责说明 |
| --- | --- |
| `nano` | 服务器启动与优雅退出入口（`Listen`、`Shutdown`）、函数式配置项 `Option` 及会话分组 `Group` |
| `cluster` | 集群节点 `Node` 生命周期、TCP/WebSocket 接入处理、gRPC 成员管理与连接池 |
| `component` | 组件生命周期接口及基于反射的处理器自动发现机制 |
| `session` | 客户端会话状态管理、UID 绑定、粘性服务路由器及断开回调钩子 |
| `scheduler` | 单协程任务队列、定时器以及 `LocalScheduler` 扩展接口 |
| `pipeline` | 可组合的上行与下行消息拦截器 |
| `serialize` | 可插拔 `Serializer` 序列化接口，内置 `protobuf` 与 `json` 实现 |
| `service` | 实时连接数统计与分布式 Snowflake 会话 ID 生成器 |
| `mock` | 基于内存的 `NetworkEntity` 测试替身，便于编写处理器单元测试 |
| `cmd/nano` | 官方基于 Cobra 的 `nano` CLI 工具（`init`、`add`、`dev`、`stats`、`proto`、`template`、`doctor`、`completion`） |

## 文档导航

你可以访问交互式文档站点 **[nanogg.dev](https://nanogg.dev)**，或直接在仓库中查阅以下指南：

| 指南 | 内容概览 |
| --- | --- |
| [快速开始](./get_started.md) | 核心概念、组件、处理器、会话、分组及完整聊天室实战 |
| [Nano CLI](./cli.md) | 项目脚手架（`init`）、代码生成（`add`）、本地集群编排（`dev`）、`stats` 与 `doctor` |
| [设计模式](./design_patterns.md) | 单协程调度、异步 I/O、`LocalScheduler`、`KeyedQueue`、中间件与管道 |
| [通信协议](./communication_protocol.md) | 报文分帧、握手协商（`user`、`500`/`501`、`dictVersion`）、心跳与 `Kick` |
| [路由压缩](./route_compression.md) | 2 字节路由字典编码与基于 SHA-256 `dictVersion` 的重连缓存 |
| [分布式集群](./clustering.md) | Unified Node 架构（`Unified`/`Seed`/`Edge`/`Domain`）、`Session.Sync`、`Session.Call`、自定义分片、批量推送与 `Discovery` |
| [传输层与安全](./transports_and_security.md) | TCP、原生 TCP TLS 1.2+、WS/WSS、单端口混合传输、自定义 `Transport`、连接治理与 `SingleSession` |
| [可观测性与运维](./observability_and_operations.md) | `MetricsHooks`、`/healthz`/`/readyz`/`/stats`、Kubernetes 部署、优雅退出与 E2E 测试 |
| [配置参考](./configuration_reference.md) | 完整的 `nano.Option`、`component.Option`、`session` 与 `scheduler` API 参考 |
| [API 参考（pkg.go.dev）](https://pkg.go.dev/github.com/nano-ecosystem/nano) | 自动生成的 Go 包文档 |

## 客户端 SDK 与示例项目

### 客户端 SDK

- **JavaScript**：[nano-websocket-client](https://github.com/nano-ecosystem/nano-websocket-client)、[nano-egret-client](https://github.com/nano-ecosystem/nano-egret-client)
- **TypeScript / Cocos Creator**：[nano-client-ts](https://github.com/adoontheway/nano-client-ts)

### 生态与第三方插件

官方第三方插件、外部集成（如基于 etcd / Consul / NATS / Kubernetes 的 `cluster.Discovery` 服务发现插件、KCP / QUIC 等自定义 `cluster.Transport` 传输插件、Prometheus / OpenTelemetry `cluster.Metrics` 导出器以及扩展序列化器）和客户端 SDK 统一维护在 **[Nano Ecosystem](https://github.com/nano-ecosystem)** 组织下，以确保核心库 `github.com/nano-ecosystem/nano` 始终保持轻量与极简依赖。

### 示例项目

- [WebSocket 聊天室](../../examples/demo/chat) — 约 100 行 Go 代码实现的完整聊天服务器
- [小蝌蚪实时互动 Demo](../../examples/demo/tadpole) — 实时多人浏览器互动示例
- [分布式集群聊天室](../../examples/cluster) — 多节点 Seed、Edge 与 Chat Domain 服务协作示例
- [自定义远端服务路由](../../examples/customerroute) — 自定义 Domain 分片路由选择示例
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
