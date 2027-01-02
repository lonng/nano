---
title: 傳輸層與安全性
description: "設定 TCP、原生 TCP TLS 1.2+、WebSocket/WSS、單一連線埠混合多工、自訂 KCP/QUIC 傳輸層與連線治理機制。"
group: production
order: 20
---

# 傳輸層與安全性

Nano 將用戶端傳輸監聽器與二進位封包組幀及元件執行期完全解耦，讓你用同一套 Go 處理函式即可同時服務原生行動／桌面 TCP 用戶端、瀏覽器 WebSocket 用戶端以及自訂串流傳輸協定。

## 支援的用戶端傳輸模式

| 模式 | 設定方式 | 適用場景 |
| --- | --- | --- |
| **純 TCP**（預設） | 預設（不啟用 `WithWebSocket` / `WithHybridTransport`） | 原生行動裝置、桌面與 Unity/Unreal 遊戲用戶端。 |
| **原生 TCP + TLS 1.2+** | `nano.WithTLS(cert, key)` | 無須 Sidecar 代理即可強制啟用 TLS 1.2 以上版本的加密 TCP 連線。 |
| **WebSocket（WS / WSS）** | `nano.WithWebSocket()` + `nano.WithWSPath("/nano")`（WSS 另加 `nano.WithTLS`） | 瀏覽器、HTML5、Cocos Creator 與小遊戲用戶端。 |
| **單一連線埠混合 TCP + WS** | `nano.WithHybridTransport()` + `nano.WithWSPath("/nano")` | 在同一個監聽連線埠同時服務純 TCP 與 WebSocket 用戶端。 |
| **可插拔 `cluster.Transport`** | `nano.WithTransport(t)` | 自訂串流傳輸層，例如 KCP、QUIC 或 Unix Domain Socket。 |

### 單一連線埠混合 TCP + WebSocket

啟用 `nano.WithHybridTransport()` 後，Nano 會預覽每條新進連線的開頭位元組：

- 以 HTTP 升級請求（`GET `）開頭的連線，會自動導向至 `WithWSPath` 指定的 WebSocket 升級處理器。
- 其餘連線則直接交由純 TCP 封包解碼器處理。

```go
nano.Listen(":24590",
	nano.WithHybridTransport(),
	nano.WithWSPath("/nano"),
	nano.WithCheckOrigin(func(r *http.Request) bool {
		return r.Header.Get("Origin") == "https://game.example.com"
	}),
	nano.WithRegistry(registry),
)
```

### 原生 TCP TLS 與 WSS

傳入 `nano.WithTLS(certFile, keyFile)` 即可同時為純 TCP 監聽器與 WebSocket（`wss://`）監聽器啟用 TLS 1.2+：

```go
nano.Listen(":3251",
	nano.WithTLS("/etc/certs/server.crt", "/etc/certs/server.key"),
	nano.WithRegistry(registry),
)
```

### 可插拔自訂傳輸層（KCP / QUIC / Unix Socket）

實作 `cluster.Transport` 介面（或使用 `cluster.TransportFunc` 包裝函式），即可注入任何相容 `net.Listener` 的傳輸層：

```go
nano.Listen(":3250",
	nano.WithTransport(cluster.TransportFunc(func(addr string) (net.Listener, error) {
		return kcp.ListenWithOptions(addr, nil, 10, 3)
	})),
	nano.WithRegistry(registry),
)
```

