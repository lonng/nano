---
title: 分散クラスタリング
description: "gRPC ルーティング、Session.Call、Session.Sync、カスタムシャーディング、プラガブルな Discovery を備えた Unified Node Architecture で、Unified・Seed・Edge・Domain ノードへ Nano をスケールします。"
group: production
order: 10
---

# 分散クラスタリングと Unified Node Architecture

Nano は **Unified Node Architecture** を採用しています。すべてのプロセスが同一の `cluster.Node` ランタイムを実行し、ビジネスロジックは標準の `component.Component` 型として 1 度書くだけです。最初はすべての役割を単一の **Unified** プロセス内で RPC オーバーヘッドゼロで実行し、必要に応じてハンドラーを 1 行も書き換えることなく、gRPC 経由で **Seed**・**Edge**・**Domain** ノードへ水平分割できます。

![Nano Unified Node Architecture](../../media/architecture.svg)

## ノードの役割

| 役割 | 設定 | 責務 |
| --- | --- | --- |
| **Unified** | `nano.Listen(addr, nano.WithRegistry(...))` / `nano.WithComponent(...)`（または弾力的なスケールアウト向けに `nano.WithSeed()` + `nano.WithClientAddr(...)` を追加） | 単一プロセス内でクライアントイングレスとすべてのドメインコンポーネントを実行します。デフォルトモードでは gRPC サーバーを起動せず、`s.Call` は RPC オーバーヘッドゼロで対象コンポーネントのスケジューラーレーンへローカルディスパッチします。 |
| **Seed** | `nano.WithSeed()` | 組み込みクラスターコントロールプレーン。クラスターメンバーシップを管理し、`NewMember` / `DelMember` 更新をブロードキャストします。ピアのハートビートを監視し（`4 * Heartbeat` で除外、任意の `nano.WithOnMemberRemoved` フックを呼び出し）、Seed 再起動後のピア自動修復も処理します。ビジネストラフィックは一切運ばず、`nano.WithDiscovery` で完全に置き換えることも可能です。 |
| **Edge** | `nano.WithSeedAddr(seed)`（または `nano.WithDiscovery`）+ `nano.WithClientAddr(addr)` | TCP、TLS、WebSocket、WSS、Hybrid、またはカスタム `cluster.Transport` のクライアント接続を終端するステートフルなトランスポートイングレス。ハンドシェイク／ハートビートを実行し、Snowflake セッション ID を割り当て、リモートルートを gRPC 経由で転送し、`HandleBatchPush` ブロードキャストをファンアウトします。 |
| **Domain** | `nano.WithSeedAddr(seed)`（または `nano.WithDiscovery`）+ `nano.WithRegistry(...)` / `nano.WithComponent(...)`（`ClientAddr` なし） | ステートフルまたはステートレスなドメインコンポーネント（`Room`、`Match`、`Inventory`、`Chat` など）をホストする内部クラスターノード。接続元の Edge ノード経由でクライアントへ透過的に応答・プッシュ・連携します。 |

> [!IMPORTANT]
> 複数の Edge ノードを稼働させる場合は、クラスター全体でセッション ID のグローバル一意性を保証するため、各 Edge に `nano.WithNodeID(id)` で一意な Snowflake ノード ID を割り当ててください。

## サポートされるデプロイトポロジー

1. **Unified（単一プロセス・フルスタック）**: 1 つのプロセスでクライアント接続とすべてのドメインコンポーネントを gRPC オーバーヘッドゼロで処理します。ローカル開発、インディーゲーム、プロセス単位でシャード分割されたレルム構成に最適です。
2. **Elastic Unified（単一プロセス開始・スケールアウト対応）**: `nano.WithSeed()` + `nano.WithClientAddr(addr)` + `nano.WithRegistry(...)`（または `nano.WithComponent(...)`）を 1 プロセスに組み合わせます。初期は単一バイナリで稼働させ、トラフィック増加時にその `ServiceAddr` を向いた `Edge` や `Domain` ノードを後から追加接続できます。
3. **Seed Cluster（外部依存ゼロの 3 層クラスター）**: 専用の `Seed` コントロールプレーン + 水平スケールする `Edge` イングレス + 水平シャード化された `Domain` ノードが gRPC メッシュ上で直接通信します。
4. **Discovery Mesh（クラウドネイティブ／Seed レスクラスター）**: 組み込みの `Seed` を完全に省略し、すべての `Edge` および `Domain` ノードに `nano.WithDiscovery(d)`（etcd、Consul、NATS、または Kubernetes Endpoints）を構成します。

