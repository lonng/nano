---
title: 設計パターン
description: "Nano の Pit-of-Success 並行処理モデル、4 層コンポーネントスケジューリング、レースフリーな非同期 I/O、Actor、ロケーション透過な呼び出しの公式ガイド。"
group: start
order: 20
---

# 設計パターン

Nano は **Pit-of-Success（自然に安全な実装へ導く）並行処理モデル** を軸に設計されています。最も自然でイディオマティックな Go コードを書くだけで、単一の Unified プロセスでも Edge と Domain に水平スケールしたクラスターでも、自動的にデータレースフリー・デッドロックフリー・ロケーション透過になります。

このガイドでは、Nano で本番品質のサーバーを構築するための主要なアーキテクチャパターンを解説します。

## 1. Pit-of-Success 並行処理モデル

リアルタイムゲームやメッセージングサーバーでは、従来から次の 3 種類のバグが繰り返し発生してきました。
1. メッセージハンドラー、タイマーコールバック、非同期 I/O 完了処理、セッション切断フックの間で発生する**共有状態のデータレース**。
2. 非同期ハンドラーが DB や RPC の応答を待っている間に同一接続から次のリクエストが届き、**リクエスト相関 ID（MID）が上書き・破損する問題**。
3. 直列 goroutine をまたいでコンポーネント同士が同期呼び出しを行うことで起きる**コンポーネント間のデッドロック**。

Nano はこれら 3 つを設計レベルで根絶します。

- **不変のリクエストコンテキスト（`ctx`）**: すべての着信リクエストには、`*session.Session`（`session.FromContext`）、不変のリクエストメッセージ ID（`session.MIDFromContext`）、ルート（`session.RouteFromContext`）、およびアクティブなスケジューラー（`scheduler.FromContext`）を運ぶ `context.Context` が渡されます。`(*Resp, error)` を返すとその正確な MID で自動返信され、明示的な `s.Respond(ctx, v)` も最大 1 回までの返信を強制（`session.ErrReplyAlreadySent`）し、`Notify` リクエストへの返信を拒否します（`session.ErrNoRequestMID`）。
- **自動キャンセルされるセッションコンテキスト**: `s.Close()`、`s.Kick()`、または `session.Lifetime.Close()` が実行されると `s.Context()` が自動的にキャンセルされ、すべてのリクエスト `ctx` は `s.Context()` から派生します。そのため、プレイヤーが切断すると下流の DB クエリや RPC も即座に中断されます。
- **コンポーネント単位の直列レーン**: 各コンポーネントは登録時に一度だけ並行処理ティアを宣言します。ハンドラー、`component.SessionCloser` 切断フック、レーンバインドタイマー、および `scheduler.Async(...).Then(...)` の継続処理は、すべてそのコンポーネント**自身のレーン**上で実行されます。
- **ロケーション透過な `s.Call`**: `s.Call(ctx, "Svc.Method", req, &resp)` によるコンポーネント間呼び出しは、対象がローカルにあれば対象コンポーネントのレーンへディスパッチし（すでに同一レーン上にいる場合は自己デッドロックを防ぐため**インライン実行**します）、リモートにあれば gRPC 経由で透過的に転送します。

## 2. コンポーネントライフサイクルと同一レーン切断クリーンアップ

ドメインロジックは凝集度の高いコンポーネント（`Auth`、`Lobby`、`Room`、`Inventory`、`Guild`）に整理します。`component.Base` を埋め込み、ライフサイクルフェーズを明確に分離してください。

- **`Init()`**: 内部マップ、キュー、または `scheduler.Actor` インスタンスを初期化し、依存関係を配線します。
- **`AfterInit()`**: タイマー（`scheduler.Every`、`lane.Every`、`actor.Every`）を開始し、初期化済みの他コンポーネントを相互参照します。
- **`BeforeShutdown()`**: タイマーを停止し、ダーティ状態をフラッシュし、接続中のプレイヤーへ通知します。
- **`Shutdown()`**: 外部プール（データベース、キャッシュ、キュー）およびカスタムの `scheduler.Lane` / `KeyedQueue` / `Actor` インスタンスをクローズします。

