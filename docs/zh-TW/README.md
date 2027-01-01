# Nano

[![CI][ci-badge]][ci-url]
[![Go Reference][pkg-badge]][pkg-url]
[![Go Report Card][report-badge]][report-url]
[![Website][site-badge]][site-url]
[![License: MIT][license-badge]][license-url]

[English](../../README.md) | [简体中文](../zh-CN/README.md) | **繁體中文** | [日本語](../ja/README.md) | [한국어](../ko/README.md) | [Español](../es/README.md)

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

Nano 是一個專為 Go 語言打造的輕量級、高效能遊戲伺服器網路框架。它提供簡潔的元件架構、精簡的二進位傳輸協定、開箱即無競態（Pit-of-Success）的元件綁定並行排程，以及內建的 gRPC 叢集支援，讓你可以專注於遊戲玩法與應用邏輯，而無須撰寫繁瑣的底層網路樣板程式碼。

完整線上文件請參閱 **[nanogg.dev](https://nanogg.dev)**，或於儲存庫的 [`docs/`](./get_started.md) 目錄中閱讀六種語言版本。

Nano 非常適合用於即時多人線上遊戲、社群遊戲、行動裝置遊戲後端，以及各種規模的互動式 WebSocket 服務。

歡迎加入社群：[Discord](https://discord.gg/eHEDrBH5PV) 或 [Reddit](https://www.reddit.com/r/nanolabs/)。

## 核心特色

- **元件化架構**：將處理函式組織為可重複使用的元件，支援完整生命週期掛鉤（`Init`、`AfterInit`、`BeforeShutdown`、`Shutdown`）、同車道斷線清理（`component.SessionCloser`）、支援 Context 的環繞式中介軟體（`WithMiddleware`）、統一錯誤處理（`WithErrorHandler`），以及基於反射的標準三參數路由自動探索。
- **開箱即無競態並行與四級排程**：預設在可重啟的單一主邏輯 goroutine（`scheduler.Global()`）上循序執行處理函式——從根本消除遊戲邏輯中的鎖競爭；亦可依元件需求擴展為專屬循序車道（`component.WithDedicatedScheduler()`）、依鍵循序車道（`component.WithKeyedScheduler`、`WithUIDScheduler`、`WithSessionScheduler`）或無狀態並行執行（`component.WithConcurrent()`），底層由 `scheduler.Async`/`Result`、`scheduler.KeyedQueue[K]` 與 `scheduler.Actor[K, S]` 支援。
- **彈性傳輸層與連線治理**：原生支援純 TCP（明文及透過 `WithTLS` 啟用的 TLS）、WebSocket（`WithWebSocket`）、單一連線埠 TCP+WebSocket 混合多工（`WithHybridTransport`）、可插拔 `cluster.Transport`（可整合 KCP/QUIC）、連線數上限（`WithMaxConnections`）、交握逾時與 IP 過濾。
- **Unified Node 架構與內建分散式叢集**：可在單一零 RPC 開銷的 **Unified** 行程內執行全部角色，亦可透過 gRPC 跨 **Seed**（或可插拔 `cluster.Discovery`）、**Edge** 與 **Domain** 節點水平擴展——提供位置透明的 `s.Call`、射後不理通知 `s.Notify`、自動髒 Session 同步（`s.SyncIfDirty` / `s.Sync`）、黏性 Session 路由、跨 Edge 批次推播，以及伺服器主動踢除（`s.Kick`）。
- **官方 CLI（`nano`）**：基於 Cobra（`spf13/cobra`）打造並支援 Shell 自動補全；快速建立 Unified 或叢集專案骨架（`nano init`）、產生元件與節點（`nano add`）、於本機以 `/readyz` 就緒把關與熱重載執行多節點拓撲（`nano dev`），並即時檢視 `/stats`（`nano stats`）。
- **可插拔編解碼器、管線與可觀測性**：透過 `nano.WithCodec` 內建 Protocol Buffers（`codec.Protobuf()`，預設）與 JSON（`codec.JSON()`）編解碼器、含版本控制的路由字典壓縮、支援合併多點傳送／廣播的 Session 群組、支援 Context 的輸入／輸出管線、計量指標掛鉤（`WithMetrics`），以及 `/healthz`、`/readyz`、`/stats` 健康診斷端點（`WithHealthAddr`）。

## 架構總覽

Nano 清楚劃分傳輸層封包組幀、訊息管線、元件綁定排程器，以及選用的 gRPC 叢集路由：

![Nano 架構圖](../../media/architecture.svg)

一個 Nano 伺服器由一或多個[元件](./get_started.md#元件)組成。每個元件會公開處理方法，並透過 `<Component>.<Handler>` 格式的路由定址。當用戶端送出請求或通知時，Nano 會解碼封包、執行輸入管線掛鉤、透過已設定的 `codec.Codec` 反序列化酬載，接著將呼叫分派至目標元件的排程車道，或透過 gRPC 轉送至遠端 Domain 節點。

處理函式採用標準的 Go 三參數簽章：

- `ctx context.Context`：攜帶 `*session.Session`、不可變的請求訊息 ID（`session.MIDFromContext`）、路由（`session.RouteFromContext`）以及目前的 `scheduler.Scheduler`，並在 Session 關閉時自動取消。
- `s *session.Session`：代表已連線的用戶端，並保存執行緒安全的個別連線狀態。
- `req *PayloadType` 或 `raw []byte`：反序列化後的請求酬載，或原始網路層位元組。

在處理函式中直接回傳 `(*Resp, error)` 即可自動使用 `ctx` 中的不可變訊息 ID 回覆，也可透過 `s.Respond(ctx, payload)` 明確回覆；以 `s.Push("eventName", payload)` 主動推播伺服器事件；使用 `s.Call(ctx, "Service.Method", req, &resp)` 或 `s.Notify("Service.Method", payload)` 位置透明地呼叫本機或遠端服務；或以 `s.Kick("reason")` 優雅斷開連線。

## 環境需求

- Go 1.26 或更新版本

## 安裝

安裝 Go 函式庫：

```bash
go get github.com/nano-ecosystem/nano
```

亦可選擇安裝官方 `nano` CLI，用來建立專案骨架、編排本機多節點叢集（`nano dev`），以及即時檢視 `/stats`（`nano stats`）：

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano init --template cluster --module github.com/acme/mygame mygame
cd mygame && go mod tidy && nano dev
```

完整指令（`init`、`add`、`dev`、`stats`、`proto`、`template`、`doctor`）請參閱 [Nano CLI 指南](./cli.md)。

## 快速開始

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

// OnSessionClosed 會在用戶端斷線時於 Room 自身的排程車道上執行。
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

### 處理非同步工作

請避免在循序排程車道上執行阻塞式 I/O（例如資料庫查詢或外部 HTTP 呼叫）。使用 `scheduler.Async` 啟動非同步工作，並透過 `.Then(...)` 自動回到**原發起請求的精確排程車道**繼續執行——無須手動管理 goroutine、互斥鎖或記錄 MID：

```go
func (m *PlayerManager) Login(ctx context.Context, s *session.Session, req *LoginRequest) error {
	scheduler.Async(ctx, func(ctx context.Context) (*Player, error) {
		return db.QueryPlayer(ctx, req.PlayerID)
	}).Then(func(player *Player, err error) error {
		if err != nil {
			return err // 自動在此車道上交由 nano.WithErrorHandler 處理
		}
		m.players[player.ID] = player
		return s.Respond(ctx, &LoginResponse{Player: player})
	})
	return nil
}
```

### 分散式叢集

Nano 採用 **Unified Node 架構**（`Unified`、`Seed`、`Edge`、`Domain`）。從單一 Unified 行程起步，隨後無須改寫元件處理函式，即可將有狀態的 **Edge** 接入節點與 **Domain** 服務節點拆分為透過 gRPC 協作的水平擴展叢集——`s.Call` 會位置透明地於本機目標車道執行或透過 gRPC 轉送遠端，且 Session 異動會在處理函式返回時自動同步回 Edge。

完整的可執行設定請參考[分散式聊天叢集範例](../../examples/cluster)與[自訂遠端路由範例](../../examples/customroute)。

## 套件架構

| 套件 | 職責 |
| --- | --- |
| `nano` | 伺服器進入點（`Listen`、`Shutdown`）、函式選項（`Option`）、`Logger` 與 Session 群組（`Group`） |
| `cluster` | 叢集節點（`Node`）生命週期、TCP/WebSocket/Hybrid 處理器、gRPC 成員管理與連線池 |
| `component` | 元件生命週期（`Base`、`SessionCloser`）、`Registry` 註冊表、四級排程選項與處理函式探索 |
| `session` | 用戶端連線工作階段狀態、UID 綁定、不可變請求 Context、自動髒狀態同步、Snowflake `Connections`、黏性路由器與關閉掛鉤 |
| `scheduler` | 可重啟全域排程器（`Run`、`Post`）、計時器（`Every`、`After`、`Repeat`、`ScheduleCondition`）、`Lane`、`KeyedQueue[K]`、`Actor[K, S]` 與 `Async`/`Result` |
| `pipeline` | 可組合且支援 Context 的輸入／輸出攔截器（`HandlerFunc`）與環繞式中介軟體 `Middleware` |
| `codec` | 可插拔 `Codec` 介面，內建 `Protobuf()`（預設）與 `JSON()` 實作 |
| `nanotest` | 執行緒安全的記憶體內 `NetworkEntity`、`NewSession` 與 `NewRequestContext`，供單元測試處理函式使用 |
| `cmd/nano` | 官方基於 Cobra 的 `nano` CLI（`init`、`add`、`dev`、`stats`、`proto`、`template`、`doctor`、`completion`） |

## 說明文件

歡迎造訪互動式文件網站 **[nanogg.dev](https://nanogg.dev)**，或直接在儲存庫中閱讀以下指南：

| 指南 | 主題 |
| --- | --- |
| [快速入門](./get_started.md) | 核心概念、三參數處理函式、元件、Session、群組與聊天伺服器實戰 |
| [Nano CLI](./cli.md) | 專案骨架建立（`init`）、程式碼產生器（`add`）、本機叢集編排（`dev`）、`stats` 與 `doctor` |
| [設計模式](./design_patterns.md) | 開箱即無競態並行、四級排程、`Async`/`Result`、`Actor`、`SessionCloser` 與位置透明 `s.Call` |
| [通訊協定](./communication_protocol.md) | 封包組幀、交握協商（`user`、`500`/`501`、`dictVersion`）、心跳與 `Kick` |
| [路由壓縮](./route_compression.md) | 2 位元組字典路由代碼與 SHA-256 `dictVersion` 重連快取 |
| [分散式叢集](./clustering.md) | Unified Node 架構（`Unified`/`Seed`/`Edge`/`Domain`）、自動髒狀態同步、`Session.Call`、自訂分片、批次推播與 `Discovery` |
| [傳輸層與安全性](./transports_and_security.md) | TCP、原生 TCP TLS 1.2+、WS/WSS、Hybrid TCP+WS、自訂 `Transport`、連線治理與 `SingleSession` |
| [可觀測性與維運](./observability_and_operations.md) | `MetricsHooks`、`/healthz`、`/readyz`、`/stats`、Kubernetes 部署、優雅關閉與 E2E 測試 |
| [設定參考](./configuration_reference.md) | 所有 `nano.Option`、`component.Option`、`session`、`scheduler`、`codec`、`pipeline` 與 `nanotest` API 完整參考 |
| [API 參考（pkg.go.dev）](https://pkg.go.dev/github.com/nano-ecosystem/nano) | 自動產生的 Go 套件文件 |

## 用戶端 SDK 與範例

### 用戶端 SDK

- **JavaScript**：[nano-websocket-client](https://github.com/nano-ecosystem/nano-websocket-client)、[nano-egret-client](https://github.com/nano-ecosystem/nano-egret-client)
- **TypeScript / Cocos Creator**：[nano-client-ts](https://github.com/adoontheway/nano-client-ts)

### 生態系與第三方外掛

官方第三方外掛、外部整合（如 etcd / Consul / NATS / Kubernetes 的 `cluster.Discovery` 服務探索後端、KCP / QUIC 等自訂 `cluster.Transport` 傳輸外掛、Prometheus / OpenTelemetry `cluster.Metrics` 匯出器與自訂編解碼器）以及用戶端 SDK 均統一維護於 **[Nano Ecosystem](https://github.com/nano-ecosystem)** 組織，讓核心框架 `github.com/nano-ecosystem/nano` 持續保持輕量與精簡相依。

### 範例專案

- [WebSocket 聊天室](../../examples/demo/chat) — 約 100 行 Go 程式碼打造的完整聊天伺服器
- [小蝌蚪即時互動範例](../../examples/demo/tadpole) — 即時多人瀏覽器互動展示
- [分散式叢集聊天室](../../examples/cluster) — 多節點 Seed、Edge 與 Chat Domain 服務架構
- [自訂遠端服務路由](../../examples/customroute) — 自訂 Domain 分片選擇策略
- [Nano 麻將伺服器](https://github.com/nano-ecosystem/nanoserver) — 完整實戰多人線上遊戲伺服器

## 開發指南

### 執行測試

```bash
make test
# 或直接執行：
go test -v -race -count=1 ./...
```

### 容器化端對端（E2E）測試

Nano 於 [`tests/e2e`](../../tests/e2e/README.md) 內建多拓撲容器化 E2E 測試套件，涵蓋 Unified 節點 TCP/TLS/Hybrid 傳輸層、多節點分片叢集、`examples/cluster`、容器故障注入混沌測試與高並行壓力測試：

```bash
make e2e-unified-tcp-tls
make e2e-cluster-sharded
make e2e-chaos
# 或依序執行所有拓撲測試：
make e2e
```

### 程式碼檢查與格式化

```bash
make vet
make lint
```

### 重新產生 Protocol Buffers

先安裝 Protocol Buffers 編譯器與 Go 外掛套件：

```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
```

接著執行以下指令重新產生叢集 gRPC 定義：

```bash
make proto
```

### 效能基準測試

```bash
make bench
# 或直接執行：
go test -v -tags benchmark ./benchmark/io
```

## AI 與 Agent 支援

Nano 針對使用框架的應用開發者與參與專案協作的貢獻者，皆提供原生 AI 友好支援：

- **儲存庫 AI 指南**：[AGENTS.md](../../AGENTS.md)（由 [CLAUDE.md](../../CLAUDE.md) 自動匯入，並提供 [.github/copilot-instructions.md](../../.github/copilot-instructions.md)）
- **Agent Skills（`skills/`）**：檢視 [Skills 目錄](../../skills/README.md) 或透過 `npx skills add nano-ecosystem/nano` 直接安裝（涵蓋 Nano 應用與叢集開發，以及符合規範的 PR、Issue、E2E 測試與多語系文件維護）
- **機器可讀網站端點**：[nanogg.dev/llms.txt](https://nanogg.dev/llms.txt)、[nanogg.dev/agents.md](https://nanogg.dev/agents.md) 與 [nanogg.dev/skills.json](https://nanogg.dev/skills.json)

## 參與貢獻

歡迎各種形式的貢獻！提出 Pull Request 前請先閱讀 [CONTRIBUTING.md](../../CONTRIBUTING.md)。

## 授權條款

Nano 採用 [MIT 授權條款](../../LICENSE) 釋出。
