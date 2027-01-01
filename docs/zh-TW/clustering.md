---
title: 分散式叢集
description: "以 Unified Node 架構跨 Unified、Seed、Edge 與 Domain 節點水平擴展 Nano，掌握 gRPC 路由、Session.Call、Session.Sync、自訂分片與可插拔服務探索。"
group: production
order: 10
---

# 分散式叢集與 Unified Node 架構

Nano 實作了 **Unified Node 架構**：每個行程執行同一套 `cluster.Node` 執行期，而你的業務邏輯只需以標準 `component.Component` 型別撰寫一次。你可以先在零 RPC 開銷的單一 **Unified** 行程內執行所有角色，再於需要時無須改寫任何處理函式，即可透過 gRPC 水平拆分為 **Seed**、**Edge** 與 **Domain** 節點。

![Nano Unified Node 架構圖](../../media/architecture.svg)

## 節點角色

| 角色 | 設定方式 | 職責 |
| --- | --- | --- |
| **Unified** | `nano.Listen(addr, nano.WithComponents(...))`（或搭配 `nano.WithSeed()` + `nano.WithClientAddr(...)` 以支援彈性擴展） | 在單一行程中同時提供用戶端接入與所有領域元件。預設模式下不啟動 gRPC 伺服器，所有呼叫直接於本機分派，零序列化開銷。 |
| **Seed** | `nano.WithSeed()` | 內建叢集控制面：維護叢集成員清單、廣播 `NewMember` / `DelMember` 異動、監控對等節點心跳（逾 `4 * Heartbeat` 驅逐），並於 Seed 重啟後自動重新註冊既有節點。不承載業務流量，且可完全由 `nano.WithDiscovery` 取代。 |
| **Edge** | `nano.WithSeedAddr(seed)`（或 `nano.WithDiscovery`）+ `nano.WithClientAddr(addr)` | 面向用戶端的有狀態傳輸接入層，負責終止 TCP、TLS、WebSocket、WSS、Hybrid 或自訂 `cluster.Transport` 連線；處理交握與心跳、分配 Snowflake Session ID、透過 gRPC 轉送遠端路由，並扇出 `HandleBatchPush` 批次廣播。 |
| **Domain** | `nano.WithSeedAddr(seed)`（或 `nano.WithDiscovery`）+ `nano.WithComponents(...)`（不設定 `ClientAddr`） | 叢集內部節點，託管有狀態或無狀態的領域元件（`Room`、`Match`、`Inventory`、`Chat`），並透過來源 Edge 節點透明回覆、推播與協同運作。 |

> [!IMPORTANT]
> 執行多個 Edge 節點時，請務必透過 `nano.WithNodeID(id)` 為每個 Edge 指定唯一的 Snowflake 節點 ID，以確保整個叢集內的 Session ID 全域唯一。

## 支援的部署拓撲

1. **Unified（單一行程全端部署）**：單一行程同時處理用戶端連線與所有領域元件，零 gRPC 開銷。非常適合本機開發、獨立遊戲，或以單一行程分區的伺服器架構。
2. **Elastic Unified（單一行程起步，隨時彈性擴展）**：在同一個行程中結合 `nano.WithSeed()` + `nano.WithClientAddr(addr)` + `nano.WithComponents(...)`。初期作為單一執行檔運作，待流量成長後即可將額外的 `Edge` 或 `Domain` 節點指向其 `ServiceAddr` 無縫加入叢集。
3. **Seed Cluster（零外部相依三層叢集）**：獨立的 `Seed` 控制面 + 水平擴展的 `Edge` 接入層 + 水平分片的 `Domain` 節點，彼此透過 gRPC 網格直接通訊。
4. **Discovery Mesh（雲原生／無 Seed 叢集）**：完全省略內建 `Seed` 節點，並在所有 `Edge` 與 `Domain` 節點上設定 `nano.WithDiscovery(d)`（etcd、Consul、NATS 或 Kubernetes Endpoints）。

## 最小叢集設定

> [!TIP]
> 你可以使用 [`nano init --template cluster`](./cli.md) 快速建立包含 `nano.yaml` 與 Docker Compose 的完整 Seed + Edge + Room 叢集專案，並以 `nano dev` 在本機一鍵啟動所有節點。