## 最小クラスター構成

> [!TIP]
> [`nano init --template cluster`](./cli.md) を使うと、`nano.yaml` と Docker Compose を備えた Seed + Edge + Room クラスター一式をスキャフォールドでき、`nano dev` で全ノードをローカルでまとめて起動できます。

```go
// 1. Seed ノード
nano.Listen("seed:24560",
	nano.WithSeed(),
	nano.WithLabel("seed"),
	nano.WithHealthAddr(":28080"),
)

// 2. Domain ノード（"room" コンポーネントをホスト）
nano.Listen("room-1:24562",
	nano.WithSeedAddr("seed:24560", 500*time.Millisecond),
	nano.WithLabel("room-1"),
	nano.WithComponent(&Room{}),
	nano.WithHealthAddr(":28082"),
)

// 3. Edge ノード（:24590 でクライアント接続を終端）
nano.Listen("edge-1:24561",
	nano.WithSeedAddr("seed:24560", 500*time.Millisecond),
	nano.WithClientAddr(":24590"),
	nano.WithHybridTransport(),
	nano.WithNodeID(1),
	nano.WithLabel("edge-1"),
	nano.WithRegistry(edgeRegistry),
	nano.WithHealthAddr(":28081"),
)
```

## セッション情報の正確なミラーリングと自動 `Session.Sync()`

Edge ノードがクライアントからのリクエストや通知を Domain ノードへ転送する際、Nano は Domain 側の `*session.Session` にクライアント本来の識別情報をミラーリングします。

- `s.ID()` は Edge ノードが発行した Snowflake セッション ID と一致します。
- `s.UID()` にはバインド済みのユーザー ID が反映されます。
- `s.RemoteAddr()` は実際のクライアントのネットワークアドレスを返します（`0.0.0.0:0` にはなりません）。

Domain ハンドラー内で UID をバインド（`s.Bind(uid)`）したり、セッションのキーバリュー状態を更新（`s.Set`、`s.Delete`、`s.Restore`、`s.Clear`）したりすると、セッション自身がダーティとしてマークされ、ハンドラーの完了後に Nano が自動的に **`s.SyncIfDirty()`** を呼び出して変更を接続元の Edge ノードへ永続化します。手動で **`s.Sync()`** を呼び出す必要があるのは、ハンドラー途中で即座に同期したい場合（たとえば下流の呼び出し前）や、タイマー／非同期コールバック内から変更を行った場合だけです。

```go
func (r *Room) Join(ctx context.Context, s *session.Session, req *JoinReq) (*JoinResp, error) {
	if err := s.Bind(req.UID); err != nil {
		return nil, err
	}
	s.Set("room", req.Room)
	// このハンドラーの完了後、Nano が自動的に s.SyncIfDirty() を呼び出します。
	return &JoinResp{UID: s.UID()}, nil
}
```

Domain のミラーは識別情報だけで始まり、Edge のキーと値はコピーしません。Sync は前回確認済みの JSON 値と比較し、変更と明示的な削除のみを送ります。JSON null は削除ではありません。Clear はこのミラーが同期したキーだけを削除し、UID 0 は Edge のバインドを解除しません。キーごとに最後に適用された変更が優先され、複数キーの原子性は保証されません。同期の失敗や重複時は再試行してください。ルーム参加情報と復旧データは別途保存してください。

**ローリング更新：** すべての Edge を先に更新してから Domain を更新します。切り戻しは Domain が先です。旧 Domain は引き続き完全なスナップショットを送ります。旧 Edge が差分を確認しない場合、新 Domain はエラーを返します。

## ロケーション透過な呼び出しと通知：`Session.Call` と `Session.Notify`

Nano におけるサービス間呼び出しはすべて `*session.Session` に紐付けられており、対象コンポーネントが同一プロセス上にあってもリモート Domain ノード上にあっても、ユーザー所有権、ルーティングアフィニティ、ライフサイクルのクリーンアップが一貫して維持されます。

### 同期リクエスト・レスポンス（`s.Call`）

