---
title: 快速入門
description: "透過元件、處理函式、Session、群組與中介軟體，打造你的第一個即時 Nano 伺服器。"
group: start
order: 10
---

# Nano 快速入門

本指南將帶你一步步使用 Nano 建置完整的即時伺服器：一個同時支援 WebSocket 與 TCP 的聊天室，涵蓋 Nano 的核心基礎元件——元件、處理函式、Session、群組、中介軟體與優雅的錯誤處理機制。

## 前置需求

- **Go 1.26 或更新版本**
- 具備 Go modules 基本知識

本教學的完整可執行版本位於 [`examples/demo/chat`](../../examples/demo/chat)。

## 安裝

```bash
go get github.com/nano-ecosystem/nano
```

若想在數秒內建立包含 `nano.yaml`、中介軟體、健康探針與單元測試的專案骨架，也可以安裝官方的 [`nano` CLI](./cli.md)：

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano init --template unified mygame
```

## 核心概念

### 元件

Nano 應用程式是由低耦合的**元件（Component）**組合而成。每個元件皆實作 `component.Component` 介面，並提供四個生命週期掛鉤：

- `Init()` — 在伺服器啟動時、開始接收用戶端流量之前執行。
- `AfterInit()` — 在所有已註冊元件皆完成 `Init()` 後執行。
- `BeforeShutdown()` — 當伺服器開始關閉時，依註冊的相反順序執行。
- `Shutdown()` — 在所有 `BeforeShutdown()` 掛鉤完成後，依註冊的相反順序執行。

只需嵌入 `component.Base` 即可繼承預設的空實作，僅覆寫所需的掛鉤方法：

```go
type Room struct {
	component.Base
	group *nano.Group
}
```

### 處理函式

**處理函式（Handler）**是元件上用來處理用戶端訊息的公開方法。當方法符合以下兩種簽章之一時，Nano 會透過反射自動探索並註冊：

```go
// 具型別酬載的處理函式（透過設定的 Serializer 自動反序列化）
func (r *Room) Message(s *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

// 原始酬載處理函式（直接接收網路層位元組）
func (r *Room) Ping(s *session.Session, raw []byte) error {
	return s.Response(raw)
}
```

Nano 預設使用 Protocol Buffers（`serialize/protobuf`）。若要改用 JSON，請傳入 `nano.WithSerializer(json.NewSerializer())`。

### 路由

**路由（Route）**用來定址處理函式或推播事件：

- **用戶端至伺服器路由**：採用 `<Service>.<Handler>` 格式（例如 `room.message` 或 `Room.Message`）。可搭配 `component.WithName` 與 `component.WithNameFunc` 自訂名稱。
- **伺服器至用戶端路由**：用於識別用戶端處理的推播事件（例如 `onMessage`、`onNewUser`）。

### 連線工作階段（Session）

`*session.Session` 代表一個作用中的用戶端連線，提供以下能力：

- 全域唯一的 Snowflake ID（`s.ID()`）與選用的使用者綁定（`s.Bind(uid)` / `s.UID()`）。
- 執行緒安全的個別連線鍵值狀態存取（`s.Set`、`s.String`、`s.Int64`、`s.State`、`s.Restore`）。
- 用戶端訊息收發（`s.Response`、`s.Push`、`s.Kick("reason")`）與叢集 RPC（`s.Call`、`s.RPC`、`s.Sync`）。
- 全域生命週期掛鉤（`session.Lifetime.OnClosed`、`session.Lifetime.OnBound`）。

### 群組

`*nano.Group` 維護一組具名 Session 集合，透過 `Broadcast` 與帶篩選條件的 `Multicast` 實現高效扇出推播。每次呼叫只會將酬載序列化一次，再推播給所有符合條件的 Session。在叢集模式下，指向同一個 Edge 節點的推播會自動合併為單次批次 RPC（`HandleBatchPush`）。

### 訊息型別

| 型別 | 方向 | 說明 |
| --- | --- | --- |
| **Request** | 用戶端 -> 伺服器 | 透過訊息 ID 關聯；伺服器以 `s.Response(v)` 回覆。 |
| **Response** | 伺服器 -> 用戶端 | 帶有相同訊息 ID，用來回覆用戶端的 `Request`。 |
| **Notify** | 用戶端 -> 伺服器 | 射後不理的單向訊息，不預期伺服器回覆。 |
| **Push** | 伺服器 -> 用戶端 | 由伺服器透過 `s.Push`、`Group.Broadcast` 或 `Group.Multicast` 主動推播的事件。 |

## 建置聊天伺服器

以下範例使用 `nano.WithHybridTransport(true)` 在連線埠 `:3250` 同時接受純 TCP 與 WebSocket 連線，透過 `nano.WithMiddleware` 記錄處理函式延遲，並以 `nano.WithErrorHandler` 回傳結構化錯誤：

```go
package main

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/serialize/json"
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
	session.Lifetime.OnClosed(func(s *session.Session) {
		_ = r.group.Leave(s)
	})
	r.timer = scheduler.NewTimer(time.Minute, func() {
		log.Printf("active room members: %d", r.group.Count())
	})
}

