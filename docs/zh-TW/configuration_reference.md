---
title: 設定參考
description: "所有 nano.Option、component.Option、session 方法、scheduler 原語及 codec/pipeline/nanotest API 的完整參考手冊。"
group: reference
order: 10
---

# 設定參考

本參考手冊完整彙整 `nano` 套件中的所有伺服器選項、`component` 套件中的元件註冊選項，以及 `session`、`scheduler`、`codec`、`pipeline` 與 `nanotest` 的核心執行期 API。

## 伺服器選項（`nano.Option`）

於呼叫 `nano.Listen(addr, opts...)` 時傳入以下函式選項。

### 核心與序列化

| 選項 | 預設值 | 說明 |
| --- | --- | --- |
| `WithComponent(comp component.Component, opts ...component.Option)` | 無 | 直接在節點上註冊單一元件及其選項，無須手動建立 `component.Registry`。 |
| `WithRegistry(reg *component.Registry)` | 空 `Registry` | 註冊預先建立的本機 `component.Registry` 元件集合。 |
| `WithCodec(c codec.Codec)` | `codec.Protobuf()` | 設定處理函式參數、回應與推播使用的酬載編解碼器（`codec.Protobuf()`、`codec.JSON()` 或自訂 `codec.Codec`）。 |
| `WithDictionary(dict map[string]uint16)` | 停用 | 設定靜態路由壓縮字典；自動計算 16 字元 SHA-256 `dictVersion`。 |
| `WithTimerPrecision(precision time.Duration)` | `1s` | 全域排程器計時器的滴答精度；若小於 `1ms` 將觸發 panic。 |
| `WithDebug()` | `false` | 啟用詳細的內部診斷日誌。 |
| `WithLogger(l nano.Logger)` | 標準 `log` | 覆寫 Nano 內部使用的日誌記錄器介面（`Println`、`Fatal`、`Fatalf` —— `*log.Logger` 已實作）。 |

### 傳輸層與 TLS

| 選項 | 預設值 | 說明 |
| --- | --- | --- |
| `WithClientAddr(addr string)` | Unified 模式下為 `addr` | Unified 或 Edge 節點面向用戶端的 TCP、TLS、WebSocket 或 Hybrid 監聽位址。 |
| `WithWebSocket()` | `false` | 啟用 WebSocket 傳輸（`ws://` 或 `wss://`）取代純 TCP。 |
| `WithHybridTransport()` | `false` | 啟用單一連線埠純 TCP + WebSocket 混合多工。 |
| `WithWSPath(path string)` | `""`（`"/"`） | 註冊給 WebSocket 升級請求使用的 HTTP 路徑（例如 `"/nano"`）。 |
| `WithCheckOrigin(fn func(*http.Request) bool)` | 全部允許 | 驗證新進 WebSocket 升級請求的 Origin 標頭。 |
| `WithTrustedWebSocketProxies(prefixes ...netip.Prefix)` | `nil` | 只信任指定代理網段轉送的 WebSocket 用戶端位址。 |
| `WithTLS(certFile, keyFile string)` | 明文 | 同時為原生 TCP TLS 與 WSS 監聽器啟用 TLS 1.2+。 |
| `WithTransport(t cluster.Transport)` | `cluster.TCPTransport` | 插入自訂 `net.Listener` 傳輸層（KCP、QUIC、Unix Socket）。 |

### 交握、連線治理與效能

| 選項 | 預設值 | 說明 |
| --- | --- | --- |
| `WithHeartbeatInterval(d time.Duration)` | `30s` | 用戶端心跳間隔（逾時為 `2 * d`）與叢集成員保活間隔（逾 `4 * d` 驅逐）。 |
| `WithHandshakeTimeout(d time.Duration)` | `0`（停用） | 針對新接受的連線強制套用讀取逾時，直到收到 `HandshakeAck`。 |
| `WithHandshakeValidator(fn func(*session.Session, []byte) error)` | 無操作 | 在完成交握前驗證收到的交握 JSON 位元組。 |
| `WithHandshakeHandler(fn func(*session.Session, []byte) (any, error))` | `nil` | 驗證交握位元組，並可選擇性回傳自訂 `"user"` 物件或 `*cluster.HandshakeError`（`500`/`501`）。 |
| `WithMaxConnections(maxConns int64)` | `0`（無上限） | 限制此節點可接受的最大同時用戶端連線數。 |
| `WithIPFilter(fn func(net.Addr) bool)` | `nil` | 當 `fn` 回傳 `false` 時立即拒絕新進連線。 |
| `WithSingleSession(reason ...string)` | 停用 | 自動踢除已綁定相同 UID 的舊 Session（預設原因：`"duplicate login"`）。 |
| `WithWriteBacklog(size int)` | `16` | 每個 Session 的輸出傳送 channel 容量；小於等於 `0` 的值會被忽略。 |
| `WithWriteFlushInterval(d time.Duration)` | `0`（立即寫出） | 啟用個別 Session 的 TCP 寫入合併，每隔 `d`（或達 64 KiB 時）刷出一次。 |

