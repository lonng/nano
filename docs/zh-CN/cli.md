---
title: "Nano CLI"
description: "使用零依赖官方 nano CLI 快速初始化单机或多节点集群项目、生成组件与节点代码、本地热重载编排多节点拓扑，以及实时诊断 /stats 运行状态。"
group: start
order: 15
---

# Nano CLI（`nano`）

官方 **`nano`** 命令行工具位于 `github.com/nano-ecosystem/nano` 仓库内（`cmd/nano`），且**零外部依赖**。它能够高效完成新项目脚手架创建、组件与集群节点代码生成、`.proto` 文件编译、带热重载的本地多节点拓扑编排，以及对 `/healthz`、`/readyz` 和 `/stats` 端点的实时诊断。

## 安装

### 使用 `go install`（推荐）

需要 Go 1.26 或更高版本：

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano version
```

### 预编译二进制包

从 `v0.11.0` 起，每个带标签的发布版本都会在 [GitHub Releases](https://github.com/nano-ecosystem/nano/releases) 提供适用于 `darwin`、`linux` 和 `windows`（`amd64` 与 `arm64`）的预编译压缩包以及 SHA-256 `checksums.txt` 校验文件。

### 从源码构建

```bash
git clone https://github.com/nano-ecosystem/nano.git
cd nano
make cli          # 构建 ./bin/nano
make cli-install  # 安装到 $GOBIN / $GOPATH/bin
```

## 快速工作流

```bash
# 1. 检查本地 Go、protoc 与 Docker 工具链状态
nano doctor

# 2. 初始化多节点集群项目（Coordinator + Gate + Room）
nano init --template cluster --module github.com/acme/mygame mygame
cd mygame
go mod tidy

# 3. 生成新业务组件并新增后端或网关节点
nano add component inventory
nano add node --role backend chat
nano add node --role gate gate-2

# 4. 在本地运行整个集群拓扑（自动就绪门控与热重载）
nano dev

# 5. 在另一终端中实时观察健康状态、会话数与调度队列深度
nano stats --watch 2s
```

> [!NOTE]
> `nano` 使用 Go 标准库 `flag` 解析命令行参数，因此请务必将选项标志放在位置参数**之前**（例如 `nano init --template cluster mygame` 与 `nano add node --role gate gate-2`）。

## 命令一览

| 命令 | 用途 |
| --- | --- |
| `nano init [flags] <dir>` | 基于内置或自定义模板初始化新的 Nano 项目 |
| `nano template list` / `export` | 列出内置模板，或导出模板到本地进行自定义 |
| `nano add component [flags] <Name>` | 生成 Nano 业务组件（`component.Base` + 处理器 + 单元测试） |
| `nano add node [flags] <name>` | 新增 `coordinator`、`gate` 或 `backend` 节点入口并自动更新 `nano.yaml` |
| `nano dev [flags]` | 在本地编译并运行 `nano.yaml` 拓扑，内置 `/readyz` 就绪门控与热重载 |
| `nano stats [flags] [addr...]` | 轮询 `nano.yaml` 中所有节点或指定地址的 `/healthz`、`/readyz` 与 `/stats` |
| `nano proto [flags]` | 调用 `protoc` 编译 `.proto` 定义（`protoc-gen-go` + 可选 `protoc-gen-go-grpc`） |
| `nano doctor [--json]` | 检查 Go 版本、`protoc` 插件、Docker Compose 以及 `nano.yaml` 合法性 |
| `nano version [--json]` | 输出 CLI 版本、Go 运行时、平台信息、提交哈希与构建时间 |

---

## 初始化项目（`nano init` 与 `nano template`）

Nano 内置三个经过 CI 持续验证的项目模板：

| 模板 | 模式 | 包含内容 |
| --- | --- | --- |
| `standalone`（默认） | `standalone` | 单端口 TCP + WebSocket 混合服务器、日志中间件、统一错误处理器、`/healthz`/`/readyz`/`/stats`、`nano.yaml`、`AGENTS.md` 以及基于 `mock` 的单元测试 |
| `cluster` | `cluster` | 多节点 **Coordinator + Gate + Room** 拓扑，包含唯一网关 `node_id`、`Session.Sync`、`nano.yaml`、`Dockerfile`、`docker-compose.yml` 与单元测试 |
| `ws-chat` | `standalone` | 极简 WebSocket 聊天室服务器，内置浏览器调试客户端 |

### 常用标志

```bash
nano init --template standalone --module github.com/acme/chat ./chat
nano init --template cluster --serializer protobuf ./rpg-cluster
nano init --template ws-chat --no-ai ./quick-demo
```

- `--template <name>`：内置模板名称（`standalone`、`cluster`、`ws-chat`）。
- `--module <path>`：写入 `go.mod` 与 `nano.yaml` 的 Go 模块路径（默认使用目标目录名）。
- `--serializer <json|protobuf>`：默认载荷序列化器（默认为 `json`）。
- `--no-ai`：跳过生成项目级 `AGENTS.md`。
- `--template-dir <path>`：使用自定义本地模板目录替代内置模板进行渲染。
- `--force`：允许在非空目录中生成项目文件。

### 自定义模板

你可以导出任意内置模板，为团队或工作室定制专属脚手架：

```bash
nano template list
nano template export cluster ./my-studio-template
# 编辑 ./my-studio-template 中的模板文件后，基于它初始化新项目：
nano init --template-dir ./my-studio-template --module github.com/acme/arena ./arena
```

---

## 声明式拓扑清单（`nano.yaml`）

通过 `nano init` 创建的每个项目都包含一份 `nano.yaml` 文件，用于声明所有可运行节点、依赖关系、监听端口以及 Snowflake 网关 ID：

```yaml
name: mygame
module: github.com/acme/mygame
mode: cluster
serializer: json

