---
title: 設計模式
description: "Nano 開箱即無競態並行模型、四級元件排程、無競態非同步 I/O、Actor 與位置透明呼叫的權威實戰指南。"
group: start
order: 20
---

# 設計模式

Nano 圍繞**開箱即無競態（Pit-of-Success）並行模型**設計：你以最自然、道地的 Go 風格撰寫的程式碼，天生即無資料競態、無死結且位置透明——無論它執行在單一 Unified 行程內，或是跨 Edge 與 Domain 節點水平擴展。

本指南介紹使用 Nano 打造正式環境級伺服器的核心架構模式。

## 1. 開箱即無競態並行模型

即時遊戲與訊息伺服器傳統上容易反覆遭遇三類並行缺陷：
1. **共享狀態資料競態**：訊息處理函式、計時器回呼、非同步 I/O 完成回呼與 Session 斷線掛鉤同時存取相同狀態。
2. **請求關聯（MID）錯亂**：當非同步處理函式仍在等待資料庫或 RPC 回傳時，同一連線上又送達第二筆請求，導致訊息 ID 被覆寫。
3. **跨元件死結**：當一個元件在循序 goroutine 中同步呼叫另一個同屬循序排程的元件時發生互等。

Nano 從架構設計上直接根除上述三類問題：

- **不可變請求 Context（`ctx`）**：每一筆進站請求都會獲得攜帶 `*session.Session`（`session.FromContext`）、不可變請求訊息 ID（`session.MIDFromContext`）、路由（`session.RouteFromContext`）以及目前排程器（`scheduler.FromContext`）的 `context.Context`。回傳 `(*Resp, error)` 會自動以該精確 MID 回覆；明確呼叫 `s.Respond(ctx, v)` 則強制最多回覆一次（重複回覆回傳 `session.ErrReplyAlreadySent`），並拒絕在 `Notify` 請求上回覆（回傳 `session.ErrNoRequestMID`）。
- **自動取消的 Session Context**：當 `s.Close()`、`s.Kick()` 或 `session.Lifetime.Close()` 執行時，`s.Context()` 會自動取消，且所有請求 `ctx` 均衍生自 `s.Context()`——一旦玩家斷線，下游資料庫查詢與 RPC 會立即中止。
- **元件綁定循序車道**：每個元件在註冊時宣告一次並行層級。其處理函式、`component.SessionCloser` 斷線掛鉤、車道綁定計時器與 `scheduler.Async(...).Then(...)` 接續回呼全數於該元件**自身的車道**上執行。
- **位置透明的 `s.Call`**：透過 `s.Call(ctx, "Svc.Method", req, &resp)` 進行跨元件呼叫時，若目標位於本機，Nano 會分派至目標元件的排程車道（若當前已處於同一條精確車道，則直接**內聯執行**以防止自我死結）；若位於遠端，則透過 gRPC 透明轉送。

## 2. 元件生命週期與同車道斷線清理

將領域邏輯劃分為高內聚力的元件（`Auth`、`Lobby`、`Room`、`Inventory`、`Guild`），嵌入 `component.Base` 並明確切分各個生命週期階段：

- **`Init()`**：配置內部 map、佇列或 `scheduler.Actor` 實例，並串接相依物件。
- **`AfterInit()`**：啟動計時器（`scheduler.Every`、`lane.Every`、`actor.Every`），並參照其他已完成初始化的元件。
- **`BeforeShutdown()`**：停止計時器、將髒狀態刷入儲存層，並通知線上玩家。
- **`Shutdown()`**：關閉外部連線池（資料庫、快取、訊息佇列）與自訂的 `scheduler.Lane` / `KeyedQueue` / `Actor` 實例。

Nano 會依註冊的相反順序呼叫 `BeforeShutdown` 與 `Shutdown`，與 Go 的 `defer` 語意一致。

### 優先使用 `component.SessionCloser` 而非全域 `OnClosed`

