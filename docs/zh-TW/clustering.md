---
title: 分散式叢集
description: "運用 gRPC 路由、Session.Call、Session.Sync、自訂分片與可插拔服務探索，跨 Coordinator、Gate 與 Backend 節點水平擴展 Nano。"
group: production
order: 10
---

# 分散式叢集

Nano 無須改寫元件處理函式，即可從單機伺服器平滑擴展至多節點分散式叢集。用戶端連線終止於 **Gate** 節點，遊戲玩法與領域服務則執行在可水平擴展的 **Backend** 節點上，彼此透過 gRPC 互連。

![Nano 架構圖](../../media/architecture.svg)

## 節點角色

| 角色 | 設定方式 | 職責 |
| --- | --- | --- |
| **Coordinator** | `nano.WithCoordinator()` | 維護叢集成員清單、廣播 `NewMember` / `DelMember` 異動、監控對等節點心跳（逾 `4 * Heartbeat` 驅逐），並於 Coordinator 重啟後自動重新註冊既有節點。 |
| **Gate** | `nano.WithAdvertiseAddr(coordinator)` + `nano.WithClientAddr(addr)` | 終止 TCP、TLS、WebSocket 或 Hybrid 用戶端連線、處理交握與心跳、分配 Snowflake Session ID，並透過 gRPC 將遠端路由轉送至後端節點。 |
| **Backend** | `nano.WithAdvertiseAddr(coordinator)`（不設定 `ClientAddr`） | 託管有狀態或無狀態的領域元件（`Room`、`Match`、`Inventory`、`Chat`），並透過來源 Gate 節點透明回覆或推播給用戶端。 |

> [!IMPORTANT]
> 執行多個 Gate 節點時，請務必透過 `nano.WithNodeID(id)` 為每個 Gate 指定唯一的 Snowflake 節點 ID，以確保整個叢集內的 Session ID 全域唯一。

## 最小叢集設定

> [!TIP]
> 你可以使用 [`nano init --template cluster`](./cli.md) 快速建立包含 `nano.yaml` 與 Docker Compose 的完整 Coordinator + Gate + Room 叢集專案，並以 `nano dev` 在本機一鍵啟動所有節點。

```go
// 1. Coordinator 節點
nano.Listen("coordinator:34567",
	nano.WithCoordinator(),
	nano.WithLabel("coordinator"),
	nano.WithHealthAddr(":18080"),
)

// 2. Backend 節點（託管 "room" 元件）
nano.Listen("room-1:34580",
	nano.WithAdvertiseAddr("coordinator:34567", 500*time.Millisecond),
	nano.WithLabel("room-1"),
	nano.WithComponents(roomComponents),
	nano.WithHealthAddr(":18082"),
)

// 3. Gate 節點（於 :24590 終止用戶端連線）
nano.Listen("gate-1:34570",
	nano.WithAdvertiseAddr("coordinator:34567", 500*time.Millisecond),
	nano.WithClientAddr(":24590"),
	nano.WithHybridTransport(true),
	nano.WithNodeID(11),
	nano.WithLabel("gate-1"),
	nano.WithComponents(gateComponents),
	nano.WithHealthAddr(":18081"),
)
```

## 真實 Session 鏡像與 `Session.Sync()`

當 Gate 將用戶端請求或通知轉送至 Backend 節點時，Nano 會在後端的 `*session.Session` 上忠實鏡像用戶端資訊：

- `s.ID()` 與 Gate 分配的 Snowflake Session ID 一致。
- `s.UID()` 反映已綁定的使用者 ID。
- `s.RemoteAddr()` 回報真實的用戶端網路位址（而非 `0.0.0.0:0`）。

若 Backend 節點綁定了 UID（`s.Bind(uid)`）或更新了必須持久寫回來源 Gate 節點的 Session 鍵值狀態（`s.Set("tier", "vip")`），請呼叫 **`s.Sync()`**：

```go
func (r *Room) Join(s *session.Session, req *JoinReq) error {
	if err := s.Bind(req.UID); err != nil {
		return err
	}
	s.Set("room", req.Room)
	if err := s.Sync(); err != nil {
		return err
	}
	return s.Response(&JoinResp{UID: s.UID()})
}
```

## Session 範疇跨服務 RPC：`Session.Call` 與 `Session.RPC`

Nano 中所有跨節點呼叫皆錨定於 `*session.Session`，以保留使用者歸屬、路由親和性與生命週期清理語意：

### 同步請求回應（`s.Call`）

當你需要從另一個服務取得具型別回應或結構化遠端錯誤時（Gate -> Backend 或 Backend -> Backend），使用 `s.Call(ctx, route, req, &resp)`：

