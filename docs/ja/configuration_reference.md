---
title: 設定リファレンス
description: "すべての nano.Option、component.Option、session メソッド、scheduler プリミティブの完全 API リファレンス。"
group: reference
order: 10
---

# 設定リファレンス

このリファレンスでは、`nano` パッケージのすべてのサーバーオプション、`component` パッケージのコンポーネント登録オプション、および `session`・`scheduler`・`codec`・`pipeline`・`nanotest` の主要ランタイム API を網羅しています。

## サーバーオプション（`nano.Option`）

これらの関数型オプションを `nano.Listen(addr, opts...)` に渡します。

### コアとシリアライズ

| オプション | デフォルト | 説明 |
| --- | --- | --- |
| `WithComponent(comp component.Component, opts ...component.Option)` | なし | `component.Registry` を手動構築せず、単一のコンポーネントとそのオプションをノードへ直接登録します。 |
| `WithRegistry(reg *component.Registry)` | 空の `Registry` | このノードがローカルで提供する構築済みの `component.Registry` を登録します。 |
| `WithCodec(c codec.Codec)` | `codec.Protobuf()` | ハンドラー引数・レスポンス・プッシュ用のペイロードコーデック（`codec.Protobuf()`、`codec.JSON()`、またはカスタム `codec.Codec`）。 |
| `WithDictionary(dict map[string]uint16)` | 無効 | 静的ルート圧縮マップ。16 文字の SHA-256 `dictVersion` を自動計算します。 |
| `WithTimerPrecision(precision time.Duration)` | `1s` | グローバルスケジューラーのタイマーティック間隔。`1ms` 未満を指定すると panic します。 |
| `WithDebug()` | `false` | 内部の詳細な診断ログを有効にします。 |
| `WithLogger(l nano.Logger)` | 標準 `log` | Nano 内部のロガーを差し替えます（`Println`、`Fatal`、`Fatalf` — `*log.Logger` が実装）。 |

### トランスポートと TLS

| オプション | デフォルト | 説明 |
| --- | --- | --- |
| `WithClientAddr(addr string)` | Unified モード時は `addr` | Unified または Edge ノードにおけるクライアント向け TCP / TLS / WebSocket / Hybrid リッスンアドレス。 |
| `WithWebSocket()` | `false` | 生 TCP の代わりに WebSocket トランスポート（`ws://` または `wss://`）を有効にします。 |
| `WithHybridTransport()` | `false` | 単一ポートでの生 TCP + WebSocket 多重化を有効にします。 |
| `WithWSPath(path string)` | `""`（`"/"`） | WebSocket アップグレードを待ち受ける HTTP パス（例: `"/nano"`）。 |
| `WithCheckOrigin(fn func(*http.Request) bool)` | すべて許可 | 着信 WebSocket アップグレードリクエストの Origin 検証関数。 |
| `WithTrustedWebSocketProxies(prefixes ...netip.Prefix)` | `nil` | WebSocket の接続元として指定したプロキシのネットワークのみを信頼します。 |
| `WithTLS(certFile, keyFile string)` | 平文 | ネイティブ TCP TLS と WSS リスナーの両方で TLS 1.2+ を有効にします。 |
| `WithTransport(t cluster.Transport)` | `cluster.TCPTransport` | カスタム `net.Listener` トランスポート（KCP、QUIC、Unix ソケットなど）を差し込みます。 |

### ハンドシェイク・ガバナンス・パフォーマンス

| オプション | デフォルト | 説明 |
| --- | --- | --- |
| `WithHeartbeatInterval(d time.Duration)` | `30s` | クライアントのハートビート ping 間隔（タイムアウトは `2 * d`）およびクラスターメンバーのキープアライブ間隔（`4 * d` で除外）。 |
| `WithHandshakeTimeout(d time.Duration)` | `0`（無効） | 新規 Accept された接続に対して `HandshakeAck` 受信まで適用される読み取りデッドライン。 |
| `WithHandshakeValidator(fn func(*session.Session, []byte) error)` | 何もしない | ハンドシェイク完了前に受信したハンドシェイク JSON バイト列を検証します。 |
| `WithHandshakeHandler(fn func(*session.Session, []byte) (any, error))` | `nil` | ハンドシェイクバイト列を検証し、任意のカスタム `"user"` オブジェクトまたは `*cluster.HandshakeError`（`500`/`501`）を返します。 |
| `WithMaxConnections(maxConns int64)` | `0`（無制限） | このノードが受け入れる同時クライアント接続数の上限を設定します。 |
| `WithIPFilter(fn func(net.Addr) bool)` | `nil` | `fn` が `false` を返した場合に着信接続を拒否します。 |
| `WithSingleSession(reason ...string)` | 無効 | 同一 UID にバインドされた古いセッションを自動的に Kick します（デフォルトの理由は `"duplicate login"`）。 |
| `WithWriteBacklog(size int)` | `16` | セッションごとの送信チャネル容量。`<= 0` の値は無視されます。 |
| `WithWriteFlushInterval(d time.Duration)` | `0`（即時送信） | `d` 間隔（または 64 KiB 到達時）でフラッシュするセッション単位の TCP 書き込み結合を有効にします。 |

