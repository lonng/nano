---
title: 設定リファレンス
description: "すべての nano.Option、component.Option、session メソッド、scheduler プリミティブの完全 API リファレンス。"
group: reference
order: 10
---

# 設定リファレンス

このリファレンスでは、`nano` パッケージのすべてのサーバーオプション、`component` パッケージのコンポーネント登録オプション、および `session` / `scheduler` の主要ランタイム API を網羅しています。

## サーバーオプション（`nano.Option`）

これらの関数型オプションを `nano.Listen(addr, opts...)` に渡します。

### コアとシリアライズ

| オプション | デフォルト | 説明 |
| --- | --- | --- |
| `WithComponents(c *component.Components)` | 空 | このノードがローカルで提供するコンポーネントを登録します。 |
| `WithSerializer(s serialize.Serializer)` | `protobuf.NewSerializer()` | ハンドラー引数・レスポンス・プッシュ用のペイロードシリアライザー（`serialize/protobuf` または `serialize/json`）。 |
| `WithDictionary(dict map[string]uint16)` | 無効 | 静的ルート圧縮マップ。16 文字の SHA-256 `dictVersion` を自動計算します。 |
| `WithTimerPrecision(d time.Duration)` | `1s` | グローバルスケジューラーのタイマーティック間隔。`1ms` 未満を指定すると panic します。 |
| `WithDebugMode()` | `false` | 内部の接続およびメッセージに関する詳細ログを有効にします。 |
| `WithLogger(l log.Logger)` | 標準 `log` | Nano 内部のロガーを差し替えます。 |

### トランスポートと TLS

| オプション | デフォルト | 説明 |
| --- | --- | --- |
| `WithClientAddr(addr string)` | スタンドアロン時は `addr` | Gate またはスタンドアロンノードにおけるクライアント向け TCP/WebSocket リッスンアドレス。 |
| `WithIsWebsocket(enable bool)` | `false` | 生 TCP の代わりに WebSocket トランスポート（`ws://` または `wss://`）を有効にします。 |
| `WithHybridTransport(enable bool)` | `false` | 単一ポートでの生 TCP + WebSocket 多重化を有効にします。 |
| `WithWSPath(path string)` | `""`（`"/"`） | WebSocket アップグレードを待ち受ける HTTP パス（例: `"/nano"`）。 |
| `WithCheckOriginFunc(fn func(*http.Request) bool)` | すべて許可 | 着信 WebSocket アップグレードリクエストの Origin 検証関数。 |
| `WithTLSConfig(cert, key string)` | 平文 | ネイティブ TCP TLS と WSS リスナーの両方で TLS 1.2+ を有効にします（`WithTSLConfig` は後方互換エイリアスとして維持されています）。 |
| `WithTransport(t cluster.Transport)` | `cluster.TCPTransport` | カスタム `net.Listener` トランスポート（KCP、QUIC、Unix ソケットなど）を差し込みます。 |

### ハンドシェイク・ガバナンス・パフォーマンス

| オプション | デフォルト | 説明 |
| --- | --- | --- |
| `WithHeartbeatInterval(d time.Duration)` | `30s` | クライアントのハートビート ping 間隔（タイムアウトは `2 * d`）およびクラスターメンバーのキープアライブ間隔（`4 * d` で除外）。 |
| `WithHandshakeTimeout(d time.Duration)` | `0`（無効） | 新規 Accept された接続に対して `HandshakeAck` 受信まで適用される読み取りデッドライン。 |
| `WithHandshakeValidator(fn)` | 何もしない | ハンドシェイク完了前に受信したハンドシェイク JSON バイト列を検証します。 |
| `WithHandshakeHandler(fn)` | `nil` | ハンドシェイクバイト列を検証し、任意のカスタム `"user"` オブジェクトまたは `*cluster.HandshakeError`（`500`/`501`）を返します。 |
| `WithMaxConnections(n int64)` | `0`（無制限） | このノードが受け入れる同時クライアント接続数の上限を設定します。 |
| `WithIPFilter(fn func(net.Addr) bool)` | `nil` | `fn` が `false` を返した場合に着信接続を拒否します。 |
| `WithSingleSession(reason ...string)` | 無効 | 同一 UID にバインドされた古いセッションを自動的に Kick します（デフォルトの理由は `"duplicate login"`）。 |
| `WithWriteBacklog(size int)` | `16` | セッションごとの送信チャネル容量。`<= 0` の値は無視されます。 |
| `WithWriteFlushInterval(d time.Duration)` | `0`（即時送信） | `d` 間隔（または 64 KiB 到達時）でフラッシュするセッション単位の TCP 書き込み結合を有効にします。 |

### インターセプター・エラー・オブザーバビリティ

| オプション | デフォルト | 説明 |
| --- | --- | --- |
| `WithPipeline(p pipeline.Pipeline)` | `nil` | インバウンドおよびアウトバウンドのメッセージインターセプターを登録します。 |
| `WithMiddleware(mw ...pipeline.Middleware)` | なし | すべてのローカルコンポーネントハンドラーを包むアラウンド型ミドルウェアを追加します。 |
| `WithErrorHandler(fn)` | エラーをログ出力 | ハンドラーがエラーを返したとき、または panic したときに、ハンドラーのスケジューラー goroutine 上で呼び出されます。 |
| `WithMetrics(m cluster.Metrics)` | `nil` | ライフサイクルおよびレイテンシ計測コールバック（`cluster.MetricsHooks`）を設定します。 |
| `WithHealthAddr(addr string)` | 無効 | `/healthz`、`/readyz`、`/stats` を提供する HTTP サーバーを起動します。 |