### 攔截器、錯誤處理與可觀測性

| 選項 | 預設值 | 說明 |
| --- | --- | --- |
| `WithPipeline(p pipeline.Pipeline)` | `nil` | 掛載輸入與輸出訊息攔截管線。 |
| `WithMiddleware(mw ...pipeline.Middleware)` | 無 | 附加環繞式中介軟體，於每個本機元件處理函式外層執行。 |
| `WithErrorHandler(fn func(ctx context.Context, s *session.Session, route string, err error))` | 記錄錯誤 | 每當處理函式或 `Result.Then` 接續回呼回傳錯誤或發生 panic 時，於該處理函式的排程車道上呼叫。 |
| `WithMetrics(m cluster.Metrics)` | `nil` | 掛載生命週期與延遲計量回呼（`cluster.MetricsHooks`）。 |
| `WithHealthAddr(addr string)` | 停用 | 啟動提供 `/healthz`、`/readyz` 與 `/stats` 端點的 HTTP 診斷伺服器。 |

### 叢集與服務探索

| 選項 | 預設值 | 說明 |
| --- | --- | --- |
| `WithSeed()` | `false` | 啟用內建 Seed 控制面，負責成員註冊、心跳監控與拓撲廣播。 |
| `WithSeedAddr(addr string, retryInterval ...time.Duration)` | `""`（重試間隔 `3s`） | Edge 與 Domain 節點用來向其註冊的 Seed 節點位址。 |
| `WithLabel(label string)` | `""` | 顯示於叢集中繼資料與 `/stats` 的可讀節點標籤。 |
| `WithNodeID(nodeID uint64)` | 作業系統 PID | 供多 Edge 節點產生全域唯一 Session ID 使用的 Snowflake 節點 ID（會呼叫 `session.ResetNodeID`）。 |
| `WithRemoteServiceRoute(route cluster.RemoteServiceRoute)` | 隨機選取 | 用於有狀態分片的決定性自訂 Domain 節點選取函式。 |
| `WithRPCTimeout(d time.Duration)` | `10s` | 跨節點 gRPC 呼叫的 Context 逾時上限（`<= 0` 代表停用逾時）。 |
| `WithGRPCOptions(opts ...grpc.DialOption)` | 非加密憑證 | 僅影響向外連線，不保護 gRPC 伺服器。 |
| `WithClusterMTLS(caFile, certFile, keyFile string)` | 關閉 | 叢集 RPC 雙向驗證；傳入三個 PEM 檔。 [TLS 1.3](./transports_and_security.md) |
| `WithOnMemberRemoved(fn func(member cluster.Member))` | `nil` | 當對等節點註銷或心跳逾時時，於 Seed 節點觸發的回呼函式。 |
| `WithDiscovery(d cluster.Discovery)` | 內建 Seed | 接入外部服務探索實作（etcd、Consul、NATS、Kubernetes）。 |

### 哨兵錯誤與型別（`nano`）

| 符號 | 說明 |
| --- | --- |
| `nano.Logger` | `WithLogger` 接受的日誌介面（`Println`、`Fatal`、`Fatalf`）。 |
| `nano.Group` / `nano.NewGroup(name)` | 執行緒安全的 Session 群組（`Add`、`Leave`、`LeaveAll`、`Broadcast`、`Multicast`、`Member`、`Members`、`FindMember`、`Contains`、`Count`、`Close`）。 |
| `nano.ErrGroupClosed` | 對已關閉的 `Group` 進行操作或重複關閉時回傳。 |
| `nano.ErrMemberNotFound` | 請求的 Session 或 UID 不存在於 `Group` 中時回傳。 |
| `nano.ErrSessionDuplication` | 重複將已在 `Group` 中的 Session 加入時回傳。 |