當元件使用專屬車道或依鍵排程器時，在全域 `session.Lifetime.OnClosed` 回呼中修改元件內部 map 會造成跨 goroutine 資料競態。請改為實作 `component.SessionCloser`：

```go
type Room struct {
	component.Base
	group   *nano.Group
	players map[int64]*Player
}

// OnSessionClosed 會在 Room 自身的精確排程車道上執行——無須互斥鎖。
func (r *Room) OnSessionClosed(s *session.Session) {
	delete(r.players, s.ID())
	_ = r.group.Leave(s)
}
```

> [!TIP]
> `session.Lifetime.OnClosed` 與 `session.Lifetime.OnBound` 應保留給本身即為執行緒安全的橫切基礎設施（計量指標、稽核日誌、連線註冊表）。凡屬元件自持的狀態，請一律使用 `component.SessionCloser`。

## 3. 四級元件綁定排程

透過 `nano.WithComponent` 或 `component.NewRegistry().Register` 註冊元件時，為每個元件挑選合適的隔離層級：

| 層級 | 選項 | 底層原語 | 適用場景 | 狀態鎖定需求 |
| --- | --- | --- | --- | --- |
| **1. 全域循序** | *（預設）* | `scheduler.Global()` | 大多數遊戲邏輯、中小型伺服器、同一迴圈內的跨元件狀態 | 無須加鎖（單一 goroutine） |
| **2. 專屬車道** | `component.WithDedicatedScheduler()` | `scheduler.Lane` | 高負載獨立子系統（配對系統、聊天中心、排行榜） | 元件內無須加鎖 |
| **3. 依鍵循序車道** | `component.WithKeyedScheduler(fn)`<br>`component.WithUIDScheduler()`<br>`component.WithSessionScheduler()` | `scheduler.KeyedQueue[string]` | 依房間、依玩家或依公會跨 CPU 核心水平並行 | 同一鍵內無須加鎖 |
| **4. 無狀態並行** | `component.WithConcurrent()` | 每請求獨立 goroutine | 純 I/O 閘道、驗證器、唯讀資料庫／HTTP 代理 | 須無狀態或執行緒安全 |
| **自訂解析器** | `component.WithSchedulerResolver(fn)` | 任意 `scheduler.Scheduler` | 依 Session 動態決定車道（例如直接路由至外部 `scheduler.Lane` 或 `actor.Lane(roomID)`） | 目標車道內無須加鎖 |

```go
reg := component.NewRegistry()

// 第 1 級：全域單一 goroutine 迴圈（預設）
reg.Register(NewLobby())

// 第 2 級：為配對服務配置專屬循序 goroutine
reg.Register(NewMatchMaker(), component.WithDedicatedScheduler())

// 第 3 級：依 Session 上保存的 room_id 為每個房間分配獨立循序車道
reg.Register(NewRoomService(), component.WithKeyedScheduler(func(s *session.Session) string {
	return s.String("room_id")
}))

// 第 3 級捷徑：嚴格依 UID 或依 Session ID 循序執行
reg.Register(NewInventory(), component.WithUIDScheduler())
reg.Register(NewSessionGate(), component.WithSessionScheduler())

// 第 4 級：無狀態 I/O 每請求獨立 goroutine 並行執行
reg.Register(NewAuthProxy(), component.WithConcurrent())

// 自訂解析器：直接路由至外部 Actor 或房間 Lane
reg.Register(NewArena(), component.WithSchedulerResolver(func(s *session.Session) scheduler.Scheduler {
	return arenaActor.Lane(s.String("arena_id"))
}))
```

### 車道綁定計時器

全域計時器（`scheduler.Every`、`scheduler.After`、`scheduler.Repeat`、`scheduler.ScheduleCondition`）皆在 `scheduler.Global()` 上執行。當你持有專屬的 `scheduler.Lane`、`scheduler.KeyedQueue[K]` 或 `scheduler.Actor[K, S]` 時，請一律透過該車道本身排程計時器（`lane.Every`、`lane.After`、`queue.Every`、`queue.After`、`actor.Every`、`actor.After`），確保計時器回呼與實體狀態異動執行於**同一條循序車道**。

