# Nano

[![Release][release-badge]][release-url]
[![Go Version][goversion-badge]][goversion-url]
[![Go Reference][pkg-badge]][pkg-url]
[![Website][site-badge]][site-url]
[![Agent Skills][skills-badge]][skills-url]
[![License: MIT][license-badge]][license-url]

[![Go CI][ci-badge]][ci-url]
[![E2E Unified][e2e-unified-badge]][e2e-unified-url]
[![E2E Cluster][e2e-cluster-badge]][e2e-cluster-url]
[![E2E Resilience][e2e-resilience-badge]][e2e-resilience-url]
[![Coverage][coverage-badge]][coverage-url]
[![OpenSSF Scorecard][scorecard-badge]][scorecard-url]
[![Discord][discord-badge]][discord-url]

[English](../../README.md) | **简体中文** | [繁體中文](../zh-TW/README.md) | [日本語](../ja/README.md) | [한국어](../ko/README.md) | [Español](../es/README.md)

[release-badge]: https://img.shields.io/github/v/release/nano-ecosystem/nano?sort=semver
[release-url]: https://github.com/nano-ecosystem/nano/releases/latest
[goversion-badge]: https://img.shields.io/github/go-mod/go-version/nano-ecosystem/nano
[goversion-url]: ../../go.mod
[pkg-badge]: https://pkg.go.dev/badge/github.com/nano-ecosystem/nano.svg
[pkg-url]: https://pkg.go.dev/github.com/nano-ecosystem/nano
[site-badge]: https://img.shields.io/badge/docs-nanogg.dev-0d9488.svg
[site-url]: https://nanogg.dev
[skills-badge]: https://img.shields.io/badge/AI-Agent_Skills-0d9488.svg
[skills-url]: https://nanogg.dev/skills.json
[license-badge]: https://img.shields.io/badge/license-MIT-blue.svg
[license-url]: ../../LICENSE
[ci-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml/badge.svg?branch=main
[ci-url]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml
[e2e-unified-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-unified.yml/badge.svg?branch=main
[e2e-unified-url]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-unified.yml
[e2e-cluster-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-cluster.yml/badge.svg?branch=main
[e2e-cluster-url]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-cluster.yml
[e2e-resilience-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-resilience.yml/badge.svg?branch=main
[e2e-resilience-url]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-resilience.yml
[coverage-badge]: https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/nano-ecosystem/nano/badges/coverage.json
[coverage-url]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml
[scorecard-badge]: https://api.scorecard.dev/projects/github.com/nano-ecosystem/nano/badge
[scorecard-url]: https://scorecard.dev/viewer/?uri=github.com/nano-ecosystem/nano
[discord-badge]: https://img.shields.io/badge/Discord-community-5865F2.svg?logo=discord&logoColor=white
[discord-url]: https://discord.gg/eHEDrBH5PV

Nano 是一个轻量级、高性能的 Go 游戏服务器网络框架。它融合了官方开发者 CLI（`nano`）、清晰的组件模型、紧凑的二进制通信分帧、开箱即无竞态（Pit-of-Success）的组件级并发调度以及内置的 gRPC 分布式集群能力——让你在几秒钟内从零启动可运行的单进程或多节点游戏服务器。

完整在线文档请访问 **[nanogg.dev](https://nanogg.dev)**，或直接在仓库中阅读 [`docs/zh-CN/`](./get_started.md)（支持六种语言）。

欢迎加入社区交流：[Discord](https://discord.gg/eHEDrBH5PV) 或 [Reddit](https://www.reddit.com/r/nanolabs/)。

## 环境要求

- Go 1.26 或更高版本

## 使用 `nano` CLI 快速上手

### 1. 安装 `nano` CLI

使用 Go 安装：

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
```

也可以前往 [GitHub Releases](https://github.com/nano-ecosystem/nano/releases) 下载适用于 macOS、Linux 或 Windows 的预编译二进制文件。安装完成后，运行以下命令检查开发环境：

```bash
nano doctor
```

### 2. 从模板初始化项目

一键生成包含 `nano.yaml`、入门组件与单元测试的可运行项目：

```bash
# 单进程 Unified 服务器（默认模板 — 单端口同时支持 TCP + WebSocket）
nano init mygame

# 或分布式 Seed + Edge + Domain 集群拓扑
nano init mygame -t cluster -m github.com/acme/mygame

# 或内置浏览器界面的交互式 WebSocket 聊天服务器
nano init mygame -t ws-chat
```

### 3. 使用 `nano dev` 开启开发

```bash
cd mygame
go mod tidy
nano dev
```

`nano dev` 会读取 `nano.yaml`，按依赖顺序（`seed` → `domain` → `edge` / `unified`）拉起各个节点，自动注入 `NANO_SEED_ADDR`，等待 `/readyz` 健康检查就绪，并在你修改 `.go` 文件时自动重新编译并重启对应节点。

### 4. 扩展并观测你的拓扑

```bash
# 生成新组件及配套的 nanotest 单元测试
nano add component Match

# 添加新的 Domain 节点并自动注册到 nano.yaml
nano add node match -r domain

# 实时查看所有节点的 /healthz、/readyz、角色及 /stats 指标
nano stats --watch
```

查看 [Nano CLI 指南](./cli.md) 了解全部命令（`init`、`add`、`dev`、`stats`、`proto`、`template`、`doctor`、`completion`）。

> **想直接以 Go 库的形式集成 Nano？** 在已有模块中运行 `go get github.com/nano-ecosystem/nano` 即可。

## 编写组件

使用 `nano init` 生成项目骨架后，你只需专注于组件业务逻辑。处理器采用标准的 Go 三参数签名——返回 `(*Resp, error)` 时会自动使用 `ctx` 携带的不可变请求消息 ID 回复客户端，且 `OnSessionClosed` 会在组件自身的调度车道上无锁执行：

```go
type Room struct {
	component.Base
	group *nano.Group
}

func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}

func (r *Room) Join(_ context.Context, s *session.Session, _ []byte) (*JoinResp, error) {
	if err := s.Bind(s.ID()); err != nil {
		return nil, err
	}
	if err := r.group.Add(s); err != nil {
		return nil, err
	}
	return &JoinResp{Members: r.group.Count()}, nil
}
```

### 异步 I/O 与位置透明调用

使用 `scheduler.Async` 将阻塞式 I/O（数据库查询、外部 HTTP 请求）移出串行车道：`.Then(...)` 会自动切回**原发起请求的精确调度车道**继续执行，无需手动加互斥锁或追踪 MID。通过 `s.Call(ctx, "Service.Method", req, &resp)` 调用其他组件——在 Unified 模式下会直接在本地车道分发，在分布式集群中则透明经由 gRPC 转发：

```go
func (m *PlayerManager) Login(ctx context.Context, s *session.Session, req *LoginReq) error {
	scheduler.Async(ctx, func(ctx context.Context) (*Player, error) {
		return db.QueryPlayer(ctx, req.PlayerID)
	}).Then(func(player *Player, err error) error {
		if err != nil {
			return err // 自动在当前调度车道上交由 nano.WithErrorHandler 处理
		}
		m.players[player.ID] = player
		return s.Respond(ctx, &LoginResp{Player: player})
	})
	return nil
}
```

## 核心特性

- **CLI 优先的开发工作流（`nano`）**：基于 Cobra（`spf13/cobra`）构建并内置 Shell 自动补全；支持快速初始化 Unified 或集群项目（`nano init`）、生成组件与集群节点（`nano add`）、在本地通过 `/readyz` 就绪门控与热重载编排多节点拓扑（`nano dev`），以及实时查看 `/stats` 状态（`nano stats`）。
- **组件化架构**：将业务处理函数组织为可复用的组件，提供完整的生命周期钩子（`Init`、`AfterInit`、`BeforeShutdown`、`Shutdown`）、同车道断线清理（`component.SessionCloser`）、上下文感知的环绕式中间件（`WithMiddleware`）、统一错误处理（`WithErrorHandler`）以及基于反射的标准三参数路由自动发现。
- **开箱即无竞态并发与四级调度**：默认在可重启的单一主逻辑协程（`scheduler.Global()`）上顺序执行处理器——天然消除游戏业务逻辑中的锁竞争；也可按组件灵活扩展为专属串行车道（`component.WithDedicatedScheduler()`）、按 Key 串行车道（`component.WithKeyedScheduler`、`WithUIDScheduler`、`WithSessionScheduler`）或无状态并发执行（`component.WithConcurrent()`），并由 `scheduler.Async`/`Result`、`scheduler.KeyedQueue[K]` 与 `scheduler.Actor[K, S]` 提供支撑。
- **灵活的传输层与连接治理**：原生支持裸 TCP（明文及通过 `WithTLS` 启用的 TLS）、WebSocket（`WithWebSocket`）、单端口 TCP+WebSocket 混合复用（`WithHybridTransport`）、可插拔 `cluster.Transport`（如 KCP/QUIC），并内置最大连接数限制（`WithMaxConnections`）、握手超时控制与 IP 过滤。
- **Unified Node 架构与内置分布式集群**：既可在单个零 RPC 开销的 **Unified** 进程内运行全部角色，也可通过 gRPC 水平扩展至 **Seed**（或可插拔 `cluster.Discovery`）、**Edge** 与 **Domain** 节点——支持位置透明的 `s.Call`、单向异步通知 `s.Notify`、自动脏会话同步（`s.SyncIfDirty` / `s.Sync`）、粘性会话路由、跨 Edge 批量推送及服务端主动踢人（`s.Kick`）。
- **可插拔编解码、管道与可观测性**：通过 `nano.WithCodec` 内置 Protocol Buffers（`codec.Protobuf()`，默认）与 JSON（`codec.JSON()`）编解码器、带版本缓存的路由字典压缩、支持合并组播/广播的会话分组、上下文感知的上下行消息管道、指标采集钩子（`WithMetrics`）以及 `/healthz` / `/readyz` / `/stats` 探针端点（`WithHealthAddr`）。

## 架构概览

Nano 将传输层分帧、消息拦截管道、组件级调度器与可选的 gRPC 集群路由清晰解耦：

![Nano 架构图](../../media/architecture.svg)

一个 Nano 服务器由一个或多个[组件](./get_started.md#组件)构成，每个组件通过 `<Component>.<Handler>` 路由对外暴露处理方法。当客户端发送请求（Request）或通知（Notify）时，Nano 会解码数据包、执行上行管道钩子、通过已配置的 `codec.Codec` 反序列化载荷，并将调用分发至目标组件的调度车道，或通过 gRPC 转发至远端 Domain 节点。

完整可运行的集群配置请参考[分布式聊天室集群示例](../../examples/cluster)与[自定义远端服务路由示例](../../examples/customroute)。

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

| 语言 / 运行时 | 仓库 | 传输协议 | 状态 |
| --- | --- | --- | --- |
| **Go** | [nano-client-go](https://github.com/nano-ecosystem/nano-client-go) | TCP、TLS 1.2+、WS/WSS | [![CI](https://github.com/nano-ecosystem/nano-client-go/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-go/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-go?sort=semver)](https://github.com/nano-ecosystem/nano-client-go/releases/latest) |
| **TypeScript / JavaScript**（浏览器、Node.js、Bun、Cocos、微信小游戏） | [nano-client-ts](https://github.com/nano-ecosystem/nano-client-ts) | WebSocket / WSS | [![CI](https://github.com/nano-ecosystem/nano-client-ts/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-ts/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-ts?sort=semver)](https://github.com/nano-ecosystem/nano-client-ts/releases/latest) |
| **Python**（`asyncio`，3.10+，零依赖） | [nano-client-python](https://github.com/nano-ecosystem/nano-client-python) | TCP、TLS、WebSocket | [![CI](https://github.com/nano-ecosystem/nano-client-python/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-python/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-python?sort=semver)](https://github.com/nano-ecosystem/nano-client-python/releases/latest) |
| **C# / .NET 与 Unity**（UPM） | [nano-client-csharp](https://github.com/nano-ecosystem/nano-client-csharp) | TCP、TLS、WebSocket | [![CI](https://github.com/nano-ecosystem/nano-client-csharp/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-csharp/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-csharp?sort=semver)](https://github.com/nano-ecosystem/nano-client-csharp/releases/latest) |
| **Rust**（`tokio` 异步） | [nano-client-rust](https://github.com/nano-ecosystem/nano-client-rust) | TCP | [![CI](https://github.com/nano-ecosystem/nano-client-rust/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-rust/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-rust?sort=semver)](https://github.com/nano-ecosystem/nano-client-rust/releases/latest) |

历史 JavaScript SDK：[nano-websocket-client](https://github.com/nano-ecosystem/nano-websocket-client)、[nano-egret-client](https://github.com/nano-ecosystem/nano-egret-client)。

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
# 或运行经典网络 I/O 基准测试：
make bench-io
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
