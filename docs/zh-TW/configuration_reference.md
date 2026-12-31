---
title: 設定參考
description: "所有 nano.Option、component.Option、session 方法與 scheduler 原語的完整 API 參考手冊。"
group: reference
order: 10
---

# 設定參考

本參考手冊完整彙整 `nano` 套件中的所有伺服器選項、`component` 套件中的元件註冊選項，以及 `session` 與 `scheduler` 的核心執行期 API。

## 伺服器選項（`nano.Option`）

於呼叫 `nano.Listen(addr, opts...)` 時傳入以下函式選項。

### 核心與序列化

| 選項 | 預設值 | 說明 |
| --- | --- | --- |
| `WithComponents(c *component.Components)` | 空 | 註冊此節點於本機提供的元件集合。 |
| `WithSerializer(s serialize.Serializer)` | `protobuf.NewSerializer()` | 設定處理函式參數、回應與推播使用的酬載序列化器（`serialize/protobuf` 或 `serialize/json`）。 |
| `WithDictionary(dict map[string]uint16)` | 停用 | 設定靜態路由壓縮字典；自動計算 16 字元 SHA-256 `dictVersion`。 |
| `WithTimerPrecision(d time.Duration)` | `1s` | 全域排程器計時器的滴答精度；若小於 `1ms` 將觸發 panic。 |
| `WithDebugMode()` | `false` | 啟用詳細的內部連線與訊息除錯日誌。 |
| `WithLogger(l log.Logger)` | 標準 `log` | 覆寫 Nano 內部使用的日誌記錄器。 |

### 傳輸層與 TLS

| 選項 | 預設值 | 說明 |
| --- | --- | --- |
| `WithClientAddr(addr string)` | 單機模式下為 `addr` | Gate 或單機節點面向用戶端的 TCP/WebSocket 監聽位址。 |
| `WithIsWebsocket(enable bool)` | `false` | 啟用 WebSocket 傳輸（`ws://` 或 `wss://`）取代純 TCP。 |
| `WithHybridTransport(enable bool)` | `false` | 啟用單一連線埠純 TCP + WebSocket 混合多工。 |
| `WithWSPath(path string)` | `""`（`"/"`） | 註冊給 WebSocket 升級請求使用的 HTTP 路徑（例如 `"/nano"`）。 |
| `WithCheckOriginFunc(fn func(*http.Request) bool)` | 全部允許 | 驗證新進 WebSocket 升級請求的 Origin 標頭。 |
| `WithTLSConfig(cert, key string)` | 明文 | 同時為原生 TCP TLS 與 WSS 監聽器啟用 TLS 1.2+。（保留 `WithTSLConfig` 作為向下相容別名。） |
| `WithTransport(t cluster.Transport)` | `cluster.TCPTransport` | 插入自訂 `net.Listener` 傳輸層（KCP、QUIC、Unix Socket）。 |

### 交握、連線治理與效能

| 選項 | 預設值 | 說明 |
| --- | --- | --- |
| `WithHeartbeatInterval(d time.Duration)` | `30s` | 用戶端心跳間隔（逾時為 `2 * d`）與叢集成員保活間隔（逾 `4 * d` 驅逐）。 |
| `WithHandshakeTimeout(d time.Duration)` | `0`（停用） | 針對新接受的連線強制套用讀取逾時，直到收到 `HandshakeAck`。 |
| `WithHandshakeValidator(fn)` | 無操作 | 在完成交握前驗證收到的交握 JSON 位元組。 |
| `WithHandshakeHandler(fn)` | `nil` | 驗證交握位元組，並可選擇性回傳自訂 `"user"` 物件或 `*cluster.HandshakeError`（`500`/`501`）。 |
| `WithMaxConnections(n int64)` | `0`（無上限） | 限制此節點可接受的最大同時用戶端連線數。 |
| `WithIPFilter(fn func(net.Addr) bool)` | `nil` | 當 `fn` 回傳 `false` 時立即拒絕新進連線。 |
| `WithSingleSession(reason ...string)` | 停用 | 自動踢除已綁定相同 UID 的舊 Session（預設原因：`"duplicate login"`）。 |
| `WithWriteBacklog(size int)` | `16` | 每個 Session 的輸出傳送 channel 容量；小於等於 `0` 的值會被忽略。 |
| `WithWriteFlushInterval(d time.Duration)` | `0`（立即寫出） | 啟用個別 Session 的 TCP 寫入合併，每隔 `d`（或達 64 KiB 時）刷出一次。 |

### 攔截器、錯誤處理與可觀測性

| 選項 | 預設值 | 說明 |
| --- | --- | --- |
| `WithPipeline(p pipeline.Pipeline)` | `nil` | 掛載輸入與輸出訊息攔截管線。 |
| `WithMiddleware(mw ...pipeline.Middleware)` | 無 | 附加環繞式中介軟體，於每個本機元件處理函式外層執行。 |
| `WithErrorHandler(fn)` | 記錄錯誤 | 每當處理函式回傳錯誤或發生 panic 時，於該處理函式的排程器 goroutine 上呼叫。 |
| `WithMetrics(m cluster.Metrics)` | `nil` | 掛載生命週期與延遲計量回呼（`cluster.MetricsHooks`）。 |
| `WithHealthAddr(addr string)` | 停用 | 啟動提供 `/healthz`、`/readyz` 與 `/stats` 端點的 HTTP 診斷伺服器。 |