Nano は Go の `defer` と同じセマンティクスで、`BeforeShutdown` と `Shutdown` を登録の逆順で呼び出します。

### グローバル `OnClosed` より `component.SessionCloser` を優先する

専用スケジューラーやキー単位スケジューラーを使うコンポーネントで、グローバルな `session.Lifetime.OnClosed` コールバック内からコンポーネント所有のマップを変更すると、goroutine をまたいだデータレースが発生します。代わりに `component.SessionCloser` を実装してください。

```go
type Room struct {
	component.Base
	group   *nano.Group
	players map[int64]*Player
}

// OnSessionClosed は Room 自身の正確なスケジューラーレーン上で実行されるため、ミューテックス不要です。
func (r *Room) OnSessionClosed(s *session.Session) {
	delete(r.players, s.ID())
	_ = r.group.Leave(s)
}
```

> [!TIP]
> `session.Lifetime.OnClosed` および `session.Lifetime.OnBound` は、状態がすでに並行安全な横断的インフラ（メトリクス、監査ログ、接続レジストリ）向けに使い分け、コンポーネント固有の状態には `component.SessionCloser` を使用してください。

## 3. 4 層コンポーネント単位スケジューリング

`nano.WithComponent` または `component.NewRegistry().Register` でコンポーネントを登録する際、適切な分離ティアを選択します。

| ティア | オプション | 基盤プリミティブ | 適した用途 | 状態のロック |
| --- | --- | --- | --- | --- |
| **1. グローバル直列** | *（デフォルト）* | `scheduler.Global()` | 大半のゲームロジック、中小規模サーバー、単一ループ上のコンポーネント間共有状態 | 不要（単一 goroutine） |
| **2. 専用レーン** | `component.WithDedicatedScheduler()` | `scheduler.Lane` | 負荷の高い独立サブシステム（マッチメーカー、チャットハブ、ランキング） | コンポーネント内は不要 |
| **3. キー単位の直列レーン** | `component.WithKeyedScheduler(fn)`<br>`component.WithUIDScheduler()`<br>`component.WithSessionScheduler()` | `scheduler.KeyedQueue[string]` | CPU コア全体にわたるルーム単位・プレイヤー単位・ギルド単位の並列化 | キー単位で不要 |
| **4. ステートレス並列** | `component.WithConcurrent()` | リクエストごとの goroutine | 純粋な I/O ゲートウェイ、認証検証器、読み取り専用の DB/HTTP プロキシ | ステートレスまたはスレッドセーフ必須 |
| **カスタムリゾルバー** | `component.WithSchedulerResolver(fn)` | 任意の `scheduler.Scheduler` | セッション単位の動的レーンルーティング（例: `scheduler.Lane` や `actor.Lane(roomID)` へ直接ルーティング） | 対象レーン内は不要 |

```go
reg := component.NewRegistry()

// ティア 1: グローバル単一 goroutine ループ（デフォルト）
reg.Register(NewLobby())

// ティア 2: マッチメイキング用の専用直列 goroutine
reg.Register(NewMatchMaker(), component.WithDedicatedScheduler())

// ティア 3: セッションに保存された room_id ごとに 1 つの直列レーン
reg.Register(NewRoomService(), component.WithKeyedScheduler(func(s *session.Session) string {
	return s.String("room_id")
}))

// ティア 3 ショートカット：UID 単位またはセッション ID 単位で厳密に直列化
reg.Register(NewInventory(), component.WithUIDScheduler())
reg.Register(NewSessionGate(), component.WithSessionScheduler())

// ティア 4: ステートレス I/O 向けのリクエストごと goroutine 実行
reg.Register(NewAuthProxy(), component.WithConcurrent())

// カスタムリゾルバー：外部 Actor やルームの Lane へ直接ルーティング
reg.Register(NewArena(), component.WithSchedulerResolver(func(s *session.Session) scheduler.Scheduler {
	return arenaActor.Lane(s.String("arena_id"))
}))
```

### レーンバインドタイマー

