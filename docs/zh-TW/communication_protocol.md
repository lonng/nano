---
title: 通訊協定
description: "Nano 雙層二進位網路協定完整規格：封包組幀、交握協商、dictVersion、心跳偵測、Kick 與訊息編碼。"
group: protocol
order: 10
---

# 通訊協定

Nano 實作了一套精簡的雙層二進位傳輸協定，並與現有 Pomelo 系列用戶端完全相容：

1. **封包層（Packet layer）**：在串流導向的傳輸層（TCP、TCP+TLS、WebSocket、WSS 或自訂 `cluster.Transport`）上切分獨立封包，負責交握協商、心跳保活與伺服器主動斷線。
2. **訊息層（Message layer）**：負責編碼訊息型別、請求／回應關聯 ID、選用的字典壓縮路由代碼，以及經編解碼器編碼的應用程式酬載（透過 `codec.Protobuf()` 使用 Protocol Buffers 或透過 `codec.JSON()` 使用 JSON）。

![Nano 協定分層](../images/data-trans.svg)

## 封包層

封包分為兩大類：**控制封包**（`Handshake`、`HandshakeAck`、`Heartbeat`、`Kick`）與**資料封包**（`Data`），其中資料封包用來承載訊息層編碼後的訊框。

### 封包格式

每個封包皆由固定的 4 位元組標頭起頭，後接可變長度的酬載主體：

![封包格式](../images/packet-format.svg)

| 欄位 | 大小 | 編碼與限制 |
| --- | --- | --- |
| `type` | 1 位元組 | 無號封包型別（`0x01`–`0x05`）。若超出此範圍，解碼器將回傳 `packet.ErrWrongPacketType` 並關閉連線。 |
| `length` | 3 位元組 | 無號 24 位元大端序酬載長度（單位：位元組，`0 <= length <= 65536`）。若超過 `framing.MaxPacketSize`（64 KiB，`internal/framing`），將以 `framing.ErrPacketSizeExceeded` 關閉連線。 |
| `body` | `length` 位元組 | 二進位酬載（當 `length == 0` 時為空）。 |

封包型別一覽：

| 代碼 | 名稱 | 主體 | 說明 |
| --- | --- | --- | --- |
| `0x01` | **Handshake** | UTF-8 JSON | 用戶端交握請求與伺服器交握回應（接受或拒絕）。 |
| `0x02` | **HandshakeAck** | 空（`len = 0`） | 用戶端確認封包，使 Session 切換至正常工作狀態。 |
| `0x03` | **Heartbeat** | 空（`len = 0`） | 週期性保活 ping/pong 探測封包。 |
| `0x04` | **Data** | 編碼後的 Message | 由訊息層組幀的應用程式訊息。 |
| `0x05` | **Kick** | 選用 UTF-8 JSON | 伺服器關閉連線前發送的主動斷線通知。 |

### 交握協商

建立傳輸層連線後，用戶端與伺服器會立即透過 `Handshake`（`0x01`）封包交換 JSON 中繼資料。若伺服器已設定 `nano.WithHandshakeTimeout`，在收到 `HandshakeAck` 之前都會強制套用讀取逾時。

![交握流程](../images/handshake.svg)

#### 用戶端交握請求

```json
{
  "sys": {
    "version": "1.2.0",
    "type": "go-client",
    "dictVersion": "9a4f3c1e7b2048d1"
  },
  "user": {
    "token": "eyJhbGciOi..."
  }
}
```

- `sys.version`：用戶端 SDK 或應用程式版本字串。
- `sys.type`：用戶端平台或 SDK 識別名稱（例如 `js-websocket`、`ios`、`android`、`go-client`）。
- `sys.dictVersion`：選用的 16 字元十六進位摘要，快取自先前的交握結果。當此值與伺服器目前的字典版本一致時，伺服器將於回應中省略 `sys.dict`。
- `user`：選用的應用程式自訂中繼資料，可由 `nano.WithHandshakeValidator` 或 `nano.WithHandshakeHandler` 進行檢查。

#### 伺服器交握回應（成功 — `200`）

```json
{
  "code": 200,
  "sys": {
    "heartbeat": 30,
    "servertime": 1700000000,
    "dictVersion": "9a4f3c1e7b2048d1",
    "dict": {
      "room.join": 1,
      "room.message": 2,
      "onMessage": 3
    }
  },
  "user": {
    "region": "ap-east-1"
  }
}
```