nodes:
  - name: coordinator
    role: coordinator
    cmd: ./cmd/coordinator
    service_addr: 127.0.0.1:34560
    health_addr: 127.0.0.1:28080
  - name: room-1
    role: backend
    cmd: ./cmd/room
    depends_on: [coordinator]
    service_addr: 127.0.0.1:34562
    health_addr: 127.0.0.1:28082
  - name: gate-1
    role: gate
    cmd: ./cmd/gate
    depends_on: [coordinator, room-1]
    node_id: 1
    service_addr: 127.0.0.1:34561
    client_addr: 127.0.0.1:24590
    health_addr: 127.0.0.1:28081
```

在启动或修改拓扑之前，`nano` 会自动校验 `nano.yaml`：
- 拒绝重复的节点名称、重复的 Gate `node_id` 以及冲突的监听地址（`service_addr`、`client_addr`、`health_addr`）。
- 检测 `depends_on` 中的循环依赖或未知节点引用。
- 计算确定性的拓扑启动顺序（`coordinator` -> `backend` -> `gate`）与优雅关闭顺序（`gate`/`standalone` -> `backend` -> `coordinator`）。

---

## 生成组件、节点与 Protobuf

### `nano add component`

生成嵌入 `component.Base`、可直接注册的业务组件，以及配套的 `mock.NewNetworkEntity` 单元测试：

```bash
nano add component MatchMaker
# 生成文件：
#   internal/service/match_maker.go
#   internal/service/match_maker_test.go
```

可选标志：`--dir <path>`（默认 `internal/service`）、`--pkg <name>`、`--force`。

### `nano add node`

生成 `cmd/<name>/main.go`，并将该节点追加到 `nano.yaml` 中，同时自动分配无冲突端口、合适的 `depends_on` 以及针对 Gate 节点自动递增的 Snowflake `node_id`：

```bash
nano add node --role backend chat
nano add node --role gate gate-2
```

支持的角色包括 `coordinator`、`gate` 和 `backend`。

### `nano proto`

自动扫描 `--dir`（默认为 `proto`）下的 `.proto` 文件并调用 `protoc` 编译：

```bash
nano proto --dir proto --out . --grpc
```

如果 `PATH` 中缺少 `protoc`、`protoc-gen-go` 或 `protoc-gen-go-grpc`，请先运行 `nano doctor` 排查环境。

---

## 本地多节点编排（`nano dev`）

`nano dev` 会按拓扑顺序自动编译并启动 `nano.yaml` 中的所有节点：

```bash
nano dev
```

`nano dev` 会自动完成以下工作：
1. 将每个节点二进制文件构建至 `.nano/bin/<node-name>`。
2. 按 `depends_on` 依赖顺序启动各节点，并自动注入环境变量（`NANO_NODE_NAME`、`NANO_NODE_ROLE`、`NANO_LABEL`、`NANO_SERVICE_ADDR`、`NANO_CLIENT_ADDR`、`NANO_HEALTH_ADDR`、`NANO_COORDINATOR_ADDR`、`NANO_NODE_ID`，以及 `nano.yaml` 中显式配置的 `env:` 覆盖项）。
3. 轮询每个节点的 `http://<health_addr>/readyz` 端点，直至返回 HTTP `200` 后再启动依赖它的下游节点。
4. 聚合输出所有节点的标准输出与标准错误流，并附带彩色 `[node-name]` 前缀（可通过 `--no-color` 或 `NO_COLOR=1` 关闭着色）。
5. 监听 `.go`、`go.mod`、`go.sum` 和 `nano.yaml` 文件变更，对频繁保存进行防抖合并，重新编译并平滑重启整个拓扑（即使出现临时编译错误也会保持监听器存活，修复后自动恢复）。
6. 收到 `Ctrl+C`（`SIGINT`/`SIGTERM`）时，按优雅退出顺序（`gate` -> `backend` -> `coordinator`）排空并停止所有节点。