グローバルタイマー（`scheduler.Every`、`scheduler.After`、`scheduler.Repeat`、`scheduler.ScheduleCondition`）は `scheduler.Global()` 上で実行されます。専用の `scheduler.Lane`、`scheduler.KeyedQueue[K]`、または `scheduler.Actor[K, S]` を所有している場合は、必ずそのレーン自身のメソッド（`lane.Every`、`lane.After`、`queue.Every`、`queue.After`、`actor.Every`、`actor.After`）経由でタイマーを登録し、タイマーコールバックがエンティティの変更と**同じ直列レーン**で実行されるようにしてください。

## 4. `scheduler.Async` と `Result[T]` によるレースフリーな非同期 I/O

**直列レーン（ティア 1〜3）の黄金律**: 共有される直列 goroutine を SQL、Redis、HTTP、ディスク I/O で決してブロックしないでください。

Nano は `scheduler.Async[T](ctx, fn) *scheduler.Result[T]` を提供し、使いやすい 2 つの消費パターンを用意しています。

### パターン A: ノンブロッキングな同一レーン継続（`.Then` / `ThenMap`）

共有直列レーン（`Global()`、`WithDedicatedScheduler()`、ルームキーレーンなど）では `.Then(...)` を使用します。I/O がバックグラウンドで動作している間もレーンは他のプレイヤーの処理を止めずに継続でき、バックグラウンド処理が完了すると Nano は `ctx` から捕捉した**元のスケジューラーレーン上**へ `.Then(...)` を自動マーシャリングします。

```go
func (a *Account) LoadProfile(ctx context.Context, s *session.Session, req *LoadProfileReq) error {
	scheduler.Async(ctx, func(ctx context.Context) (*Profile, error) {
		// ワーカー goroutine で実行され、クライアント切断時は ctx が自動キャンセルされます。
		return a.repo.Fetch(ctx, req.UserID)
	}).Then(func(profile *Profile, err error) error {
		// Account 自身の正確な直列レーンに戻って実行されます！
		if err != nil {
			return err // このレーン上の nano.WithErrorHandler へ自動的に渡されます。
		}
		a.online[req.UserID] = profile
		return s.Respond(ctx, &LoadProfileResp{Profile: profile})
	})
	return nil
}
```

最終的な `.Then(...)` や `.Await(ctx)` の前に型付き変換を連鎖させたい場合は、`scheduler.ThenMap(res, transformFn)` を使用できます。

> [!IMPORTANT]
> `ctx` は不変のリクエスト MID を保持しているため、`.Then(...)` 内から `s.Respond(ctx, ...)` を呼べば、クエリ実行中にクライアントがさらに 5 件のリクエストを送っていたとしても必ず元のリクエストへ正確に返信されます。また、`.Then(...)` からエラーを返すと、同一の `ctx`・`s`・`route` を保ったまま `nano.WithErrorHandler` へ直接ルーティングされます。

### パターン B: 直線的な `Await(ctx)`

ステートレス並列ハンドラー（`component.WithConcurrent()`）や、他ユーザーをブロックせずに単一ユーザーの I/O 完了を待機したい UID 単位／セッション単位レーンでは、複数の非同期操作をファンアウトして `.Await(ctx)` で合流させることができます。

```go
func (p *ProfileGateway) Dashboard(ctx context.Context, s *session.Session, req *DashReq) (*DashResp, error) {
	profileRes := scheduler.Async(ctx, func(ctx context.Context) (*Profile, error) {
		return p.profiles.Fetch(ctx, req.UserID)
	})
	walletRes := scheduler.Async(ctx, func(ctx context.Context) (*Wallet, error) {
		return p.wallets.Fetch(ctx, req.UserID)
	})

	profile, err := profileRes.Await(ctx)
	if err != nil {
		return nil, err
	}
	wallet, err := walletRes.Await(ctx)
	if err != nil {
		return nil, err
	}
	return &DashResp{Profile: profile, Wallet: wallet}, nil
}
```

グローバルループへ直接タスクを投入する低レベル API として、`scheduler.Post(task)` および `scheduler.PostContext(ctx, task)` も用意されています。

## 5. `KeyedQueue[K]` と `Actor[K, S]` によるエンティティ状態の所有

### `scheduler.KeyedQueue[K]`

コンポーネントハンドラーのディスパッチ外（バックグラウンド Webhook、サービス間コールバック、ウォレット更新など）でエンティティ単位の FIFO 順序が必要な場合は、`scheduler.KeyedQueue[K comparable]` を使用します。