```go
// 1. Seed 節點
nano.Listen("seed:24560",
	nano.WithSeed(),
	nano.WithLabel("seed"),
	nano.WithHealthAddr(":28080"),
)

// 2. Domain 節點（託管 "room" 元件）
nano.Listen("room-1:24562",
	nano.WithSeedAddr("seed:24560", 500*time.Millisecond),
	nano.WithLabel("room-1"),
	nano.WithComponents(roomComponents),
	nano.WithHealthAddr(":28082"),
)

// 3. Edge 節點（於 :24590 終止用戶端連線）
nano.Listen("edge-1:24561",
	nano.WithSeedAddr("seed:24560", 500*time.Millisecond),
	nano.WithClientAddr(":24590"),
	nano.WithHybridTransport(true),
	nano.WithNodeID(1),
	nano.WithLabel("edge-1"),
	nano.WithComponents(edgeComponents),
	nano.WithHealthAddr(":28081"),
)
```

## 真實 Session 鏡像與 `Session.Sync()`

當 Edge 節點將用戶端請求或通知轉送至 Domain 節點時，Nano 會在 Domain 端的 `*session.Session` 上忠實鏡像用戶端資訊：

- `s.ID()` 與 Edge 節點分配的 Snowflake Session ID 一致。
- `s.UID()` 反映已綁定的使用者 ID。
- `s.RemoteAddr()` 回報真實的用戶端網路位址（而非 `0.0.0.0:0`）。

若 Domain 節點綁定了 UID（`s.Bind(uid)`）或更新了必須持久寫回來源 Edge 節點的 Session 鍵值狀態（`s.Set("tier", "vip")`），請呼叫 **`s.Sync()`**：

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

當你需要從另一個服務取得具型別回應或結構化遠端錯誤時（Edge -> Domain 或 Domain -> Domain），使用 `s.Call(ctx, route, req, &resp)`：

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

一旦某個 Session 與特定服務名稱的某個 Domain 實例建立通訊，Nano 會將該綁定關係記錄在 `s.Router()` 中，確保後續請求持續黏著於同一個有狀態實例。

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

## 跨 Edge 批次扇出推播

當 Domain 元件呼叫 `group.Broadcast(route, v)` 或 `group.Multicast(route, v, filter)` 時：

1. Nano 僅將 `v` 序列化一次。
2. 所有 Session 會依其來源 `edgeAddr` 分組（`session.BatchPusher`）。
3. Nano 對**每個 Edge 節點僅發送一次 `HandleBatchPush` gRPC 呼叫**，而非每位玩家發送一次 RPC，在大型房間或世界廣播場景中可大幅降低節點間流量。

## 故障復原與優雅清理

- **Domain 崩潰容錯移轉**：當 Domain 節點超過 `4 * Heartbeat` 未發送心跳時，Seed 節點會將其驅逐並向所有節點廣播 `DelMember`。所有 Edge 會自動清除 `s.Router()` 中指向該失效位址的陳舊黏性綁定，讓線上用戶端 Session 能透明重新路由至存活的 Domain 節點。
- **Seed 重啟自我修復**：既有的 Edge 與 Domain 節點會持續發送週期性心跳，並在 Seed 節點重啟後自動重新註冊，過程中不會中斷任何作用中的用戶端連線。
- **連鎖 `SessionClosed` 通知**：當用戶端斷線——或 Edge 節點收到 `SIGTERM` 執行 `Node.Shutdown()` 時——Nano 只會向該 Session 實際存取過的 Domain 節點投遞 `SessionClosed`，而 Domain 節點亦會向 `s.Router()` 中的下游節點連鎖傳遞 `SessionClosed`，確保跨多跳呼叫鏈絕不洩漏任何 Session。

## 可插拔服務探索（`cluster.Discovery`）

若要以 etcd、Consul、NATS 或 Kubernetes Endpoints 等外部註冊中心取代 Nano 內建的 Seed 節點，只需實作 `cluster.Discovery` 介面並傳入 `nano.WithDiscovery(d)`：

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
