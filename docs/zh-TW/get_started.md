---
title: 快速入門
description: "透過元件、三參數處理函式、Session、群組與中介軟體，打造你的第一個即時 Nano 伺服器。"
group: start
order: 10
---

# Nano 快速入門

本指南將帶你一步步使用 Nano 建置完整的即時伺服器：一個同時支援 WebSocket 與 TCP 的聊天室，涵蓋 Nano 的核心基礎元件——元件、標準三參數處理函式、Session、群組、中介軟體、以 `nanotest` 撰寫單元測試與優雅的錯誤處理機制。

## 前置需求

- **Go 1.26 或更新版本**
- 具備 Go modules 基本知識

本教學的完整可執行版本位於 [`examples/demo/chat`](../../examples/demo/chat)。

## 安裝

```bash
go get github.com/nano-ecosystem/nano
```

若想在數秒內建立包含 `nano.yaml`、中介軟體、健康探針與 `nanotest` 單元測試的專案骨架，也可以安裝官方的 [`nano` CLI](./cli.md)：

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

只需嵌入 `component.Base` 即可繼承預設的空實作，僅覆寫所需的掛鉤方法。若你的元件維護了連線層級的狀態（例如房間成員或玩家對應表），請實作 `component.SessionCloser`（`OnSessionClosed(s *session.Session)`），讓斷線清理自動在該元件**自身的排程車道**上執行，無須手動使用互斥鎖：

```go
type Room struct {
	component.Base
	group *nano.Group
}

func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}
```

可透過 `nano.WithComponent(comp, opts...)` 逐一註冊元件，或以 `component.NewRegistry()` 建立註冊表並傳入 `nano.WithRegistry(reg)`。

### 處理函式

**處理函式（Handler）**是元件上用來處理用戶端訊息的公開方法。當方法符合以下四種標準三參數簽章之一時，Nano 會透過反射自動探索並註冊：

```go
// 請求／回應處理函式：回傳 (*Resp, error) 會使用 ctx 中攜帶的不可變請求訊息 ID 自動回覆。
func (r *Room) Join(ctx context.Context, s *session.Session, req *JoinReq) (*JoinResp, error) {
	return &JoinResp{Result: "success"}, nil
}

// 通知（或手動回覆）處理函式：僅回傳 error，或明確呼叫 s.Respond(ctx, resp)。
func (r *Room) Message(ctx context.Context, s *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

// 原始酬載處理函式：直接接收網路層位元組（回傳 ([]byte, error) 或 error）。
func (r *Room) Ping(ctx context.Context, s *session.Session, raw []byte) ([]byte, error) {
	return raw, nil
}
```

Nano 預設使用 Protocol Buffers（`codec.Protobuf()`）。若要改用 JSON，請傳入 `nano.WithCodec(codec.JSON())`，亦可提供任意自訂的 `codec.Codec` 實作。

### 路由

**路由（Route）**用來定址處理函式或推播事件：

- **用戶端至伺服器路由**：採用 `<Service>.<Handler>` 格式（例如 `room.message` 或 `Room.Message`）。可搭配 `component.WithName` 與 `component.WithNameFunc` 自訂名稱。
- **伺服器至用戶端路由**：用於識別用戶端處理的推播事件（例如 `onMessage`、`onNewUser`）。

### 連線工作階段（Session）

`*session.Session` 代表一個作用中的用戶端連線，提供以下能力：

- 全域唯一的 Snowflake ID（`s.ID()`）與選用的使用者綁定（`s.Bind(uid)` / `s.UID()`，當 `uid < 1` 時回傳 `session.ErrInvalidUID`）。
- 執行緒安全的個別連線鍵值狀態存取（`s.Set`、`s.Has`、`s.Delete`、`s.String`、`s.Int64`、`s.State`、`s.Restore`）。
- 請求 Context 整合：`s.Context()`（於 `Close()` / `Kick()` 時自動取消）、`s.Respond(ctx, v)`（防範重複回覆並回傳 `session.ErrReplyAlreadySent`，於 Notify Context 中呼叫回傳 `session.ErrNoRequestMID`）、`session.MIDFromContext(ctx)`、`session.RouteFromContext(ctx)` 與 `session.FromContext(ctx)`。
- 用戶端訊息收發（`s.Push`、`s.Kick("reason")`）與位置透明的服務呼叫（`s.Call(ctx, "Service.Method", req, &resp)`、`s.Notify("Service.Method", payload)`）。
- Domain 節點自動髒 Session 同步：`s.Bind`、`s.Set` 與 `s.Delete` 會將 Session 標記為髒，叢集分派器會在處理函式結束後自動呼叫 `s.SyncIfDirty()`（若需於處理函式執行中途立即同步，也可手動呼叫 `s.Sync()`）。
- 全域生命週期掛鉤（`session.Lifetime.OnClosed`、`session.Lifetime.OnBound`）。