```go
q := scheduler.NewKeyedQueue[int64]()
defer q.Close()

err := q.Submit(ctx, s.UID(), func() {
	// この UID に対しては厳密に直列実行され、異なる UID 同士は並列実行されます。
	// panic が発生しても自動的にリカバリされ、レーンが詰まることはありません。
})
```

`KeyedQueue` はファイア・アンド・フォーゲットの `Enqueue(key, fn)`、コンテキスト対応の `Submit(ctx, key, fn)`、レーンバインドな `After`/`Every`、`Lane(key)`、`ActiveKeys()`、panic 隔離、アイドル状態のキーレーン自動回収をサポートしています。

### `scheduler.Actor[K, S]`

ステートフルなドメインエンティティ（対戦、ルーム、ギルド、オークションなど）では、`scheduler.Actor[K, S]` が `KeyedQueue[K]` とファクトリ関数による遅延エンティティ生成を組み合わせます。呼び出し側は Actor のレーン外に `S` の生ポインタを持ち出さないため、構造的にデータレースが発生しません。

```go
type RoomState struct {
	ID      string
	Players map[int64]string
	Tick    int
}

rooms := scheduler.NewActor(func(roomID string) *RoomState {
	return &RoomState{ID: roomID, Players: make(map[int64]string)}
})
defer rooms.Close()

// エンティティの直列レーンに対する型付きリクエスト・レスポンス：
count, err := scheduler.Do(ctx, rooms, "room-42", func(st *RoomState) (int, error) {
	st.Players[s.UID()] = "ready"
	return len(st.Players), nil
})

// ファイア・アンド・フォーゲット更新、エラーを返す Exec、レーンバインドタイマー、および削除：
_ = rooms.Post("room-42", func(st *RoomState) { st.Tick++ })
_ = rooms.Exec(ctx, "room-42", func(st *RoomState) error { return nil })
tickTimer := rooms.Every("room-42", 100*time.Millisecond, func(st *RoomState) { st.Tick++ })
defer tickTimer.Stop()
_ = rooms.Delete("room-42")
```

## 6. ロケーション透過なコンポーネント間呼び出し（`s.Call` と `s.Notify`）

Nano の `s.Call(ctx, "Service.Method", req, &resp)` は、`"Service"` が同一の Unified バイナリ内にあっても、クラスター上の別 Domain ノードにあってもまったく同じように動作します。

```go
func (l *Lobby) QuickMatch(ctx context.Context, s *session.Session, req *QuickMatchReq) (*QuickMatchResp, error) {
	var invResp InventoryResp
	if err := s.Call(ctx, "Inventory.CheckTicket", &TicketReq{UID: s.UID()}, &invResp); err != nil {
		return nil, err
	}
	if !invResp.Valid {
		return nil, ErrNoTicket
	}
	s.Set("ticket_id", invResp.TicketID)
	// Domain ノードでは、QuickMatch の復帰時にセッション変更が自動的に Edge へ同期されます！
	return &QuickMatchResp{Matched: true}, nil
}
```

Nano が内部で `s.Call` を安全にディスパッチする仕組みは次のとおりです。

1. **ローカルコンポーネント（別レーン）**: 対象コンポーネントのスケジューラーレーンへディスパッチし、`ctx` のキャンセルを尊重しながら結果を待機します。
2. **ローカルコンポーネント（同一レーン）**: `scheduler.LaneIDFromContext(ctx)` と対象レーン ID を比較します。呼び出し元が**すでにまったく同じ直列レーン上**で動作している場合（例: デフォルトティアで `scheduler.Global()` 上に並ぶ 2 つのコンポーネント間）、ブロック中のレーンへ再投入する代わりに**インライン実行**することで自己デッドロックを自動的に防止します。
3. **リモートコンポーネント（クラスターモード）**: スティッキーな `s.Router()`、`WithRemoteServiceRoute`、またはロードバランシングで対象 Domain ノードを選択し、`ctx` のデッドラインを引き継いで gRPC 経由で転送したうえで、型付きレスポンスまたはリモートエラーをデコードします。

### 自動ダーティセッション同期と `s.Notify`

