---
title: 分散クラスタリング
description: "gRPC ルーティング、Session.Call、Session.Sync、カスタムシャーディング、プラガブルなサービスディスカバリーを用いて、Coordinator・Gate・Backend ノードへ Nano を水平スケールします。"
group: production
order: 10
---

# 分散クラスタリング

Nano はコンポーネントハンドラーを書き換えることなく、単一のスタンドアロンサーバーからマルチノードの分散クラスターへスケールできます。クライアント接続は **Gate** ノードで終端され、ゲームプレイやドメインサービスは gRPC で接続された水平スケール可能な **Backend** ノード上で稼働します。

![Nano アーキテクチャ](../../media/architecture.svg)

## ノードの役割

| 役割 | 設定 | 責務 |
| --- | --- | --- |
| **Coordinator** | `nano.WithCoordinator()` | クラスターメンバーシップを管理し、`NewMember` / `DelMember` 更新をブロードキャストします。ピアのハートビートを監視し（`4 * Heartbeat` で除外）、Coordinator 再起動後のピア自動再登録も処理します。 |
| **Gate** | `nano.WithAdvertiseAddr(coordinator)` + `nano.WithClientAddr(addr)` | TCP、TLS、WebSocket、または Hybrid のクライアント接続を終端し、ハンドシェイク／ハートビートを実行、Snowflake セッション ID を割り当て、リモートルートを gRPC 経由で Backend ノードへ転送します。 |
| **Backend** | `nano.WithAdvertiseAddr(coordinator)`（`ClientAddr` なし） | ステートフルまたはステートレスなドメインコンポーネント（`Room`、`Match`、`Inventory`、`Chat` など）をホストし、接続元の Gate ノード経由でクライアントへ透過的に応答／プッシュします。 |

> [!IMPORTANT]
> 複数の Gate ノードを稼働させる場合は、クラスター全体でセッション ID のグローバル一意性を保証するため、各 Gate に `nano.WithNodeID(id)` で一意な Snowflake ノード ID を割り当ててください。

## 最小クラスター構成

> [!TIP]
> [`nano init --template cluster`](./cli.md) を使うと、`nano.yaml` と Docker Compose を備えた Coordinator + Gate + Room クラスター一式をスキャフォールドでき、`nano dev` で全ノードをローカルでまとめて起動できます。

