---
title: 路由壓縮
description: "透過 2 位元組路由字典代碼與 SHA-256 dictVersion 重連快取，大幅降低網路傳輸開銷。"
group: protocol
order: 20
---

# 路由壓縮

## 設計動機

每一則可路由的 Nano 訊息（`Request`、`Notify` 與 `Push`）都必須包含路由名稱，例如 `room.broadcast` 或 `onPlayerState`。在酬載精簡且高頻率通訊的即時多人與行動裝置遊戲中，每次封包重複傳送完整 UTF-8 路由字串會浪費大量頻寬。

路由壓縮讓你在 Go 程式碼中保留語意清楚的路由名稱，同時在網路傳輸時每條壓縮路由僅佔用 **2 個位元組**。

![路由壓縮](../images/route-compre.svg)

## 運作原理

1. 伺服器啟動時，透過 `nano.WithDictionary` 註冊靜態的 `map[string]uint16`，將路由名稱對應至數字代碼。
2. Nano 會將排序後的 `route=code;` 組合進行雜湊，決定性地計算出 16 字元的 SHA-256 十六進位摘要（`dictVersion`）。
3. 用戶端首次交握時，伺服器會在 `200` 交握回應中同時回傳 `sys.dictVersion` 與 `sys.dict`。
4. 針對字典中的任何路由，用戶端與伺服器都會將訊息 Flag 位元組的位元 0 設為 `1`，並以 2 位元組大端序 `uint16` 代碼取代帶長度前綴的 UTF-8 字串。
5. 未收錄於字典的路由仍會以未壓縮格式（`bit 0 == 0`）透明運作，不影響相容性。

## 透過 `dictVersion` 實現重連快取

行動裝置與不穩定無線網路環境下的用戶端經常斷線重連。為避免每次重連都重新傳送龐大的路由字典：

1. 用戶端在首次交握完成後，將 `(dictVersion, dict)` 持久化快取於本機。
2. 後續重連交握時，用戶端在交握請求中附上 `sys.dictVersion`：

```json
{
  "sys": {
    "version": "1.2.0",
    "dictVersion": "9a4f3c1e7b2048d1"
  }
}
```

3. 若用戶端的 `sys.dictVersion` 與伺服器目前摘要相符，Nano 仍會回傳 `sys.dictVersion` 供確認，並**從回應酬載中省略 `sys.dict`**。
4. 每當伺服器部署新版字典時，`dictVersion` 會自動變更，用戶端便會在下一次交握時自動收到最新的 `sys.dict`。

## 伺服器設定

```go
dict := map[string]uint16{
	"edge.Login":     1,
	"room.Join":      2,
	"room.Broadcast": 3,
	"onMembers":      4,
	"onRoomMsg":      5,
}

nano.Listen(":3250",
	nano.WithDictionary(dict),
	nano.WithRegistry(registry),
)
```

## 最佳實踐

- **於啟動時一次設定完成**：`nano.WithDictionary` 會在開始服務流量前填入 Nano 的套件層級路由表。呼叫 `nano.Listen` 後切勿再修改該 map。
- **維持代碼唯一且穩定**：每個路由字串應對應唯一的 `uint16` 代碼（`1..65535`）。進行滾動式更新時，請為新增路由配置未使用的 ID，避免重新編號既有路由。
- **搭配 Protocol Buffers 與寫入合併**：將 `WithDictionary` 結合 Nano 預設的 Protocol Buffers 編解碼器（`codec.Protobuf()`）與 `nano.WithWriteFlushInterval`，可在高頻狀態同步場景下發揮最佳吞吐效能。