### インターセプター・エラー・オブザーバビリティ

| オプション | デフォルト | 説明 |
| --- | --- | --- |
| `WithPipeline(p pipeline.Pipeline)` | `nil` | インバウンドおよびアウトバウンドのメッセージインターセプターを登録します。 |
| `WithMiddleware(mw ...pipeline.Middleware)` | なし | すべてのローカルコンポーネントハンドラーを包むアラウンド型ミドルウェアを追加します。 |
| `WithErrorHandler(fn func(ctx context.Context, s *session.Session, route string, err error))` | エラーをログ出力 | ハンドラーまたは `Result.Then` 継続処理がエラーを返したとき、あるいは panic したときに、ハンドラーのスケジューラーレーン上で呼び出されます。 |
| `WithMetrics(m cluster.Metrics)` | `nil` | ライフサイクルおよびレイテンシ計測コールバック（`cluster.MetricsHooks`）を設定します。 |
| `WithHealthAddr(addr string)` | 無効 | `/healthz`、`/readyz`、`/stats` を提供する HTTP 診断サーバーを起動します。 |

### クラスタリングとサービスディスカバリー

| オプション | デフォルト | 説明 |
| --- | --- | --- |
| `WithSeed()` | `false` | メンバー登録、ハートビート、トポロジーブロードキャストを担う組み込み Seed コントロールプレーンを有効にします。 |
| `WithSeedAddr(addr string, retryInterval ...time.Duration)` | `""`（リトライ `3s`） | Edge および Domain ノードが登録先とする Seed ノードアドレス。 |
| `WithLabel(label string)` | `""` | クラスターメタデータおよび `/stats` に公開される人間可読なノードラベル。 |
| `WithNodeID(nodeID uint64)` | OS PID | マルチ Edge 環境でのセッション ID 生成に用いる一意な Snowflake ノード ID（`session.ResetNodeID` を呼び出します）。 |
| `WithRemoteServiceRoute(route cluster.RemoteServiceRoute)` | ランダム選択 | ステートフルシャーディング用の決定論的カスタム Domain 選択関数。 |
| `WithRPCTimeout(d time.Duration)` | `10s` | ノード間 gRPC 呼び出しのコンテキストデッドライン（`<= 0` でタイムアウト無効）。 |
| `WithGRPCOptions(opts ...grpc.DialOption)` | 平文クレデンシャル | 発信側の設定のみで、gRPC サーバーは保護しません。 |
| `WithClusterMTLS(caFile, certFile, keyFile string)` | 無効 | クラスタ RPC の相互認証。PEM ファイルを 3 つ指定。 [TLS 1.3](./transports_and_security.md) |
| `WithOnMemberRemoved(fn func(member cluster.Member))` | `nil` | ピアの登録解除またはタイムアウト時に Seed ノード上で呼び出されます。 |
| `WithDiscovery(d cluster.Discovery)` | 組み込み Seed | 外部のサービスディスカバリーバックエンド（etcd、Consul、NATS、Kubernetes など）を差し込みます。 |

### センチネルエラーと型（`nano`）

| シンボル | 説明 |
| --- | --- |
| `nano.Logger` | `WithLogger` に渡すロギングインターフェース（`Println`、`Fatal`、`Fatalf`）。 |
| `nano.Group` / `nano.NewGroup(name)` | スレッドセーフなセッショングループ（`Add`、`Leave`、`LeaveAll`、`Broadcast`、`Multicast`、`Member`、`Members`、`FindMember`、`Contains`、`Count`、`Close`）。 |
| `nano.ErrGroupClosed` | すでにクローズされた `Group` を操作または再クローズした際に返されます。 |
| `nano.ErrMemberNotFound` | 要求されたセッションまたは UID が `Group` 内に存在しない場合に返されます。 |
| `nano.ErrSessionDuplication` | すでに `Group` に属しているセッションを重複追加した際に返されます。 |