目前使用 KCP 和 QUIC 需自行提供介接程式。[官方支援方案](https://github.com/nano-ecosystem/nano/issues/280) 仍在規劃中，並非內建傳輸。

## 連線治理與濫用防護

對外公開的 Edge 與 Unified 節點應啟用 Nano 內建的傳輸防護機制：

```go
nano.Listen(":3250",
	nano.WithMaxConnections(20000),
	nano.WithHandshakeTimeout(5*time.Second),
	nano.WithHeartbeatInterval(15*time.Second),
	nano.WithIPFilter(func(addr net.Addr) bool {
		return !blocklist.Contains(addr)
	}),
	nano.WithSingleSession("duplicate login"),
	nano.WithWriteBacklog(128),
	nano.WithWriteFlushInterval(10*time.Millisecond),
	nano.WithRegistry(registry),
)
```

### 防護行為摘要

- **`WithMaxConnections(n)`**：透過 `session.Connections` 追蹤即時連線數。超過 `n` 的連線會在配置 Session 前立即關閉，並在斷線時精確遞減計數。
- **`WithHandshakeTimeout(d)`**：針對剛接受的新連線套用讀取逾時，直到收到 `HandshakeAck` 為止，有效防禦 Slowloris 與閒置連線資源耗盡攻擊。
- **`WithIPFilter(fn)`**：於 `Accept()` 後立即執行；回傳 `false` 時會在遞增連線計量或配置 Session 前直接關閉 socket。
- **`nano.WithTrustedWebSocketProxies(netip.MustParsePrefix("192.0.2.10/32"))`**: 適用於 WS、WSS 和混合連接埠的 WebSocket。只列出會附加實際對端 IP 或覆寫不可信標頭的代理。僅當直接連線的代理受信任時才讀取 `X-Forwarded-For`，從右向左最多檢查 32 跳。`WithIPFilter` 和 `Session.RemoteAddr()` 會取得首個不受信任的 IP，連接埠為 0。預設、遇到無效位址或找不到用戶端時使用直連位址。純 TCP 不讀取標頭。
- **封包訊框驗證**：若收到無效封包型別（`< 0x01` 或 `> 0x05`）或宣告長度超過 `framing.MaxPacketSize`（64 KiB，`internal/framing`）的封包，將立即中斷違規用戶端的連線。
- **`WithWriteBacklog(n)`**：限制每個 Session 的輸出傳送佇列容量（預設 `16`）。當慢速用戶端無法及時讀取時會快速失敗並回傳 `cluster.ErrSendBufferFull`，避免記憶體無止盡膨脹。
- **`WithWriteFlushInterval(d)`**：啟用個別 Session 的 TCP 寫入合併，每隔 `d`（或緩衝資料達 64 KiB 時立即）刷出一次，在高頻廣播扇出場景下顯著減少系統呼叫開銷。

## 交握驗證與版本強制檢查

透過 `nano.WithHandshakeHandler` 可檢查用戶端的交握 JSON、強制執行最低用戶端版本要求，並在 `"user"` 欄位回傳伺服器中繼資料：

```go
nano.WithHandshakeHandler(func(s *session.Session, raw []byte) (any, error) {
	var req struct {
		Sys struct {
			Version string `json:"version"`
		} `json:"sys"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, err // 送出類 HTTP 狀態碼 500
	}
	if req.Sys.Version < "1.2.0" {
		return nil, &cluster.HandshakeError{
			Code:    cluster.HandshakeCodeOldClient, // 送出狀態碼 501
			Message: "please update your client to 1.2.0+",
		}
	}
	return map[string]any{"serverVersion": "0.12.0"}, nil
})
```

## 單一連線工作階段強制執行與伺服器主動踢除

- **自動重複登入踢除**：啟用 `nano.WithSingleSession("duplicate login")` 後，若某個 UID 在該節點上已處於線上狀態，再次綁定同一 UID 時會自動以協定層級的 `packet.Kick` 封包（`{"reason":"duplicate login"}`）踢除舊連線。
- **手動踢除**：可對特定 Session 呼叫 `s.Kick("maintenance")`，或在 Edge／Unified 節點上使用 `node.SessionsByUID(uid)` 與 `node.KickByUID(uid, "account suspended")`。
- 節點間 gRPC 預設為明文。請在**所有** Seed、Edge、Domain 啟用 `WithClusterMTLS`，以雙向 TLS 1.3 保護服務探索回傳的節點、反向推播與跨節點呼叫。`WithTLS` 只保護用戶端入口。叢集 mTLS 不可與 `WithGRPCOptions` 混用。

### gRPC mTLS (v0.13+)

使用叢集專用 CA。每個節點分別設定私鑰與 PEM 憑證鏈（葉憑證在前，支援用戶端與伺服器驗證）。公告位址使用本機具體的 `host:port`，憑證 SAN 必須符合 DNS 名稱或 IP。註冊時只驗證主機，不區分角色與連接埠；正式環境請使用不同的 DNS 身分，不要以萬用監聽位址作為身分。服務探索後端與 HTTP 診斷端點需另行保護。

```go
nano.Listen("seed-1.internal:24560",
    nano.WithSeed(),
    nano.WithClusterMTLS("/run/nano/ca.pem", "/run/nano/node.pem", "/run/nano/node.key"),
)
```

確認 `/stats` 顯示 `clusterMTLS: true`，並驗證實際請求和推播。明文節點與 mTLS 節點無法混用。遷移時另建加密叢集，驗證後排空舊叢集再切換流量；復原時切回舊叢集。輪替時先部署新舊根憑證，再更換節點憑證，最後移除舊根。每個階段皆須重新啟動節點以重新載入憑證並連線。