```go
var resp ComputeResp
err := s.Call(ctx, "room.Compute", &ComputeReq{Text: "ping"}, &resp)
if err != nil {
	return err // 完整傳遞路由錯誤、RPC 逾時與遠端處理函式錯誤
}
```

### 射後不理通知（`s.RPC`）

若為不需回傳酬載的非同步通知，請使用 `s.RPC(route, payload)`。路由與傳輸錯誤會直接回傳給呼叫端：

```go
if err := s.RPC("audit.RecordLogin", &LoginEvent{UID: s.UID()}); err != nil {
	log.Printf("audit RPC failed: %v", err)
}
```

所有跨節點 gRPC 呼叫皆遵守 `nano.WithRPCTimeout` 所設定的逾時上限（預設 `10s`）。

## 黏性路由與自訂分片

一旦某個 Session 與特定服務名稱的某個後端實例建立通訊，Nano 會將該綁定關係記錄在 `s.Router()` 中，確保後續請求持續黏著於同一個有狀態實例。

若要實作決定性分片（例如依 `s.UID()` 或對戰 ID 雜湊分配至多個 `room` 分片），請註冊 `nano.WithRemoteServiceRoute`：

```go
nano.WithRemoteServiceRoute(func(
	service string,
	s *session.Session,
	members []*clusterpb.MemberInfo,
) *clusterpb.MemberInfo {
	if len(members) == 0 {
		return nil
	}
	sorted := append([]*clusterpb.MemberInfo(nil), members...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].ServiceAddr < sorted[j].ServiceAddr
	})
	key := s.UID()
	if key <= 0 {
		key = s.ID()
	}
	return sorted[key%int64(len(sorted))]
})
```

若要將作用中的 Session 遷移至新的分片（例如切換房間），可呼叫 `s.Router().Delete("room")` 移除既有的黏性紀錄。

## 跨閘道批次扇出推播

當後端元件呼叫 `group.Broadcast(route, v)` 或 `group.Multicast(route, v, filter)` 時：

1. Nano 僅將 `v` 序列化一次。
2. 所有 Session 會依其來源 `gateAddr` 分組（`session.BatchPusher`）。
3. Nano 對**每個 Gate 節點僅發送一次 `HandleBatchPush` gRPC 呼叫**，而非每位玩家發送一次 RPC，在大型房間或世界廣播場景中可大幅降低節點間流量。

## 故障復原與優雅清理

- **Backend 崩潰容錯移轉**：當後端節點超過 `4 * Heartbeat` 未發送心跳時，Coordinator 會將其驅逐並向所有節點廣播 `DelMember`。所有 Gate 會自動清除 `s.Router()` 中指向該失效位址的陳舊黏性綁定，讓線上用戶端 Session 能透明重新路由至存活的後端節點。
- **Coordinator 重啟自我修復**：既有的 Gate 與 Backend 節點會持續發送週期性心跳，並在 Coordinator 重啟後自動重新註冊，過程中不會中斷任何作用中的用戶端連線。
- **連鎖 `SessionClosed` 通知**：當用戶端斷線——或 Gate 收到 `SIGTERM` 執行 `Node.Shutdown()` 時——Nano 只會向該 Session 實際存取過的後端節點投遞 `SessionClosed`，而後端節點亦會向 `s.Router()` 中的下游節點連鎖傳遞 `SessionClosed`，確保跨多跳呼叫鏈絕不洩漏任何 Session。

## 可插拔服務探索（`cluster.Discovery`）

若要以 etcd、Consul、NATS 或 Kubernetes Endpoints 等外部註冊中心取代 Nano 內建的 Coordinator 節點，只需實作 `cluster.Discovery` 介面並傳入 `nano.WithDiscovery(d)`：

```go
type Discovery interface {
	Register(ctx context.Context, self *clusterpb.MemberInfo) ([]*clusterpb.MemberInfo, error)
	Unregister(ctx context.Context, serviceAddr string) error
	Watch(onAdd func(*clusterpb.MemberInfo), onRemove func(serviceAddr string))
	Close() error
}
```

設定 `WithDiscovery` 後，節點將直接向你的服務探索實作進行註冊，並動態回應 `onAdd` 與 `onRemove` 事件，同時享有自動清除失效黏性路由的能力。

官方與社群維護的第三方服務探索外掛（etcd、Consul、NATS、Kubernetes）集中維護於 [Nano Ecosystem](https://github.com/nano-ecosystem) 組織，讓核心 `nano-ecosystem/nano` 保持無外部註冊中心相依。