## コンポーネント登録とオプション（`component`）

`component.NewRegistry()` でレジストリを作成し、`reg.Register(comp, opts...)` または `nano.WithComponent(comp, opts...)` にオプションを渡します。

| シンボル | 説明 |
| --- | --- |
| `component.Base` | `component.Component` の何もしないデフォルト実装（`Init`、`AfterInit`、`BeforeShutdown`、`Shutdown`）。 |
| `component.SessionCloser` | セッション切断時にコンポーネント自身のスケジューラーレーン上で呼び出される任意インターフェース（`OnSessionClosed(s *session.Session)`）。 |
| `component.NewRegistry() *Registry` | `nano.WithRegistry` に渡す順序付きコンポーネントレジストリを作成します。 |
| `component.WithName(name string)` | 構造体型名から自動導出されるデフォルトのサービス名を上書きします。 |
| `component.WithNameFunc(fn func(string) string)` | エクスポートされたハンドラーメソッド名を変換します（例: `strings.ToLower`）。 |
| `component.WithDedicatedScheduler()` | コンポーネントを専用の単一 goroutine `scheduler.Lane` にバインドします。 |
| `component.WithKeyedScheduler(keyFn component.KeyFunc)` | `keyFn(s)` をキーとする `scheduler.KeyedQueue[string]` にコンポーネントをバインドします。 |
| `component.WithUIDScheduler()` | バインド済み UID ごとに直列化するキー単位スケジューリングのショートカット（未バインド時はセッション ID にフォールバック）。 |
| `component.WithSessionScheduler()` | セッション ID ごとに直列化するキー単位スケジューリングのショートカット。 |
| `component.WithConcurrent()` | ステートレス I/O コンポーネント向けに、各ハンドラー呼び出しを個別の goroutine で実行します。 |
| `component.WithSchedulerResolver(fn component.SchedulerResolverFunc)` | ディスパッチ時にセッションごとの `scheduler.Scheduler` を動的に解決します。 |

## コアランタイム API

### `session` と `*session.Session`

| シンボル / メソッド | 説明 |
| --- | --- |
| `s.ID() int64` / `s.UID() int64` | Snowflake セッション ID およびバインド済みアプリケーションユーザー ID を返します。 |
| `s.Bind(uid int64) error` | 正の UID をバインド（`uid < 1` は `session.ErrInvalidUID`）してダーティマークし、`session.Lifetime.OnBound`（および有効時は `WithSingleSession` による追い出し）を発火します。 |
| `s.Context() context.Context` | `Close()`、`Kick()`、または `Lifetime.Close()` 実行時に自動キャンセルされるコンテキストを返します。 |
| `s.Respond(ctx context.Context, v any) error` | `ctx` 内の不変リクエスト MID に対して返信します（二重返信は `session.ErrReplyAlreadySent`、Notify に対しては `session.ErrNoRequestMID` を返します）。 |
| `s.Push(route string, v any) error` | サーバー主導のイベントをクライアントへプッシュします。 |
| `s.Call(ctx, route, req, resp) error` | ロケーション透過な RPC。ローカル時は対象コンポーネントのレーンへディスパッチし（同一レーン呼び出しは自己デッドロック回避のためインライン実行）、リモート時は gRPC で転送します。 |
| `s.Notify(route string, v any) error` | ローカルまたはリモートサービスへファイア・アンド・フォーゲット型のセッションスコープ通知を送信し、ルーティング／トランスポートエラーを返します。 |
| `s.Sync() error` / `s.SyncIfDirty() error` / `s.MarkClean()` | Domain ノードから接続元の Edge ノードへバインド済み UID と KV 状態を同期します。クラスターディスパッチはハンドラー完了後に `SyncIfDirty()` を自動呼び出しします。 |
| `s.Kick(reason string) error` / `s.Close()` | プロトコルレベルの `packet.Kick` を送信してクローズするか、無通知でクローズします。いずれも `s.Context()` をキャンセルします。 |
| `s.RemoteAddr() net.Addr` / `s.Router() *session.Router` | クライアント本来のリモートアドレスおよびサービスから Domain へのスティッキーバインディング（`Bind`、`Find`、`Delete`、`DeleteAddress`、`Addresses`）。 |
| `s.Set` / `s.Has` / `s.Delete` / `s.Clear` / `s.State` / `s.Restore` | スレッドセーフな KV ストア（`Set` と `Delete` はダーティマーク）と型付きゲッター（`Int`、`Int8`..`Int64`、`Uint`、`Uint8`..`Uint64`、`Float32`、`Float64`、`String`、`Value`）。 |
| `session.FromContext(ctx)` / `MIDFromContext(ctx)` / `RouteFromContext(ctx)` | ハンドラーの `context.Context` から `*Session`、不変リクエスト MID、ルートを取得します。 |
| `session.Connections` / `session.ResetNodeID(id uint64)` | アクティブ接続数トラッカーと分散 Snowflake ID ジェネレーター（廃止された `service` パッケージを置き換え）。 |
| `session.Lifetime` | グローバルライフサイクルフック（`OnClosed`、`OnBound`、`Close`）。 |