### 叢集與服務探索

| 選項 | 預設值 | 說明 |
| --- | --- | --- |
| `WithMaster()` | `false` | 將目前節點設定為內建叢集 Master。 |
| `WithAdvertiseAddr(addr string, retry ...time.Duration)` | `""`（重試間隔 `3s`） | Gate 與 Backend 節點用來向其註冊的 Master 服務位址。 |
| `WithLabel(label string)` | `""` | 顯示於叢集中繼資料與 `/stats` 的可讀節點標籤。 |
| `WithNodeId(id uint64)` | 作業系統 PID | 供多 Gate 節點產生全域唯一 Session ID 使用的 Snowflake 節點 ID。 |
| `WithCustomerRemoteServiceRoute(fn)` | 隨機選取 | 用於有狀態分片的決定性自訂後端節點選取函式。 |
| `WithRPCTimeout(d time.Duration)` | `10s` | 跨節點 gRPC 呼叫的 Context 逾時上限（`<= 0` 代表停用逾時）。 |
| `WithGrpcOptions(opts ...grpc.DialOption)` | 非加密憑證 | 附加自訂的節點間 gRPC 連線選項（例如 mTLS）。 |
| `WithUnregisterCallback(fn)` | `nil` | 當對等節點註銷或心跳逾時時，於 Master 節點觸發的回呼函式。 |
| `WithDiscovery(d cluster.Discovery)` | 內建 Master | 接入外部服務探索後端（etcd、Consul、NATS、Kubernetes）。 |

## 元件選項（`component.Option`）

於呼叫 `components.Register(comp, opts...)` 時傳入以下選項：

| 選項 | 說明 |
| --- | --- |
| `component.WithName(name string)` | 覆寫預設由結構型別名稱推導出的服務名稱。 |
| `component.WithNameFunc(fn func(string) string)` | 轉換公開處理函式的方法名稱（例如 `strings.ToLower`）。 |
| `component.WithSchedulerName(key string)` | 將呼叫分派至儲存於 Session 中鍵名為 `key` 的 `scheduler.LocalScheduler`。 |

## 核心執行期 API

### `*session.Session`

| 方法 | 說明 |
| --- | --- |
| `ID() int64` / `UID() int64` | 回傳 Snowflake Session ID 與綁定的應用程式使用者 ID。 |
| `Bind(uid int64) error` | 將正整數 UID 綁定至 Session，並觸發 `session.Lifetime.OnBound`（若已啟用 `WithSingleSession` 亦會踢除舊連線）。 |
| `Response(v any) error` / `ResponseMID(mid uint64, v any) error` | 回覆目前請求或指定訊息 ID 的請求。 |
| `Push(route string, v any) error` | 主動向用戶端推播伺服器事件。 |
| `Call(ctx, route, req, resp) error` | 呼叫本機或遠端服務的同步 Session 範疇 RPC，並反序列化具型別回應。 |
| `RPC(route string, v any) error` | 向遠端服務發送射後不理的 Session 範疇通知，並回傳路由或傳輸錯誤。 |
| `Sync() error` | 將後端節點上已綁定的 UID 與 Session 鍵值狀態同步回來源 Gate 節點。 |
| `Kick(reason string) error` | 發送協定層級的 `packet.Kick` 通知並關閉用戶端連線。 |
| `Close()` | 直接關閉 Session，不發送 `Kick` 封包。 |
| `RemoteAddr() net.Addr` | 回傳用戶端真實的遠端網路位址（在後端節點上同樣保留）。 |
| `Router() *session.Router` | 存取服務至後端節點的黏性綁定表（`Bind`、`Find`、`Delete`、`DeleteAddress`、`Addresses`）。 |
| `Set` / `Remove` / `Clear` / `State` / `Restore` | 執行緒安全的具型別鍵值狀態存取（`Int`、`Int64`、`String`、`Bool`、`Float64`、`Value` 等）。 |

### `scheduler`

| 符號 | 說明 |
| --- | --- |
| `scheduler.PushTask(task)` | 將閉包任務排入 Nano 的單一主邏輯 goroutine。 |
| `scheduler.QueueLen() int` | 回傳全域排程器佇列目前待處理的任務深度。 |
| `scheduler.NewTimer(interval, fn)` / `NewAfterTimer(delay, fn)` | 建立在排程器 goroutine 上執行的週期性或單次計時器。 |
| `scheduler.LocalScheduler` | 供單一房間或單一實體並行執行使用的介面（`Schedule(Task)`）。 |
| `scheduler.NewKeyedQueue[K]()` | 泛型依鍵 FIFO 循序佇列，支援 `Enqueue`、`EnqueueContext`、panic 隔離與閒置通道自動回收。 |