- `code`：成功時為 `200`（`cluster.HandshakeCodeOK`）。
- `sys.heartbeat`：協商後的心跳間隔秒數（由 `nano.WithHeartbeatInterval` 推導出的 float64 值）。
- `sys.servertime`：伺服器目前的 UTC Unix 時間戳記（秒）。
- `sys.dictVersion`：當設定了 `nano.WithDictionary` 時出現，為排序後的 `route=code;` 組合經 SHA-256 雜湊後的前 16 個十六進位字元。
- `sys.dict`：當伺服器設定了路由字典**且**用戶端未提供相符的 `sys.dictVersion` 時出現。
- `user`：當 `nano.WithHandshakeHandler` 回傳非 nil 值時出現。

#### 伺服器交握回應（拒絕 — `500` / `501`）

當 `WithHandshakeValidator` 或 `WithHandshakeHandler` 回傳錯誤時，Nano 會在關閉 socket 前寫回拒絕用的 `Handshake` 封包：

```json
{
  "code": 501,
  "message": "client version too old"
}
```

- 回傳 `*cluster.HandshakeError{Code: cluster.HandshakeCodeOldClient, Message: "..."}` 時，會送出狀態碼 `501`（`HandshakeCodeOldClient`）與自訂訊息。
- 回傳其他任何非 nil 錯誤時，會送出狀態碼 `500`（`cluster.HandshakeCodeError`）。

#### 完成交握

用戶端收到 `200` 回應後，須送出一個空的 `HandshakeAck`（`0x02`）封包。在收到 `HandshakeAck` 之前發送的任何 `Data`（`0x04`）封包都會被拒絕並導致連線關閉。

### 心跳偵測

`Heartbeat`（`0x03`）封包的主體為空（`length = 0`）。

![心跳流程](../images/heartbeat.svg)

- 伺服器每隔一個 `Heartbeat` 間隔（`nano.WithHeartbeatInterval`，預設 `30s`）發送一次 `Heartbeat` 封包。
- 用戶端須回覆 `Heartbeat`（任何收到的有效封包皆會同時更新 Session 的 `lastAt` 時間戳記）。
- 若超過 `2 * Heartbeat` 未收到任何封包，伺服器會關閉連線並觸發 `component.SessionCloser`（於各元件自身的排程車道上）與 `session.Lifetime.OnClosed`。

### Kick 封包

呼叫 `s.Kick(reason)`（或因重複綁定 UID 觸發 `nano.WithSingleSession`）時，Nano 會在關閉連線前盡力寫入一個 `Kick`（`0x05`）封包。

- 當 `reason` 非空字串時，封包主體為 UTF-8 JSON：

```json
{"reason":"duplicate login"}
```

- 當 `reason` 為空字串時，封包主體長度為 `length = 0`。
- 在叢集模式下，從 Domain 節點呼叫 `s.Kick(reason)` 會將帶有 `Kick: true` 與 `Reason` 的 `CloseSession` RPC 轉送至來源 Edge 節點，由 Edge 節點將 `Kick` 封包投遞給用戶端。

## 訊息層

每個 `Data`（`0x04`）封包承載一則訊息，由可變長度的訊息標頭加上序列化後的應用程式酬載組成。

![訊息標頭](../images/message-header.svg)

標頭欄位說明：

- **Flag**（1 位元組，必填）：編碼訊息型別與路由壓縮旗標位元。
- **Message ID**（0–10 位元組，選填）：僅出現於 `Request` 與 `Response`；以小端序 base-128 varint 編碼的無號 64 位元整數（每位元組包含 7 個資料位元，最高位元 `1` 表示後續仍有位元組）。
- **Route**（選填）：出現於 `Request`、`Notify` 與 `Push`；`Response` 省略此欄位。

### Flag 位元組

![Flag 欄位](../images/message-flag.svg)

- **位元 7–4**（4 位元）：保留位元（`0000`）。
- **位元 3–1**（3 位元）：訊息型別（`0x00`–`0x03`）。
- **位元 0**（1 位元）：路由壓縮旗標（`1` = 2 位元組大端序字典代碼，`0` = 帶長度前綴的 UTF-8 路由字串）。

### 訊息型別

![訊息型別](../images/message-type.svg)

| 型別 | 位元 3–1 | 網路標頭欄位 |
| --- | --- | --- |
| `Request`（`0x00`） | `000` | `<flag>` `<message id>` `<route>` |
| `Notify`（`0x01`） | `001` | `<flag>` `<route>` |
| `Response`（`0x02`） | `010` | `<flag>` `<message id>` |
| `Push`（`0x03`） | `011` | `<flag>` `<route>` |

### 路由編碼

![路由壓縮](../images/route-compre.svg)

- **壓縮格式（`bit 0 == 1`）**：透過交握字典解析的 2 位元組大端序無號整數（`uint16`）。
- **未壓縮格式（`bit 0 == 0`）**：1 位元組無號長度前綴（`uint8`，最長 255 位元組），後接 UTF-8 路由位元組。