## 4. 使用 `scheduler.Async` 與 `Result[T]` 實現無競態非同步 I/O

**循序車道（第 1–3 級）黃金準則**：絕不可在共享循序 goroutine 上阻塞執行 SQL、Redis、HTTP 或磁碟 I/O。

Nano 提供 `scheduler.Async[T](ctx, fn) *scheduler.Result[T]`，支援兩種易用的消費模式：

### 模式 A：非阻塞同車道接續（`.Then` / `ThenMap`）

在共享循序車道（`Global()`、`WithDedicatedScheduler()` 或房間分鍵車道）上使用 `.Then(...)`，讓車道在背景 I/O 執行期間能立即繼續處理其他玩家請求。背景工作完成後，Nano 會自動將 `.Then(...)` 切回從 `ctx` 擷取的**原發起請求的精確排程車道**：

```go
func (a *Account) LoadProfile(ctx context.Context, s *session.Session, req *LoadProfileReq) error {
	scheduler.Async(ctx, func(ctx context.Context) (*Profile, error) {
		// 於背景 worker goroutine 執行；若用戶端斷線，ctx 會自動取消。
		return a.repo.Fetch(ctx, req.UserID)
	}).Then(func(profile *Profile, err error) error {
		// 自動回到 Account 的精確循序車道上執行！
		if err != nil {
			return err // 自動在此車道轉交 nano.WithErrorHandler 處理。
		}
		a.online[req.UserID] = profile
		return s.Respond(ctx, &LoadProfileResp{Profile: profile})
	})
	return nil
}
```

可搭配 `scheduler.ThenMap(res, transformFn)` 在最終 `.Then(...)` 或 `.Await(ctx)` 之前串接具型別的資料轉換。

> [!IMPORTANT]
> 由於 `ctx` 攜帶不可變的請求 MID，在 `.Then(...)` 內呼叫 `s.Respond(ctx, ...)` 永遠會精準回覆原發起請求——即使在查詢期間用戶端又連發了五筆新請求。從 `.Then(...)` 回傳的錯誤也會帶著相同的 `ctx`、`s` 與 `route` 直接導向 `nano.WithErrorHandler`。

### 模式 B：直線式等待（`Await(ctx)`）

在無狀態並行處理函式（`component.WithConcurrent()`）中，或是在依 UID／Session 隔離的車道中需要等待單一使用者的 I/O 而不影響其他使用者時，可以並行扇出多個非同步工作並透過 `.Await(ctx)` 匯合結果：

```go
func (p *ProfileGateway) Dashboard(ctx context.Context, s *session.Session, req *DashReq) (*DashResp, error) {
	profileRes := scheduler.Async(ctx, func(ctx context.Context) (*Profile, error) {
		return p.profiles.Fetch(ctx, req.UserID)
	})
	walletRes := scheduler.Async(ctx, func(ctx context.Context) (*Wallet, error) {
		return p.wallets.Fetch(ctx, req.UserID)
	})

	profile, err := profileRes.Await(ctx)
	if err != nil {
		return nil, err
	}
	wallet, err := walletRes.Await(ctx)
	if err != nil {
		return nil, err
	}
	return &DashResp{Profile: profile, Wallet: wallet}, nil
}
```

若需要底層手動將工作排入全域迴圈，亦可使用 `scheduler.Post(task)` 與 `scheduler.PostContext(ctx, task)`。

## 5. 以 `KeyedQueue[K]` 與 `Actor[K, S]` 管理實體狀態歸屬

### `scheduler.KeyedQueue[K]`

當你需要在元件處理函式分派之外維持依實體的嚴格 FIFO 順序（例如背景 Webhook、跨服務回呼或玩家錢包異動）時，請使用 `scheduler.KeyedQueue[K comparable]`：