### クラスタリングとサービスディスカバリー

| オプション | デフォルト | 説明 |
| --- | --- | --- |
| `WithMaster()` | `false` | このノードを組み込みクラスター Master として構成します。 |
| `WithAdvertiseAddr(addr string, retry ...time.Duration)` | `""`（リトライ `3s`） | Gate および Backend ノードが登録先とする Master サービスアドレス。 |
| `WithLabel(label string)` | `""` | クラスターメタデータおよび `/stats` に公開される人間可読なノードラベル。 |
| `WithNodeId(id uint64)` | OS PID | マルチゲート環境でのセッション ID 生成に用いる一意な Snowflake ノード ID。 |
| `WithCustomerRemoteServiceRoute(fn)` | ランダム選択 | ステートフルシャーディング用の決定論的カスタムバックエンド選択関数。 |
| `WithRPCTimeout(d time.Duration)` | `10s` | ノード間 gRPC 呼び出しのコンテキストデッドライン（`<= 0` でタイムアウト無効）。 |
| `WithGrpcOptions(opts ...grpc.DialOption)` | 平文クレデンシャル | ノード間リンク用のカスタム gRPC ダイヤルオプション（mTLS など）を追加します。 |
| `WithUnregisterCallback(fn)` | `nil` | ピアの登録解除またはタイムアウト時に Master ノード上で呼び出されます。 |
| `WithDiscovery(d cluster.Discovery)` | 組み込み Master | 外部のサービスディスカバリーバックエンド（etcd、Consul、NATS、Kubernetes など）を差し込みます。 |

## コンポーネントオプション（`component.Option`）

これらのオプションを `components.Register(comp, opts...)` に渡します。

| オプション | 説明 |
| --- | --- |
| `component.WithName(name string)` | 構造体型名から自動導出されるデフォルトのサービス名を上書きします。 |
| `component.WithNameFunc(fn func(string) string)` | エクスポートされたハンドラーメソッド名を変換します（例: `strings.ToLower`）。 |
| `component.WithSchedulerName(key string)` | セッション内の `key` に格納された `scheduler.LocalScheduler` へ呼び出しをディスパッチします。 |

## コアランタイム API

### `*session.Session`

| メソッド | 説明 |
| --- | --- |
| `ID() int64` / `UID() int64` | Snowflake セッション ID およびバインド済みアプリケーションユーザー ID を返します。 |
| `Bind(uid int64) error` | 正の UID をセッションにバインドし、`session.Lifetime.OnBound`（および有効時は `WithSingleSession` による追い出し）を発火します。 |
| `Response(v any) error` / `ResponseMID(mid uint64, v any) error` | 現在または明示的にキャプチャしたリクエストメッセージ ID に対してレスポンスを送信します。 |
| `Push(route string, v any) error` | サーバー主導のイベントをクライアントへプッシュします。 |
| `Call(ctx, route, req, resp) error` | ローカルまたはリモートサービスに対して型付きレスポンスデコード付きの同期セッションスコープ RPC を呼び出します。 |
| `RPC(route string, v any) error` | リモートサービスへファイア・アンド・フォーゲット型のセッションスコープ通知を送信し、ルーティング／トランスポートエラーを返します。 |
| `Sync() error` | バックエンドノードから接続元の Gate ノードへ、バインド済み UID とセッション KV 状態を同期します。 |
| `Kick(reason string) error` | プロトコルレベルの `packet.Kick` 通知を送信してクライアント接続を閉じます。 |
| `Close()` | `Kick` フレームを送信せずにセッションを閉じます。 |
| `RemoteAddr() net.Addr` | クライアントの本来のリモートアドレスを返します（バックエンドノード上でも保持されます）。 |
| `Router() *session.Router` | サービスからバックエンドへのスティッキーバインディング操作（`Bind`、`Find`、`Delete`、`DeleteAddress`、`Addresses`）を公開します。 |
| `Set` / `Remove` / `Clear` / `State` / `Restore` | スレッドセーフな型付き KV ストレージ（`Int`、`Int64`、`String`、`Bool`、`Float64`、`Value` など）。 |

### `scheduler`

| シンボル | 説明 |
| --- | --- |
| `scheduler.PushTask(task)` | Nano の単一メインロジック goroutine へクロージャを投入します。 |
| `scheduler.QueueLen() int` | グローバルスケジューラーキューの現在の待機タスク数を返します。 |
| `scheduler.NewTimer(interval, fn)` / `NewAfterTimer(delay, fn)` | スケジューラー goroutine 上で実行される繰り返しタイマーまたはワンショットタイマーを作成します。 |
| `scheduler.LocalScheduler` | ルーム単位・エンティティ単位の並列実行を実現するためのインターフェース（`Schedule(Task)`）。 |
| `scheduler.NewKeyedQueue[K]()` | `Enqueue`、`EnqueueContext`、panic 隔離、アイドルレーン回収を備えたジェネリックなキー単位 FIFO 直列キュー。 |