## 元件註冊與選項（`component`）

使用 `component.NewRegistry()` 建立註冊表，並於呼叫 `reg.Register(comp, opts...)` 或 `nano.WithComponent(comp, opts...)` 時傳入以下選項：

| 符號 | 說明 |
| --- | --- |
| `component.Base` | `component.Component`（`Init`、`AfterInit`、`BeforeShutdown`、`Shutdown`）的空操作預設實作。 |
| `component.SessionCloser` | 選用介面（`OnSessionClosed(s *session.Session)`），在 Session 關閉時於元件自身的排程車道上呼叫。 |
| `component.NewRegistry() *Registry` | 建立有序元件註冊表，傳入 `nano.WithRegistry` 使用。 |
| `component.WithName(name string)` | 覆寫預設由結構型別名稱推導出的服務名稱。 |
| `component.WithNameFunc(fn func(string) string)` | 轉換公開處理函式的方法名稱（例如 `strings.ToLower`）。 |
| `component.WithDedicatedScheduler()` | 將元件綁定至其專屬的單一 goroutine `scheduler.Lane`。 |
| `component.WithKeyedScheduler(keyFn component.KeyFunc)` | 將元件綁定至依 `keyFn(s)` 分鍵的 `scheduler.KeyedQueue[string]`。 |
| `component.WithUIDScheduler()` | 嚴格依已綁定 UID 循序執行的捷徑（未綁定時退回至 Session ID）。 |
| `component.WithSessionScheduler()` | 嚴格依 Session ID 循序執行的捷徑。 |
| `component.WithConcurrent()` | 為無狀態 I/O 元件的每次處理函式呼叫配置獨立 goroutine 並行執行。 |
| `component.WithSchedulerResolver(fn component.SchedulerResolverFunc)` | 於分派時依 Session 動態解析 `scheduler.Scheduler`。 |

## 核心執行期 API

### `session` 與 `*session.Session`

| 符號 / 方法 | 說明 |
| --- | --- |
| `s.ID() int64` / `s.UID() int64` | 回傳 Snowflake Session ID 與綁定的應用程式使用者 ID。 |
| `s.Bind(uid int64) error` | 將正整數 UID 綁定至 Session（若 `uid < 1` 回傳 `session.ErrInvalidUID`），標記 Session 為髒，並觸發 `session.Lifetime.OnBound`（若已啟用 `WithSingleSession` 亦會踢除舊連線）。 |
| `s.Context() context.Context` | 回傳於 `Close()`、`Kick()` 或 `Lifetime.Close()` 執行時自動取消的 Context。 |
| `s.Respond(ctx context.Context, v any) error` | 使用 `ctx` 中攜帶的不可變請求 MID 回覆（重複回覆回傳 `session.ErrReplyAlreadySent`，於 Notify 呼叫回傳 `session.ErrNoRequestMID`）。 |
| `s.Push(route string, v any) error` | 主動向用戶端推播伺服器事件。 |
| `s.Call(ctx, route, req, resp) error` | 位置透明 RPC：本機目標分派至目標元件車道（同車道內聯執行避免自我死結），遠端目標透過 gRPC 轉送。 |
| `s.Notify(route string, v any) error` | 向本機或遠端服務發送射後不理的 Session 範疇通知，並回傳路由或傳輸錯誤。 |
| `s.Sync() error` / `s.SyncIfDirty() error` / `s.MarkClean()` | 將 Domain 節點上已綁定的 UID 與 Session 鍵值狀態同步回來源 Edge 節點；處理函式完成後叢集分派器會自動呼叫 `SyncIfDirty()`。 |
| `s.Kick(reason string) error` / `s.Close()` | 發送協定層級的 `packet.Kick` 並關閉連線，或靜默關閉；兩者皆會取消 `s.Context()`。 |
| `s.RemoteAddr() net.Addr` / `s.Router() *session.Router` | 用戶端真實的遠端網路位址，以及服務至 Domain 節點的黏性綁定表（`Bind`、`Find`、`Delete`、`DeleteAddress`、`Addresses`）。 |
| `s.Set` / `s.Has` / `s.Delete` / `s.Clear` / `s.State` / `s.Restore` | 執行緒安全的鍵值狀態存取（`Set` 與 `Delete` 會自動標記為髒）與具型別讀取器（`Int`、`Int8`..`Int64`、`Uint`、`Uint8`..`Uint64`、`Float32`、`Float64`、`String`、`Value`）。 |
| `session.FromContext(ctx)` / `MIDFromContext(ctx)` / `RouteFromContext(ctx)` | 從處理函式 `context.Context` 擷取 `*Session`、不可變請求 MID 與路由名稱。 |
| `session.Connections` / `session.ResetNodeID(id uint64)` | 即時連線數追蹤器與分散式 Snowflake ID 產生器（取代已移除的 `service` 套件）。 |
| `session.Lifetime` | 全域生命週期掛鉤（`OnClosed`、`OnBound`、`Close`）。 |

