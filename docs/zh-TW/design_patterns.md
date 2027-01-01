---
title: 設計模式
description: "使用 Nano 打造無鎖、可擴展、符合正式環境標準之伺服器的建議架構模式。"
group: start
order: 20
---

# 設計模式

本指南整理了使用 Nano 建置結構清晰、高吞吐量伺服器的實戰架構模式。

## 1. 元件生命週期與相依性組裝

將領域邏輯劃分為高內聚力的元件（例如 `Auth`、`Lobby`、`Room`、`Inventory`），嵌入 `component.Base` 並明確切分各個生命週期階段：

- **`Init()`**：配置內部 map 並串接相依物件。
- **`AfterInit()`**：註冊 `session.Lifetime.OnClosed` / `OnBound` 回呼、啟動 `scheduler.NewTimer` 排程工作，並參照其他已完成初始化的元件。
- **`BeforeShutdown()`**：停止計時器、將未寫入的髒狀態刷入儲存層，並通知線上玩家。
- **`Shutdown()`**：關閉外部連線池（資料庫、快取、訊息佇列）。

Nano 會依註冊的相反順序呼叫 `BeforeShutdown` 與 `Shutdown`，與 Go 的 `defer` 語意一致。

## 2. 單一 Goroutine 邏輯模型與非同步 I/O

預設情況下，Nano 會在單一主邏輯 goroutine（`scheduler.Sched`）上循序執行所有元件處理函式與 `scheduler.Timer` 回呼。

- **優點**：在處理函式與計時器中可直接修改領域狀態（玩家清單、房間、對戰狀態），完全不需要互斥鎖，也沒有死結風險。
- **原則**：絕不可在排程器 goroutine 上執行阻塞式 I/O（SQL、Redis、HTTP）。應於背景 worker goroutine 執行阻塞操作，再透過 `scheduler.PushTask` 將後續邏輯推回排程器執行：

```go
func (a *Account) LoadProfile(s *session.Session, req *LoadProfileReq) error {
	mid := s.LastMid()
	go func() {
		profile, err := a.repo.Fetch(req.UserID)
		scheduler.PushTask(func() {
			if err != nil {
				_ = s.ResponseMID(mid, &LoadProfileResp{Err: err.Error()})
				return
			}
			a.online[req.UserID] = profile
			_ = s.ResponseMID(mid, &LoadProfileResp{Profile: profile})
		})
	}()
	return nil
}
```

> [!TIP]
> 請在啟動 goroutine 之前先擷取 `mid := s.LastMid()`，並改用 `s.ResponseMID(mid, ...)` 回覆，避免在非同步呼叫執行期間，同一 Session 收到後續請求而覆寫關聯的訊息 ID。

## 3. 使用 `LocalScheduler` 擴展熱點元件

當單一主邏輯 goroutine 成為 CPU 瓶頸時（例如數百個活躍對戰房間同時執行物理運算或 AI 幀更新），可透過 `component.WithSchedulerName` 將元件綁定至 Session 層級的排程器：

1. 註冊元件時指定 `component.WithSchedulerName("room_sched")`。
2. 實作 `scheduler.LocalScheduler`（`Schedule(task scheduler.Task)`），常見做法為使用單一 goroutine 持續消化帶緩衝的任務 channel。
3. 玩家進入房間時，將該房間的排程器寫入其 Session：`s.Set("room_sched", roomSched)`。

Nano 會直接將該元件的請求分派至對應 Session 的 `LocalScheduler`，在釋放房間層級並行運算能力的同時，仍保有各房間內部狀態無鎖化的優勢。

## 4. 使用 `scheduler.KeyedQueue[K]` 實現依鍵循序執行

當在多個 goroutine 或多個 `LocalScheduler` 之間處理並行工作，且針對**同一個實體鍵值**（例如玩家錢包、公會金庫或對戰狀態）的操作必須嚴格依先進先出（FIFO）順序執行時，請使用 `scheduler.KeyedQueue[K comparable]`：

```go
q := scheduler.NewKeyedQueue[int64]()
defer q.Close()

err := q.Enqueue(s.UID(), func() {
	// 相同 UID 的任務會嚴格循序執行；不同 UID 則可並行處理。
	// 任何 panic 都會自動復原，不會卡死該通道。
})
```

`KeyedQueue` 支援整合 `context.Context` 取消機制（`EnqueueContext`）、panic 隔離，以及閒置鍵值通道的自動回收。

## 5. 橫切關注點：中介軟體與管線

Nano 提供兩層相輔相成的攔截機制：

- **環繞式中介軟體（`nano.WithMiddleware`）**：包覆本機處理函式的執行流程（`func(next pipeline.HandlerFunc) pipeline.HandlerFunc`），非常適合用於延遲量測、結構化日誌、分散式追蹤 span、結合 panic 復原的錯誤補強，以及路由層級權限驗證。
- **訊息管線（`nano.WithPipeline`）**：
  - `Inbound()`：於處理函式分派前執行；若回傳錯誤將立即中斷後續執行。
  - `Outbound()`：於 `Push`/`Response` 輸出編碼前執行；適合用於酬載壓縮、加密或頻寬計費統計。
- **集中式錯誤處理（`nano.WithErrorHandler`）**：接收處理函式回傳的所有非 nil 錯誤**以及**經復原的處理函式 panic，並在該處理函式所屬的排程器 goroutine 上執行，讓你能安全地透過 `s.Response` 回傳一致格式的錯誤回應。

## 6. 使用 `nano.Group` 進行廣播扇出

每當需要向多個 Session 進行廣播或多點傳送時，應優先使用 `nano.Group`：

- `Group.Broadcast(route, v)` 只會將 `v` 序列化一次，並投遞給群組內所有成員。
- `Group.Multicast(route, v, filter)` 只會將 `v` 序列化一次，並僅投遞給 `filter(s)` 回傳 `true` 的 Session。
- 在分散式叢集中，`Group` 會依來源 Edge 節點將 Domain Session 分組，對每個 Edge 節點僅發送一次 `HandleBatchPush` RPC，而非發出 `N` 次單筆推播 RPC。
- 請務必在 `session.Lifetime.OnClosed` 中呼叫 `group.Leave(s)`，避免殘留無效參照。

## 7. 分散式 Session 歸屬與叢集呼叫

在多節點叢集環境下：

- 在 Domain 節點呼叫 `s.Bind(uid)` 或更新需持久寫回來源 Edge 節點的 Session 鍵值狀態後，請呼叫 `s.Sync()`。
- 需要同步且具型別回應與遠端錯誤傳遞的 Session 範疇 RPC 時，使用 `s.Call(ctx, "Service.Method", req, &resp)`。
- 發送不需回傳酬載的單向 Session 範疇通知時，使用 `s.RPC("Service.Method", payload)`（路由與傳輸錯誤仍會回傳給呼叫端）。
- 關於分片、容錯移轉與可插拔服務探索的詳細說明，請參閱[分散式叢集](./clustering.md)。