常用标志：
- `--no-watch`：禁用文件监听与热重载。
- `--only coordinator,gate-1`：仅运行 `nano.yaml` 中的部分节点。
- `--poll 500ms`：调整文件监听器的轮询间隔。
- `--ready-timeout 30s`：调整单节点 `/readyz` 就绪等待超时时间。
- `--docker`：将拓扑运行委托给 `docker compose up --build`。

---

## 实时拓扑诊断（`nano stats`）

并发查询 `nano.yaml` 中全部节点（或显式指定地址）的 `/healthz`、`/readyz` 与 `/stats`：

```bash
# 自动发现 nano.yaml 中的全部 health_addr 端点
nano stats

# 每 2 秒持续轮询一次
nano stats --watch 2s

# 输出结构化 JSON（搭配 --watch 时输出 NDJSON）
nano stats --json
nano stats --watch 2s --json

# 无需 nano.yaml，直接查询远端或临时节点
nano stats 127.0.0.1:28080 127.0.0.1:28081 127.0.0.1:28082
```

表格输出示例：

```text
NODE         ROLE         ADDR             STATUS  CONNS  SESSIONS  QUEUE  MEMBERS  SERVICES
coordinator  coordinator  127.0.0.1:28080  ready   0      0         0      3        -
room-1       backend      127.0.0.1:28082  ready   2      42        0      3        room
gate-1       gate         127.0.0.1:28081  ready   42     42        0      3        gate
```

在单次查询模式（未指定 `--watch`）下，`nano stats` 仅在所有目标节点均可达、健康且处于就绪状态时才返回退出码 `0`，非常适合直接嵌入部署脚本与 CI 冒烟检查。

## 下一步

- 阅读[快速开始](./get_started.md)，深入了解组件、处理器、会话与分组等核心原语。
- 阅读[分布式集群](./clustering.md)，掌握自定义分片、`Session.Call`、`Session.Sync` 与可插拔 `cluster.Discovery`。
- 阅读[可观测性与运维](./observability_and_operations.md)，了解 Kubernetes 健康探针与容器化 E2E 测试。