```go
q := scheduler.NewKeyedQueue[int64]()
defer q.Close()

err := q.Submit(ctx, s.UID(), func() {
	// 相同 UID 的任務會嚴格循序執行；不同 UID 則可並行處理。
	// 任何 panic 都會自動復原，不會卡死該車道。
})
```

`KeyedQueue` 支援射後不理的 `Enqueue(key, fn)`、整合 Context 的 `Submit(ctx, key, fn)`、車道綁定計時器 `After`/`Every`、`Lane(key)`、`ActiveKeys()`、panic 隔離與閒置鍵值車道的自動回收。

### `scheduler.Actor[K, S]`

對於有狀態的領域實體（對戰、房間、公會、拍賣場），`scheduler.Actor[K, S]` 將 `KeyedQueue[K]` 與工廠函式延遲建立結合起來。呼叫端**絕不會**在 Actor 車道之外持有 `S` 的原始指標——從結構上根除資料競態：

```go
type RoomState struct {
	ID      string
	Players map[int64]string
	Tick    int
}

rooms := scheduler.NewActor(func(roomID string) *RoomState {
	return &RoomState{ID: roomID, Players: make(map[int64]string)}
})
defer rooms.Close()

// 在實體的循序車道上執行具型別的請求回應操作：
count, err := scheduler.Do(ctx, rooms, "room-42", func(st *RoomState) (int, error) {
	st.Players[s.UID()] = "ready"
	return len(st.Players), nil
})

// 射後不理異動、回傳 error 的 Exec、車道綁定計時器與實體淘汰：
_ = rooms.Post("room-42", func(st *RoomState) { st.Tick++ })
_ = rooms.Exec(ctx, "room-42", func(st *RoomState) error { return nil })
tickTimer := rooms.Every("room-42", 100*time.Millisecond, func(st *RoomState) { st.Tick++ })
defer tickTimer.Stop()
_ = rooms.Delete("room-42")
```

## 6. 位置透明的跨元件呼叫（`s.Call` 與 `s.Notify`）

不論 `"Service"` 位於同一個 Unified 執行檔內，或部署在叢集中的獨立 Domain 節點上，Nano 的 `s.Call(ctx, "Service.Method", req, &resp)` 用法完全一致：

```go
func (l *Lobby) QuickMatch(ctx context.Context, s *session.Session, req *QuickMatchReq) (*QuickMatchResp, error) {
	var invResp InventoryResp
	if err := s.Call(ctx, "Inventory.CheckTicket", &TicketReq{UID: s.UID()}, &invResp); err != nil {
		return nil, err
	}
	if !invResp.Valid {
		return nil, ErrNoTicket
	}
	s.Set("ticket_id", invResp.TicketID)
	// 在 Domain 節點上，QuickMatch 返回時 Session 異動會自動同步回 Edge！
	return &QuickMatchResp{Matched: true}, nil
}
```

Nano 底層安全分派 `s.Call` 的機制：

1. **本機元件，不同車道**：Nano 將呼叫分派至目標元件的排程車道，並在遵守 `ctx` 取消的前提下等待結果。
2. **本機元件，相同車道**：Nano 會比對 `scheduler.LaneIDFromContext(ctx)` 與目標車道 ID。若呼叫端**已執行於同一條精確循序車道**（例如兩個皆為預設層級、共用 `scheduler.Global()` 的元件），Nano 會直接**內聯執行**而非重新排入已阻塞的車道——自動避免自我死結。
3. **遠端元件（叢集模式）**：Nano 選取目標 Domain 節點（透過黏性 `s.Router()`、`WithRemoteServiceRoute` 或負載平衡），傳播 `ctx` 逾時期限並透過 gRPC 轉送請求，最後解碼具型別回應或遠端錯誤。

### 自動髒 Session 同步與 `s.Notify`