```go
// 1. Coordinator ノード
nano.Listen("coordinator:34567",
	nano.WithCoordinator(),
	nano.WithLabel("coordinator"),
	nano.WithHealthAddr(":18080"),
)

// 2. Backend ノード（"room" コンポーネントをホスト）
nano.Listen("room-1:34580",
	nano.WithAdvertiseAddr("coordinator:34567", 500*time.Millisecond),
	nano.WithLabel("room-1"),
	nano.WithComponents(roomComponents),
	nano.WithHealthAddr(":18082"),
)

// 3. Gate ノード（:24590 でクライアント接続を終端）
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

## セッション情報の正確なミラーリングと `Session.Sync()`

Gate がクライアントからのリクエストや通知を Backend ノードへ転送する際、Nano は Backend 側の `*session.Session` にクライアント本来の識別情報をミラーリングします。

- `s.ID()` は Gate が発行した Snowflake セッション ID と一致します。
- `s.UID()` にはバインド済みのユーザー ID が反映されます。
- `s.RemoteAddr()` は実際のクライアントのネットワークアドレスを返します（`0.0.0.0:0` にはなりません）。

Backend ノード上で UID をバインド（`s.Bind(uid)`）した場合や、接続元の Gate ノードへ永続化したいセッション KV 状態（`s.Set("tier", "vip")`）を更新した場合は、**`s.Sync()`** を呼び出してください。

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

## セッションスコープのサービス間 RPC：`Session.Call` と `Session.RPC`

Nano におけるノード間呼び出しはすべて `*session.Session` に紐付けられており、ユーザー所有権、ルーティングアフィニティ、ライフサイクルのクリーンアップが一貫して維持されます。

### 同期リクエスト・レスポンス（`s.Call`）

別サービス（Gate → Backend または Backend → Backend）から型付きレスポンスや構造化されたリモートエラーを取得したい場合は、`s.Call(ctx, route, req, &resp)` を使用します。

```go
var resp ComputeResp
err := s.Call(ctx, "room.Compute", &ComputeReq{Text: "ping"}, &resp)
if err != nil {
	return err // ルーティングエラー、RPC タイムアウト、リモートハンドラーエラーがすべて返ります
}
```

### ファイア・アンド・フォーゲット通知（`s.RPC`）

レスポンスペイロードが不要な非同期通知には `s.RPC(route, payload)` を使用します。ルーティングエラーやトランスポートエラーは呼び出し元へ直接返されます。

```go
if err := s.RPC("audit.RecordLogin", &LoginEvent{UID: s.UID()}); err != nil {
	log.Printf("audit RPC failed: %v", err)
}
```

すべてのノード間 gRPC 呼び出しでは、`nano.WithRPCTimeout`（デフォルト `10s`）で設定されたデッドラインが適用されます。

## スティッキールーティングとカスタムシャーディング

セッションが特定のサービス名のバックエンドインスタンスと一度通信すると、Nano はその紐付けを `s.Router()` に記録し、以降の同じサービスへのリクエストが同一のステートフルインスタンスへ張り付く（スティッキーになる）ようにします。

決定論的なシャーディング（たとえば `s.UID()` や対戦 ID による複数の `room` シャードへのハッシュ振り分け）を実装するには、`nano.WithRemoteServiceRoute` を登録します。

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

ライブセッションを別のシャードへ移行したい場合（例: ルーム移動時）は、`s.Router().Delete("room")` でスティッキーエントリを削除します。

## クロスゲート一括ファンアウト

Backend コンポーネントが `group.Broadcast(route, v)` または `group.Multicast(route, v, filter)` を呼び出すと、Nano は次のように処理します。

1. `v` を 1 度だけシリアライズします。
2. セッションを接続元の `gateAddr` ごとにグルーピングします（`session.BatchPusher`）。
3. プレイヤーごとに 1 回の RPC ではなく、**Gate ノードごとに 1 回の `HandleBatchPush` gRPC 呼び出し**を送信するため、大規模ルームやワールドブロードキャスト時のノード間トラフィックを大幅に削減できます。

## 障害復旧と適切なクリーンアップ

- **Backend クラッシュ時のフェイルオーバー**: Backend からのハートビートが `4 * Heartbeat` のあいだ途絶えると、Coordinator はそのノードを除外し、すべてのピアへ `DelMember` をブロードキャストします。各 Gate は停止したアドレスを指す `s.Router()` 内の古いスティッキーバインディングを自動無効化し、稼働中のクライアントセッションが生存している Backend へ透過的に再ルーティングされるようにします。
- **Coordinator 再起動時の自己修復**: 稼働中の Gate および Backend ピアは定期的なハートビート送信を継続しており、再起動された Coordinator へ自動的に再登録されるため、アクティブなクライアント接続が切断されることはありません。
- **カスケードする `SessionClosed`**: クライアントが切断したとき、または Gate が `SIGTERM` を受信して `Node.Shutdown()` を実行したとき、Nano はそのセッションが実際に経由した Backend ノードにのみ `SessionClosed` を配信します。さらに各 Backend は `s.Router()` 内の下流ピアへ `SessionClosed` をカスケード伝播させるため、マルチホップ呼び出しチェーンでもセッションリークが一切発生しません。

## プラガブルなサービスディスカバリー（`cluster.Discovery`）

Nano 組み込みの Coordinator ノードを etcd、Consul、NATS、Kubernetes Endpoints などの外部レジストリに置き換えるには、`cluster.Discovery` を実装して `nano.WithDiscovery(d)` に渡します。

```go
type Discovery interface {
	Register(ctx context.Context, self *clusterpb.MemberInfo) ([]*clusterpb.MemberInfo, error)
	Unregister(ctx context.Context, serviceAddr string) error
	Watch(onAdd func(*clusterpb.MemberInfo), onRemove func(serviceAddr string))
	Close() error
}
```

`WithDiscovery` を設定すると、各ノードは実装したディスカバリーバックエンドへ直接登録され、`onAdd` / `onRemove` コールバックに応じてスティッキールートの自動無効化を含めて動的に追従します。

公式およびコミュニティによるサードパーティ製ディスカバリープラグイン（etcd、Consul、NATS、Kubernetes）は [Nano Ecosystem](https://github.com/nano-ecosystem) 組織で提供されており、コアの `nano-ecosystem/nano` に外部レジストリ依存を持ち込まない設計になっています。