### 群組

`*nano.Group` 維護一組具名 Session 集合，透過 `Broadcast` 與帶篩選條件的 `Multicast` 實現高效扇出推播（若在 `Close()` 後操作將回傳 `nano.ErrGroupClosed`）。每次呼叫只會將酬載序列化一次，再推播給所有符合條件的 Session。在叢集模式下，指向同一個 Edge 節點的推播會自動合併為單次批次 RPC（`HandleBatchPush`）。

### 訊息型別

| 型別 | 方向 | 說明 |
| --- | --- | --- |
| **Request** | 用戶端 -> 伺服器 | 透過 `ctx` 中不可變的訊息 ID 關聯；回傳 `(*Resp, error)` / `([]byte, error)` 或透過 `s.Respond(ctx, v)` 回覆。 |
| **Response** | 伺服器 -> 用戶端 | 帶有相同訊息 ID，用來回覆用戶端的 `Request`。 |
| **Notify** | 用戶端 -> 伺服器 | 射後不理的單向訊息，不預期伺服器回覆（呼叫 `s.Respond` 會回傳 `session.ErrNoRequestMID`）。 |
| **Push** | 伺服器 -> 用戶端 | 由伺服器透過 `s.Push`、`Group.Broadcast` 或 `Group.Multicast` 主動推播的事件。 |

## 建置聊天伺服器

以下範例使用 `nano.WithHybridTransport()` 在連線埠 `:3250` 同時接受純 TCP 與 WebSocket 連線，透過 `nano.WithMiddleware` 記錄處理函式延遲，以 `component.SessionCloser` 在同車道清理斷線 Session，並以 `nano.WithErrorHandler` 回傳結構化錯誤：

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

// OnSessionClosed 實作 component.SessionCloser，並於 Room 自身的車道上執行。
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

## 測試你的伺服器

### 使用 `nanotest` 進行處理函式單元測試

透過 `nanotest.NewSession()` 與 `nanotest.NewRequestContext(...)`，無須開啟網路 socket 即可直接對元件處理函式進行單元測試：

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

### 實際用戶端連線與診斷

你可以使用任何官方 Nano 用戶端 SDK——[Go](https://github.com/nano-ecosystem/nano-client-go)、[TypeScript/JavaScript](https://github.com/nano-ecosystem/nano-client-ts)、[Python](https://github.com/nano-ecosystem/nano-client-python)、[C#/.NET 與 Unity](https://github.com/nano-ecosystem/nano-client-csharp) 或 [Rust](https://github.com/nano-ecosystem/nano-client-rust)——進行整合測試、壓力機器人或遊戲用戶端開發。例如在 Go 中使用 `github.com/nano-ecosystem/nano-client-go`：

```go
ctx := context.Background()
c, err := nanoclient.DialWS(ctx, "ws://127.0.0.1:3250/nano")
// 或在完全相同的連線埠上使用純 TCP：
// c, err := nanoclient.DialTCP(ctx, "127.0.0.1:3250")
```

隨時可透過 `nano.WithHealthAddr(":18080")` 啟用的健康診斷伺服器檢視執行期狀態：

```bash
curl http://127.0.0.1:18080/healthz
curl http://127.0.0.1:18080/readyz
curl http://127.0.0.1:18080/stats
```

## 下一步

- 閱讀 [Nano CLI](./cli.md)，學習快速建立 Unified 或多節點叢集骨架，並以 `nano dev` 與 `nano stats` 在本機執行與診斷。
- 閱讀[設計模式](./design_patterns.md)，掌握 Nano 的四級排程、`scheduler.Async`/`Result`、`scheduler.Actor`、`SessionCloser` 與位置透明的 `s.Call`。
- 閱讀[通訊協定](./communication_protocol.md)與[路由壓縮](./route_compression.md)，掌握二進位網路封包格式。
- 閱讀[分散式叢集](./clustering.md)，學習如何水平擴展至 `Unified`、`Seed`、`Edge` 與 `Domain` 節點。