- **自動髒狀態同步**：呼叫 `s.Bind(uid)`、`s.Set(k, v)` 或 `s.Delete(k)` 會自動將 Session 標記為髒。當處理函式於 Domain 節點執行完畢時，叢集分派器會自動呼叫 `s.SyncIfDirty()`，將更新後的 UID 與鍵值狀態同步回來源 Edge 節點。只有在處理函式執行中途需要立即同步（例如於呼叫下一個讀取該狀態的遠端服務之前）時，才需要明確呼叫 `s.Sync()`。
- **射後不理通知**：不需回應酬載時請使用 `s.Notify("Analytics.Track", event)`（路由與傳輸錯誤仍會回傳給呼叫端）。

關於自訂分片、容錯移轉與可插拔 `cluster.Discovery`，請參閱[分散式叢集](./clustering.md)。

## 7. 橫切關注點：中介軟體、管線與統一錯誤處理

Nano 清楚劃分傳輸層組幀掛鉤與處理函式層級的攔截機制：

- **環繞式中介軟體（`nano.WithMiddleware`）**：使用三參數 `pipeline.HandlerFunc`（`func(ctx context.Context, s *session.Session, msg *pipeline.Message) error`）包覆本機處理函式執行流程。非常適合延遲量測、結構化日誌、OpenTelemetry Span、速率限制與路由層級權限驗證。
- **訊息管線（`nano.WithPipeline`）**：
  - `Inbound()`：於處理函式分派前執行；回傳錯誤將立即中斷後續執行。
  - `Outbound()`：於 `Push`/`Respond` 輸出編碼前執行；適合酬載壓縮、加密或頻寬統計。
- **集中式錯誤處理（`nano.WithErrorHandler`）**：

```go
nano.WithErrorHandler(func(ctx context.Context, s *session.Session, route string, err error) {
	log.Printf("route=%s sid=%d err=%v", route, s.ID(), err)
	if _, ok := session.MIDFromContext(ctx); ok {
		_ = s.Respond(ctx, &ErrorResp{Message: err.Error()})
	}
})
```

`WithErrorHandler` 會接收處理函式回傳的所有非 nil 錯誤、經復原的處理函式 panic，**以及** `Result.Then` 接續回呼回傳的非 nil 錯誤——且永遠於處理函式所屬的排程車道上執行，因此直接呼叫 `s.Respond(ctx, ...)` 回覆完全安全。

## 8. 廣播扇出（`nano.Group`）與單元測試（`nanotest`）

### 使用 `nano.Group` 進行合併廣播

每當需要向多個 Session 推播訊息時，應優先使用 `nano.Group`：

- `Group.Broadcast(route, v)` 會透過已設定的 `codec.Codec` 只將 `v` 序列化一次，並推播給群組內所有成員。
- `Group.Multicast(route, v, filter)` 同樣只序列化一次，並僅推播給符合 `filter(s)` 條件的 Session。
- 在分散式叢集中，`Group` 會依來源 Edge 節點將 Domain Session 分組，對每個 Edge 節點僅發送一次 `HandleBatchPush` RPC，而非發出 `N` 次單筆推播 RPC。
- 在 `OnSessionClosed(s *session.Session)`（`component.SessionCloser`）中清理成員關係，避免殘留無效參照。

### 使用 `nanotest` 撰寫快速、免 Socket 的單元測試

透過 `nanotest` 套件，可在數毫秒內決定性地測試處理函式、中介軟體與非同步流程：

```go
s, entity := nanotest.NewSession()
ctx := nanotest.NewRequestContext(s, 42, "room.join", scheduler.Global())

resp, err := room.Join(ctx, s, &JoinReq{Room: "alpha"})
// 可直接檢驗 resp、entity.FindResponseByMID(42)、entity.FindResponseByRoute("onMembers")、
// entity.Kicked()、entity.KickReason() 或 entity.Closed()。
```