### `scheduler`

| 符號 | 說明 |
| --- | --- |
| `scheduler.Run()` / `scheduler.Close()` | 啟動（支援重啟）與停止 Nano 的全域主邏輯 goroutine 迴圈。 |
| `scheduler.Global()` / `scheduler.Concurrent()` | 回傳全域 `IdentifiedScheduler` 或無狀態每任務並行 `Scheduler`。 |
| `scheduler.Post(task)` / `scheduler.PostContext(ctx, task)` / `scheduler.QueueLen()` | 將閉包任務排入全域排程器迴圈，並查詢目前待處理的佇列深度。 |
| `scheduler.Every(interval, fn)` / `After(delay, fn)` / `Repeat(interval, count, fn)` / `ScheduleCondition(cond, fn)` | 在全域排程器上建立週期性、單次、固定次數或自訂條件計時器。 |
| `scheduler.NewLane() *Lane` | 專屬且具備 panic 保護的單一 goroutine 循序車道（`Schedule`、`After`、`Every`、`QueueLen`、`LaneID`、`Close`、`Closed`）。 |
| `scheduler.NewKeyedQueue[K]() *KeyedQueue[K]` | 泛型依鍵 FIFO 循序佇列（`Enqueue`、`Submit`、`After`、`Every`、`Lane`、`ActiveKeys`、`Close`），支援 panic 隔離與閒置車道自動回收。 |
| `scheduler.Async[T](ctx, fn) *Result[T]` | 於車道外啟動非同步工作並回傳具型別 Future，支援 `.Await(ctx)`、`.Then(fn)`、`scheduler.ThenMap`、`.Done()` 與 `scheduler.ReadyResult`。 |
| `scheduler.NewActor[K, S](factory) *Actor[K, S]` | 在循序車道上管理依鍵區分的實體狀態 `S`，提供 `scheduler.Do`、`Exec`、`Post`、`Delete`、`After`、`Every`、`Lane`、`ActiveKeys` 與 `Close`。 |
| `scheduler.FromContext(ctx)` / `WithScheduler(ctx, s)` / `LaneID(s)` / `LaneIDFromContext(ctx)` | 檢視或附加 Context 中的作用中 `Scheduler` 與車道識別碼。 |

### `codec`、`pipeline` 與 `nanotest`

| 套件 / 符號 | 說明 |
| --- | --- |
| `codec.Protobuf()` / `codec.JSON()` | 內建無狀態 `codec.Codec` 實作（預設為 `Protobuf()`），傳入 `nano.WithCodec` 使用。 |
| `pipeline.New()` / `pipeline.HandlerFunc` / `pipeline.Middleware` | 可組合的 `Inbound()`/`Outbound()` 通道與採用 `func(ctx context.Context, s *session.Session, msg *pipeline.Message) error` 的環繞式中介軟體。 |
| `nanotest.NewSession()` / `nanotest.NewNetworkEntity()` | 建立執行緒安全的記憶體內 `*session.Session` 與記錄用 `*nanotest.NetworkEntity`，供單元測試使用。 |
| `nanotest.NewRequestContext(s, mid, route, sched)` | 建構不可變請求 `context.Context`，供單元測試中直接呼叫元件處理函式。 |
