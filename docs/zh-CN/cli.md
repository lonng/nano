---
title: "Nano CLI"
description: "使用基于 Cobra 的官方 nano CLI 快速初始化 Unified 或多节点 Nano 项目、生成组件与集群节点、本地热重载编排多节点拓扑，以及实时诊断 /stats 运行状态。"
group: start
order: 15
---

# Nano CLI（`nano`）

官方 **`nano`** 命令行工具位于 `github.com/nano-ecosystem/nano` 仓库内（`cmd/nano`），基于 **[Cobra](https://github.com/spf13/cobra)**（`spf13/cobra`）构建。它能够高效完成新项目脚手架创建、组件与集群节点（`unified`、`seed`、`edge`、`domain`）代码生成、`.proto` 文件编译、带热重载的本地多节点拓扑编排、对 `/healthz`、`/readyz` 和 `/stats` 端点的实时诊断，以及 Shell 自动补全脚本生成。

## 安装

### 使用 `go install`（推荐）

需要 Go 1.26 或更高版本：

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano version
```

### 预编译二进制包

从 `v0.11.0` 起，每个带标签的发布版本都会在 [GitHub Releases](https://github.com/nano-ecosystem/nano/releases) 提供适用于 `darwin`、`linux` 和 `windows`（`amd64` 与 `arm64`）的预编译压缩包以及 SHA-256 `checksums.txt` 校验文件。

对于提供 `provenance.sigstore.json` 的版本，请在**解压前**验证下载的压缩包。将示例标签和平台替换为实际值；验证失败请停止安装。0.11 和 0.12 只有校验和，只能验证完整性，不能证明构建来源。

```bash
tag=vX.Y.Z
gh attestation verify "nano_${tag}_linux_amd64.tar.gz" \
  -R nano-ecosystem/nano --bundle provenance.sigstore.json \
  --signer-workflow nano-ecosystem/nano/.github/workflows/release.yml \
  --source-ref "refs/tags/$tag"
```

### 从源码构建

```bash
git clone https://github.com/nano-ecosystem/nano.git
cd nano
make cli          # 构建 ./bin/nano
make cli-install  # 安装到 $GOBIN / $GOPATH/bin
```

## 验证生成的项目

安装 Go 1.26+ 和 CLI 后，在新目录中执行以下命令。修改进房处理器时，可以自行阅读 [nano-app-dev](https://nanogg.dev/skills/nano-app-dev.md)，也可以把指南交给 AI 助手。在 `TestRoomJoinAndMessage` 中添加断言，再跑一次测试。[指南索引](https://nanogg.dev/llms.txt) 服务于开发流程，Nano 不托管模型，也不实现游戏 AI。

```bash
nano init arena --template unified -m example.com/arena
cd arena
go mod tidy
go test ./...
```

## 快速工作流

```bash
# 1. 检查本地 Go、protoc 与 Docker 工具链状态
nano doctor

# 2. 初始化多节点集群项目（Seed + Edge + Room Domain）
nano init --template cluster --module github.com/acme/mygame mygame
cd mygame
go mod tidy

# 3. 生成新业务组件并新增其他 Domain 或 Edge 节点
nano add component inventory
nano add node --role domain chat
nano add node --role edge edge-2

# 4. 在本地运行整个集群拓扑（自动就绪门控与热重载）
nano dev

# 5. 在另一终端中实时观察健康状态、节点角色、会话数与调度队列深度
nano stats --watch 2s
```

> [!TIP]
> `nano` 基于 Cobra（`spf13/cobra`）构建，支持 POSIX 风格短选项（`-t`、`-m`、`-r`、`-f`、`-w`）、选项与位置参数任意顺序混排（例如 `nano init mygame -t cluster -m github.com/acme/mygame`）、各子命令独立的 `--help`，以及通过 `nano completion bash|zsh|fish|powershell` 生成 Shell 自动补全脚本。

## 命令一览

| 命令 | 用途 |
| --- | --- |
| `nano init [flags] <dir>` | 基于内置或自定义模板初始化新的 Nano 项目 |
| `nano template list` / `export` | 列出内置模板，或导出模板到本地进行自定义 |
| `nano add component [flags] <Name>` | 生成 Nano 业务组件（`component.Base` + 三参数处理器 + `nanotest` 单元测试） |
| `nano add node [flags] <name>` | 新增 `seed`、`edge` 或 `domain` 节点入口并自动更新 `nano.yaml` |
| `nano dev [flags]` | 在本地编译并运行 `nano.yaml` 拓扑，内置 `/readyz` 就绪门控与热重载 |
| `nano stats [flags] [addr...]` | 轮询 `nano.yaml` 中所有节点或指定地址的 `/healthz`、`/readyz` 与 `/stats` |
| `nano proto [flags]` | 调用 `protoc` 编译 `.proto` 定义（`protoc-gen-go` + 可选 `protoc-gen-go-grpc`） |
| `nano doctor [--json]` | 检查 Go 版本、`protoc` 插件、Docker Compose 以及 `nano.yaml` 合法性 |
| `nano version [--json]` | 输出 CLI 版本、Go 运行时、平台信息、提交哈希与构建时间 |
| `nano completion <shell>` | 为 `bash`、`zsh`、`fish` 或 `powershell` 生成命令行自动补全脚本 |

---

## 初始化项目（`nano init` 与 `nano template`）

Nano 内置三个经过 CI 持续验证的项目模板：

| 模板 | 模式 | 包含内容 |
| --- | --- | --- |
| `unified`（默认） | `unified` | 单进程 **Unified** 节点，支持单端口 TCP + WebSocket 混合传输、`nano.WithCodec`、`component.SessionCloser`、日志中间件、统一错误处理器、`/healthz`/`/readyz`/`/stats`、`nano.yaml`、`AGENTS.md` 以及基于 `nanotest` 的单元测试 |
| `cluster` | `cluster` | 多节点 **Seed + Edge + Room Domain** 拓扑，包含唯一 Edge `node_id`、自动脏会话同步、`component.SessionCloser`、`nano.yaml`、`Dockerfile`、`docker-compose.yml` 与基于 `nanotest` 的单元测试 |
| `ws-chat` | `unified` | 极简 WebSocket 聊天室 Unified 节点（`nano.WithComponent` + `codec.JSON()`），内置浏览器调试客户端与 `nanotest` 单元测试 |

### 常用标志

```bash
nano init --template unified --module github.com/acme/chat ./chat
nano init --template cluster --serializer protobuf ./rpg-cluster
nano init --template ws-chat --no-ai ./quick-demo
```

- `--template <name>`：内置模板名称（`unified`、`cluster`、`ws-chat`）。
- `--module <path>`：写入 `go.mod` 与 `nano.yaml` 的 Go 模块路径（默认使用目标目录名）。
- `--serializer <json|protobuf>`：通过 `nano.WithCodec(codec.JSON())` 或 `nano.WithCodec(codec.Protobuf())` 装配的默认载荷编解码器（脚手架项目默认为 `json`）。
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

通过 `nano init` 创建的每个项目都包含一份 `nano.yaml` 文件，用于声明所有可运行节点、角色、依赖关系、监听端口以及 Snowflake Edge ID：

```yaml
name: mygame
module: github.com/acme/mygame
mode: cluster
serializer: json

nodes:
  - name: seed
    role: seed
    cmd: ./cmd/seed
    service_addr: 127.0.0.1:24560
    health_addr: 127.0.0.1:28080
  - name: room-1
    role: domain
    cmd: ./cmd/room
    depends_on: [seed]
    service_addr: 127.0.0.1:24562
    health_addr: 127.0.0.1:28082
  - name: edge-1
    role: edge
    cmd: ./cmd/edge
    depends_on: [seed, room-1]
    node_id: 1
    service_addr: 127.0.0.1:24561
    client_addr: 127.0.0.1:24590
    health_addr: 127.0.0.1:28081
```

在启动或修改拓扑之前，`nano` 会自动校验 `nano.yaml`：
- 拒绝重复的节点名称、重复的 Edge `node_id` 以及冲突的监听地址（`service_addr`、`client_addr`、`health_addr`）。
- 检测 `depends_on` 中的循环依赖或未知节点引用。
- 计算确定性的拓扑启动顺序（`seed` -> `domain` -> `edge`）与优雅关闭顺序（`edge`/`unified` -> `domain` -> `seed`）。

---

## 生成组件、节点与 Protobuf

### `nano add component`

生成嵌入 `component.Base`、采用标准三参数处理器、可直接注册的业务组件，以及配套的 `nanotest` 单元测试（使用 `nanotest.NewSession` 与 `nanotest.NewRequestContext`）：

```bash
nano add component MatchMaker
# 生成文件：
#   internal/service/match_maker.go
#   internal/service/match_maker_test.go
```

可选标志：`--dir <path>`（默认 `internal/service`）、`--pkg <name>`、`--force`。

### `nano add node`

生成 `cmd/<name>/main.go`（自动装配 `nano.WithCodec`、`nano.WithRegistry`，并为 Edge 节点配置 `nano.WithNodeID`），并将该节点追加到 `nano.yaml` 中，同时自动分配无冲突端口、合适的 `depends_on` 以及针对 Edge 节点自动递增的 Snowflake `node_id`：

```bash
nano add node --role domain chat
nano add node --role edge edge-2
```

支持的角色包括 `seed`、`edge` 和 `domain`（默认 `domain`）。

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
2. 按 `depends_on` 依赖顺序启动各节点，并自动注入环境变量（`NANO_NODE_NAME`、`NANO_NODE_ROLE`、`NANO_LABEL`、`NANO_SERVICE_ADDR`、`NANO_CLIENT_ADDR`、`NANO_HEALTH_ADDR`、`NANO_SEED_ADDR`、`NANO_NODE_ID`，以及 `nano.yaml` 中显式配置的 `env:` 覆盖项）。
3. 轮询每个节点的 `http://<health_addr>/readyz` 端点，直至返回 HTTP `200` 后再启动依赖它的下游节点。
4. 聚合输出所有节点的标准输出与标准错误流，并附带彩色 `[node-name]` 前缀（可通过 `--no-color` 或 `NO_COLOR=1` 关闭着色）。
5. 监听 `.go`、`go.mod`、`go.sum` 和 `nano.yaml` 文件变更，对频繁保存进行防抖合并，重新编译并平滑重启整个拓扑（即使出现临时编译错误也会保持监听器存活，修复后自动恢复）。
6. 收到 `Ctrl+C`（`SIGINT`/`SIGTERM`）时，按优雅退出顺序（`edge`/`unified` -> `domain` -> `seed`）排空并停止所有节点。

常用标志：
- `--no-watch`：禁用文件监听与热重载。
- `--only seed,edge-1`：仅运行 `nano.yaml` 中的部分节点。省略该参数会启动所有节点。显式传入空列表（如 `--only ", ,"`）会在构建前报错，不会启动任何节点。
- `--poll 500ms`：调整文件监听器的轮询间隔。
- `--ready-timeout 30s`：调整单节点 `/readyz` 就绪等待超时时间。
- `--docker`：将拓扑运行委托给 `docker compose up --build`。

### `nano dev --mtls` (v0.13+)

在 Linux 或 macOS 上使用 v0.13 集群模板及配套运行库。旧项目先迁移各入口和忽略文件。仅支持单 Seed、回环地址；不要搭配 `--docker`、`--only`、节点启动参数或 `NANO_*` 覆盖项。

```bash
nano init arena --template cluster -m example.com/arena
cd arena
go mod tidy
nano dev --mtls
```

CLI 在 `.nano/mtls/` 下复用项目 CA（30 天）和每个节点独立的密钥（证书 24 小时）。证书到期前一小时内重启会自动续签；`nano add node` 后重启会给新节点签发证书。更换 CA 时先停止所有节点，再运行 `nano dev --mtls --mtls-reset`，不会覆盖旧密钥目录。确保 Git 和 Docker 都忽略 `.nano/`；不要部署该目录或将开发 CA 加入系统信任。同一操作系统账户下的进程不相互隔离。

`-nano-mtls` → `NANO_CLUSTER_CA_FILE`, `NANO_CLUSTER_CERT_FILE`, `NANO_CLUSTER_KEY_FILE` · [gRPC mTLS](./transports_and_security.md)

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

# 无需 nano.yaml，直接查询远端或临时节点（实时角色从 /stats 读取）
nano stats 127.0.0.1:28080 127.0.0.1:28081 127.0.0.1:28082
```

表格输出示例：

```text
NODE    ROLE    ADDR             STATUS  CONNS  SESSIONS  QUEUE  MEMBERS  SERVICES
seed    seed    127.0.0.1:28080  ready   0      0         0      3        -
room-1  domain  127.0.0.1:28082  ready   2      42        0      3        room
edge-1  edge    127.0.0.1:28081  ready   42     42        0      3        -
```

在单次查询模式（未指定 `--watch`）下，`nano stats` 仅在所有目标节点均可达、健康且处于就绪状态时才返回退出码 `0`，非常适合直接嵌入部署脚本与 CI 冒烟检查。

## 下一步

- 阅读[快速开始](./get_started.md)，深入了解组件、三参数处理器、会话与分组等核心原语。
- 阅读[设计模式](./design_patterns.md)，学习四级调度、`scheduler.Async`/`Result`、`scheduler.Actor` 与位置透明的 `Session.Call`。
- 阅读[分布式集群](./clustering.md)，掌握自定义分片、`Session.Call`、自动脏会话同步（`Session.SyncIfDirty` / `Session.Sync`）与可插拔 `cluster.Discovery`。
- 阅读[可观测性与运维](./observability_and_operations.md)，了解 Kubernetes 健康探针与容器化 E2E 测试。