別コンポーネント（Unified プロセス内、Edge → Domain、または Domain → Domain）から型付きレスポンスや構造化されたエラーを取得したい場合は、`s.Call(ctx, route, req, &resp)` を使用します。

- **ローカルターゲット**: 対象コンポーネントに設定されたスケジューラーレーンへディスパッチし（すでに同一レーン上にいる場合は自己デッドロックを避けるためインライン実行します）、リモート呼び出しと同じ直列分離を維持します。
- **リモートターゲット**: このセッションの ID、バインド済み UID、スティッキールーターに紐付けて gRPC 経由で転送します。

```go
var resp ComputeResp
err := s.Call(ctx, "room.Compute", &ComputeReq{Text: "ping"}, &resp)
if err != nil {
	return err // ルーティングエラー、RPC タイムアウト、リモートハンドラーエラーがすべて返ります
}
```

### ファイア・アンド・フォーゲット通知（`s.Notify`）

レスポンスペイロードが不要な非同期通知には `s.Notify(route, payload)` を使用します。ルーティングエラーやトランスポートエラーは呼び出し元へ直接返されます。

```go
if err := s.Notify("audit.RecordLogin", &LoginEvent{UID: s.UID()}); err != nil {
	log.Printf("audit notify failed: %v", err)
}
```

すべてのノード間 gRPC 呼び出しでは、`nano.WithRPCTimeout`（デフォルト `10s`）で設定されたデッドラインが適用されます。

## スティッキールーティングとカスタムシャーディング

セッションが特定のサービス名の Domain インスタンスと一度通信すると、Nano はその紐付けを `s.Router()` に記録し、以降の同じサービスへのリクエストが同一のステートフルインスタンスへ張り付く（スティッキーになる）ようにします。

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

## クロスエッジ一括ファンアウト

Domain コンポーネントが `group.Broadcast(route, v)` または `group.Multicast(route, v, filter)` を呼び出すと、Nano は次のように処理します。

1. `v` を 1 度だけシリアライズします。
2. セッションを接続元の `edgeAddr` ごとにグルーピングします（`session.BatchPusher`）。
3. プレイヤーごとに 1 回の RPC ではなく、**Edge ノードごとに 1 回の `HandleBatchPush` gRPC 呼び出し**を送信するため、大規模ルームやワールドブロードキャスト時のノード間トラフィックを大幅に削減できます。

## 障害復旧と適切なクリーンアップ

- **Domain クラッシュ時のフェイルオーバー**: Domain ノードからのハートビートが `4 * Heartbeat` のあいだ途絶えると、Seed ノードはそのノードを除外し（`nano.WithOnMemberRemoved` フックが設定されていれば呼び出し）、すべてのピアへ `DelMember` をブロードキャストします。各 Edge は停止したアドレスを指す `s.Router()` 内の古いスティッキーバインディングを自動無効化し、稼働中のクライアントセッションが生存している Domain ノードへ透過的に再ルーティングされるようにします。
- **Seed 再起動時の自己修復**: 稼働中の Edge および Domain ピアは定期的なハートビート送信を継続しており、再起動された Seed ノードへ自動的に再登録されるため、アクティブなクライアント接続が切断されることはありません。
- **カスケードする `SessionClosed` と同一レーンクリーンアップ**: クライアントが切断したとき、または Edge が `SIGTERM` を受信して `Node.Shutdown()` を実行したとき、Nano はそのセッションが実際に経由した Domain ノードにのみ `SessionClosed` を配信します。さらに各 Domain ノードは `s.Router()` 内の下流ピアへ `SessionClosed` をカスケード伝播させるため、マルチホップ呼び出しチェーンでもセッションリークが一切発生しません。各ノード上では `component.SessionCloser` を実装するコンポーネントがメッセージハンドラーとまったく同じ直列スケジューラーレーン上で `OnSessionClosed(s *session.Session)` を受け取るため、セッション単位の状態をレースフリーにクリーンアップできます。

## プラガブルなサービスディスカバリー（`cluster.Discovery`）

Nano 組み込みの Seed ノードを etcd、Consul、NATS、Kubernetes Endpoints などの外部レジストリに置き換えるには、`cluster.Discovery` を実装して `nano.WithDiscovery(d)` に渡します。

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
