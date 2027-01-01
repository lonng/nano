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

Nano 是一個專為 Go 語言打造的輕量級、高效能遊戲伺服器網路框架。它提供簡潔的元件架構、精簡的二進位傳輸協定、單一 goroutine 邏輯排程，以及內建的 gRPC 叢集支援，讓你可以專注於遊戲玩法與應用邏輯，而無須撰寫繁瑣的底層網路樣板程式碼。

完整線上文件請參閱 **[nanogg.dev](https://nanogg.dev)**，或於儲存庫的 [`docs/`](./get_started.md) 目錄中閱讀六種語言版本。

Nano 非常適合用於即時多人線上遊戲、社群遊戲、行動裝置遊戲後端，以及各種規模的互動式 WebSocket 服務。

歡迎加入社群：[Discord](https://discord.gg/eHEDrBH5PV) 或 [Reddit](https://www.reddit.com/r/nanolabs/)。

## 核心特色

- **元件化架構**：將處理函式組織為可重複使用的元件，支援完整生命週期掛鉤（`Init`、`AfterInit`、`BeforeShutdown`、`Shutdown`）、環繞式中介軟體（`WithMiddleware`）、統一錯誤處理（`WithErrorHandler`），以及基於反射的自動路由探索。
- **循序邏輯排程**：預設所有處理函式與計時器皆在單一主邏輯 goroutine 上循序執行，從根本消除遊戲邏輯中的鎖競爭；同時提供元件層級的 `scheduler.LocalScheduler` 路由與 `scheduler.KeyedQueue`，滿足高並行工作負載需求。
- **彈性傳輸層與連線治理**：原生支援純 TCP（明文與 TLS）、WebSocket（WS/WSS）、單一連線埠 TCP+WebSocket 混合多工（`WithHybridTransport`）、可插拔 `cluster.Transport`（可整合 KCP/QUIC）、連線數上限（`WithMaxConnections`）、交握逾時與 IP 過濾。
- **Unified Node 架構與內建分散式叢集**：可在單一零 RPC 開銷的 **Unified** 行程內執行全部角色，亦可透過 gRPC 跨 **Seed**（或可插拔 `cluster.Discovery`）、**Edge** 與 **Domain** 節點水平擴展，具備黏性 Session 路由、Session 狀態同步（`s.Sync`）、綁定 Session 的請求回應式 RPC（`s.Call`）、跨 Edge 批次推播，以及伺服器主動踢除（`s.Kick`）。
- **官方 CLI（`nano`）**：基於 Cobra（`spf13/cobra`）打造並支援 Shell 自動補全；快速建立 Unified 或叢集專案骨架（`nano init`）、產生元件與節點（`nano add`）、於本機以 `/readyz` 就緒把關與熱重載執行多節點拓撲（`nano dev`），並即時檢視 `/stats`（`nano stats`）。
- **可插拔序列化、管線與可觀測性**：內建 Protocol Buffers（預設）與 JSON 序列化器、含版本控制的路由字典壓縮、支援合併多點傳送／廣播的 Session 群組、輸入／輸出管線、計量指標掛鉤（`WithMetrics`），以及 `/healthz`、`/readyz`、`/stats` 健康診斷端點（`WithHealthAddr`）。

## 架構總覽

Nano 清楚劃分傳輸層封包組幀、訊息管線、單一 goroutine 元件執行引擎，以及選用的 gRPC 叢集路由：

![Nano 架構圖](../../media/architecture.svg)

一個 Nano 伺服器由一或多個[元件](./get_started.md#元件)組成。每個元件會公開處理方法，並透過 `<Component>.<Handler>` 格式的路由定址。當用戶端送出請求或通知時，Nano 會解碼封包、執行輸入管線掛鉤、將酬載反序列化為處理函式的參數型別，接著分派給本機排程器執行，或透過 gRPC 轉送至遠端 Domain 節點：

- `*session.Session`：代表已連線的用戶端，並保存個別連線的狀態。
- `*PayloadType` 或 `[]byte`：反序列化後的請求酬載，或原始位元組資料。

在處理函式內部，你可以透過 `s.Response(payload)` 回覆呼叫端、以 `s.Push("eventName", payload)` 主動推播伺服器事件、使用 `s.Call(ctx, "Service.Method", req, &resp)` 或 `s.RPC("Service.Method", payload)` 呼叫綁定 Session 的遠端服務，或以 `s.Kick("reason")` 優雅斷開連線。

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

### 處理非同步工作

請避免在主邏輯 goroutine 上執行阻塞式 I/O（例如資料庫查詢或外部 HTTP 呼叫）。應將耗時操作移至獨立的 goroutine 執行，再透過 `scheduler.PushTask` 將狀態更新排回主排程器：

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

### 分散式叢集

Nano 採用 **Unified Node 架構**（`Unified`、`Seed`、`Edge`、`Domain`）。從單一 Unified 行程起步，隨後無須改寫元件處理函式，即可將有狀態的 **Edge** 接入節點與 **Domain** 服務節點拆分為透過 gRPC 協作的水平擴展叢集。

完整的可執行設定請參考[分散式聊天叢集範例](../../examples/cluster)與[自訂遠端路由範例](../../examples/customerroute)。

## 套件架構

| 套件 | 職責 |
| --- | --- |
| `nano` | 伺服器進入點（`Listen`、`Shutdown`）、函式選項（`Option`）與 Session 群組（`Group`） |
| `cluster` | 叢集節點（`Node`）生命週期、TCP/WebSocket 處理器、gRPC 成員管理與連線池 |
| `component` | 元件生命週期介面與基於反射的處理函式探索 |
| `session` | 用戶端連線工作階段狀態、UID 綁定、黏性服務路由器與關閉回呼 |
| `scheduler` | 單一 goroutine 任務佇列、計時器與 `LocalScheduler` 擴充點 |
| `pipeline` | 可組合的輸入與輸出訊息攔截器 |
| `serialize` | 可插拔 `Serializer` 介面，內建 `protobuf` 與 `json` 實作 |
| `service` | 連線數統計與分散式 Snowflake Session ID 產生器 |
| `mock` | 記憶體內 `NetworkEntity` 測試替身，供單元測試處理函式使用 |
| `cmd/nano` | 官方基於 Cobra 的 `nano` CLI（`init`、`add`、`dev`、`stats`、`proto`、`template`、`doctor`、`completion`） |

## 說明文件

歡迎造訪互動式文件網站 **[nanogg.dev](https://nanogg.dev)**，或直接在儲存庫中閱讀以下指南：

| 指南 | 主題 |
| --- | --- |
| [快速入門](./get_started.md) | 核心概念、元件、處理函式、Session、群組與聊天伺服器實戰 |
| [Nano CLI](./cli.md) | 專案骨架建立（`init`）、程式碼產生器（`add`）、本機叢集編排（`dev`）、`stats` 與 `doctor` |
| [設計模式](./design_patterns.md) | 單一 goroutine 排程、非同步 I/O、`LocalScheduler`、`KeyedQueue`、中介軟體與管線 |
| [通訊協定](./communication_protocol.md) | 封包組幀、交握協商（`user`、`500`/`501`、`dictVersion`）、心跳與 `Kick` |
| [路由壓縮](./route_compression.md) | 2 位元組字典路由代碼與 SHA-256 `dictVersion` 重連快取 |
| [分散式叢集](./clustering.md) | Unified Node 架構（`Unified`/`Seed`/`Edge`/`Domain`）、`Session.Sync`、`Session.Call`、自訂分片、批次推播與 `Discovery` |
| [傳輸層與安全性](./transports_and_security.md) | TCP、原生 TCP TLS 1.2+、WS/WSS、Hybrid TCP+WS、自訂 `Transport`、連線治理與 `SingleSession` |
| [可觀測性與維運](./observability_and_operations.md) | `MetricsHooks`、`/healthz`、`/readyz`、`/stats`、Kubernetes 部署、優雅關閉與 E2E 測試 |
| [設定參考](./configuration_reference.md) | 所有 `nano.Option`、`component.Option`、`session` 與 `scheduler` API 完整參考 |
| [API 參考（pkg.go.dev）](https://pkg.go.dev/github.com/nano-ecosystem/nano) | 自動產生的 Go 套件文件 |

## 用戶端 SDK 與範例

### 用戶端 SDK

- **JavaScript**：[nano-websocket-client](https://github.com/nano-ecosystem/nano-websocket-client)、[nano-egret-client](https://github.com/nano-ecosystem/nano-egret-client)
- **TypeScript / Cocos Creator**：[nano-client-ts](https://github.com/adoontheway/nano-client-ts)

### 生態系與第三方外掛

官方第三方外掛、外部整合（如 etcd / Consul / NATS / Kubernetes 的 `cluster.Discovery` 服務探索後端、KCP / QUIC 等自訂 `cluster.Transport` 傳輸外掛、Prometheus / OpenTelemetry `cluster.Metrics` 匯出器與自訂序列化器）以及用戶端 SDK 均統一維護於 **[Nano Ecosystem](https://github.com/nano-ecosystem)** 組織，讓核心框架 `github.com/nano-ecosystem/nano` 持續保持輕量與精簡相依。

### 範例專案

- [WebSocket 聊天室](../../examples/demo/chat) — 約 100 行 Go 程式碼打造的完整聊天伺服器
- [小蝌蚪即時互動範例](../../examples/demo/tadpole) — 即時多人瀏覽器互動展示
- [分散式叢集聊天室](../../examples/cluster) — 多節點 Seed、Edge 與 Chat Domain 服務架構
- [自訂遠端服務路由](../../examples/customerroute) — 自訂 Domain 分片選擇策略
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