- **自動ダーティ同期**: `s.Bind(uid)`、`s.Set(k, v)`、`s.Delete(k)` を呼び出すとセッションが自動的にダーティとしてマークされます。Domain ノードでハンドラーが完了すると、クラスターディスパッチが自動的に `s.SyncIfDirty()` を呼び出し、更新された UID と KV 状態を接続元の Edge ノードへプッシュします。別のリモートサービスを呼ぶ前にハンドラー途中で即座に伝播させたい場合にのみ、明示的に `s.Sync()` を呼び出してください。
- **ファイア・アンド・フォーゲット通知**: レスポンスペイロードが不要な場合は `s.Notify("Analytics.Track", event)` を使用します（ルーティングエラーやトランスポートエラーは呼び出し元へ返されます）。

カスタムシャーディング、フェイルオーバー、プラガブルな `cluster.Discovery` の詳細は [分散クラスタリング](./clustering.md) を参照してください。

## 7. 横断的関心事：ミドルウェア・パイプライン・エラーハンドリング

Nano はトランスポートレベルのフレーミングフックとハンドラーレベルのインターセプションを分離しています。

- **アラウンド型ミドルウェア（`nano.WithMiddleware`）**: 3 引数の `pipeline.HandlerFunc`（`func(ctx context.Context, s *session.Session, msg *pipeline.Message) error`）を使ってローカルハンドラーの実行をラップします。レイテンシ計測、構造化ロギング、OpenTelemetry スパン、レート制限、ルート単位の認可に最適です。
- **メッセージパイプライン（`nano.WithPipeline`）**:
  - `Inbound()`: ハンドラーディスパッチ前に実行され、エラーを返すと実行を短絡（ショートサーキット）します。
  - `Outbound()`: アウトバウンドの `Push` / `Respond` のエンコード前に実行され、ペイロード圧縮、暗号化、帯域計測に適しています。
- **一元エラーハンドリング（`nano.WithErrorHandler`）**:

```go
nano.WithErrorHandler(func(ctx context.Context, s *session.Session, route string, err error) {
	log.Printf("route=%s sid=%d err=%v", route, s.ID(), err)
	if _, ok := session.MIDFromContext(ctx); ok {
		_ = s.Respond(ctx, &ErrorResp{Message: err.Error()})
	}
})
```

`WithErrorHandler` は、ハンドラーが返したすべての非 nil エラー、リカバリされたハンドラーの panic、**さらに** `Result.Then` 継続処理が返した非 nil エラーもすべて受け取ります。常にハンドラーのスケジューラーレーン上で実行されるため、`s.Respond(ctx, ...)` による返信が完全に安全です。

## 8. ブロードキャストファンアウト（`nano.Group`）とユニットテスト（`nanotest`）

### `nano.Group` による結合ブロードキャスト

複数セッションへプッシュする際は常に `nano.Group` を使用してください。

- `Group.Broadcast(route, v)` は設定済みの `codec.Codec` で `v` を 1 度だけシリアライズし、全メンバーへ配信します。
- `Group.Multicast(route, v, filter)` は `v` を 1 度だけシリアライズし、`filter(s)` が `true` を返すセッションにのみ配信します。
- 分散クラスターでは、`Group` が Domain セッションを接続元の Edge ノードごとにグルーピングし、`N` 回の個別 RPC ではなく Edge ごとに 1 回の `HandleBatchPush` RPC として送信します。
- 古い参照が残らないよう、`OnSessionClosed(s *session.Session)`（`component.SessionCloser`）内でメンバーシップをクリーンアップしてください。

### `nanotest` による高速・ソケット不要のユニットテスト

`nanotest` パッケージを使えば、ハンドラー・ミドルウェア・非同期フローを数ミリ秒で決定論的にテストできます。

```go
s, entity := nanotest.NewSession()
ctx := nanotest.NewRequestContext(s, 42, "room.join", scheduler.Global())

resp, err := room.Join(ctx, s, &JoinReq{Room: "alpha"})
// resp、entity.FindResponseByMID(42)、entity.FindResponseByRoute("onMembers")、
// entity.Kicked()、entity.KickReason()、entity.Closed() などを検証できます。
```