### `scheduler`

| シンボル | 説明 |
| --- | --- |
| `scheduler.Run()` / `scheduler.Close()` | Nano のグローバルメインロジック goroutine ループを起動（再起動可能）および停止します。 |
| `scheduler.Global()` / `scheduler.Concurrent()` | グローバルな `IdentifiedScheduler` またはタスクごとに並行実行するステートレスな `Scheduler` を返します。 |
| `scheduler.Post(task)` / `scheduler.PostContext(ctx, task)` / `scheduler.QueueLen()` | グローバルスケジューラーループへクロージャを投入し、待機キュー深度を取得します。 |
| `scheduler.Every(interval, fn)` / `After(delay, fn)` / `Repeat(interval, count, fn)` / `ScheduleCondition(cond, fn)` | グローバルスケジューラー上で動作する繰り返し・ワンショット・回数指定・カスタム条件タイマーを作成します。 |
| `scheduler.NewLane() *Lane` | panic 安全な専用の単一 goroutine 直列レーン（`Schedule`、`After`、`Every`、`QueueLen`、`LaneID`、`Close`、`Closed`）。 |
| `scheduler.NewKeyedQueue[K]() *KeyedQueue[K]` | panic 隔離とアイドルレーン回収を備えたジェネリックなキー単位 FIFO 直列キュー（`Enqueue`、`Submit`、`After`、`Every`、`Lane`、`ActiveKeys`、`Close`）。 |
| `scheduler.Async[T](ctx, fn) *Result[T]` | 非同期処理をレーン外で起動し、`.Await(ctx)`、`.Then(fn)`、`scheduler.ThenMap`、`.Done()`、`scheduler.ReadyResult` を備えた型付き Future を返します。 |
| `scheduler.NewActor[K, S](factory) *Actor[K, S]` | `scheduler.Do`、`Exec`、`Post`、`Delete`、`After`、`Every`、`Lane`、`ActiveKeys`、`Close` を通じて、直列レーン上でキー単位のエンティティ状態 `S` を管理します。 |
| `scheduler.FromContext(ctx)` / `WithScheduler(ctx, s)` / `LaneID(s)` / `LaneIDFromContext(ctx)` | コンテキスト内のアクティブな `Scheduler` およびレーン識別子の取得・付与を行います。 |

### `codec`・`pipeline`・`nanotest`

| パッケージ / シンボル | 説明 |
| --- | --- |
| `codec.Protobuf()` / `codec.JSON()` | `nano.WithCodec` に渡す組み込みのステートレスな `codec.Codec` 実装（`Protobuf()` がデフォルト）。 |
| `pipeline.New()` / `pipeline.HandlerFunc` / `pipeline.Middleware` | `func(ctx context.Context, s *session.Session, msg *pipeline.Message) error` を用いる組み合わせ可能な `Inbound()` / `Outbound()` チャネルおよびアラウンド型ミドルウェア。 |
| `nanotest.NewSession()` / `nanotest.NewNetworkEntity()` | ユニットテスト用のスレッドセーフなインメモリ `*session.Session` と記録用 `*nanotest.NetworkEntity` を作成します。 |
| `nanotest.NewRequestContext(s, mid, route, sched)` | ユニットテストでコンポーネントハンドラーを直接呼び出すための不変リクエスト `context.Context` を構築します。 |