func (r *Room) BeforeShutdown() {
	if r.timer != nil {
		r.timer.Stop()
	}
}

func (r *Room) Join(s *session.Session, _ []byte) error {
	if err := s.Bind(s.ID()); err != nil {
		return err
	}
	if err := s.Push("onMembers", &AllMembers{Members: r.group.Members()}); err != nil {
		return err
	}
	if err := r.group.Broadcast("onNewUser", &NewUser{
		Content: fmt.Sprintf("User %d joined the room", s.UID()),
	}); err != nil {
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
		nano.WithHybridTransport(true),
		nano.WithWSPath("/nano"),
		nano.WithCheckOriginFunc(func(_ *http.Request) bool { return true }),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithComponents(components),
		nano.WithHealthAddr(":18080"),
		nano.WithMiddleware(func(next pipeline.HandlerFunc) pipeline.HandlerFunc {
			return func(s *session.Session, msg *pipeline.Message) error {
				start := time.Now()
				err := next(s, msg)
				log.Printf("route=%s sid=%d duration=%s err=%v", msg.Route, s.ID(), time.Since(start), err)
				return err
			}
		}),
		nano.WithErrorHandler(func(s *session.Session, _ string, err error) {
			if s.LastMid() > 0 {
				_ = s.Response(&ErrorResponse{Error: err.Error()})
			}
		}),
	)
}
```

## 測試你的伺服器

你可以使用任何相容 Pomelo 的 WebSocket/TCP SDK 連線至此伺服器，或直接於 Go 中使用 Nano 的多傳輸測試用戶端（`tests/e2e/client`）：

```go
ctx := context.Background()
c, err := client.DialWS(ctx, "ws://127.0.0.1:3250/nano")
// 或在完全相同的連線埠上使用純 TCP：
// c, err := client.DialTCP(ctx, "127.0.0.1:3250")
```

隨時可透過 `nano.WithHealthAddr(":18080")` 啟用的健康診斷伺服器檢視執行期狀態：

```bash
curl http://127.0.0.1:18080/healthz
curl http://127.0.0.1:18080/readyz
curl http://127.0.0.1:18080/stats
```

## 下一步

- 閱讀 [Nano CLI](./cli.md)，學習快速建立 Unified 或多節點叢集骨架，並以 `nano dev` 與 `nano stats` 在本機執行與診斷。
- 閱讀[設計模式](./design_patterns.md)，深入了解單一 goroutine 排程、非同步 I/O、`LocalScheduler` 與 `KeyedQueue`。
- 閱讀[通訊協定](./communication_protocol.md)與[路由壓縮](./route_compression.md)，掌握二進位網路封包格式。
- 閱讀[分散式叢集](./clustering.md)，學習如何水平擴展至 `Unified`、`Seed`、`Edge` 與 `Domain` 節點。
