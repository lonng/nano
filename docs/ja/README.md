# Nano

[![CI][ci-badge]][ci-url]
[![Go Reference][pkg-badge]][pkg-url]
[![Go Report Card][report-badge]][report-url]
[![Website][site-badge]][site-url]
[![License: MIT][license-badge]][license-url]

[English](../../README.md) | [简体中文](../zh-CN/README.md) | [繁體中文](../zh-TW/README.md) | **日本語** | [한국어](../ko/README.md) | [Español](../es/README.md)

[ci-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml/badge.svg?branch=main
[ci-url]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml
[pkg-badge]: https://pkg.go.dev/badge/github.com/nano-ecosystem/nano.svg
[pkg-url]: https://pkg.go.dev/github.com/nano-ecosystem/nano
[report-badge]: https://goreportcard.com/badge/github.com/nano-ecosystem/nano
[report-url]: https://goreportcard.com/report/github.com/nano-ecosystem/nano
[site-badge]: https://img.shields.io/badge/docs-nanogg.dev-0d9488.svg
[site-url]: https://nanogg.dev
[license-badge]: https://img.shields.io/badge/license-MIT-blue.svg
[license-url]: ../../LICENSE

Nano は、Go 向けの軽量かつ高性能なゲームサーバーネットワーキングフレームワークです。クリーンなコンポーネントアーキテクチャ、コンパクトなバイナリワイヤプロトコル、自然に安全なコードを書ける（Pit-of-Success）コンポーネント単位の並行処理モデル、そして組み込みの gRPC クラスタリングを備えており、定型的なネットワーク処理に煩わされることなくゲームプレイやアプリケーションロジックの開発に集中できます。

完全なドキュメントはオンラインの **[nanogg.dev](https://nanogg.dev)**、または本リポジトリの [`docs/`](./get_started.md) にて 6 言語で公開しています。

Nano は、リアルタイムマルチプレイヤーゲーム、ソーシャルゲーム、モバイルゲームのバックエンド、あらゆる規模のインタラクティブな WebSocket サービスに最適です。

コミュニティへの参加は [Discord](https://discord.gg/eHEDrBH5PV) または [Reddit](https://www.reddit.com/r/nanolabs/) からどうぞ。

## 主な機能

- **コンポーネントベースのアーキテクチャ**: ライフサイクルフック（`Init`、`AfterInit`、`BeforeShutdown`、`Shutdown`）、同一レーンでの切断クリーンアップ（`component.SessionCloser`）、コンテキスト対応のアラウンド型ミドルウェア（`WithMiddleware`）、統一エラーハンドリング（`WithErrorHandler`）、正規の 3 引数リフレクションによる自動ルート検出を備え、再利用可能なコンポーネント単位でハンドラーを整理できます。
- **Pit-of-Success な並行処理と 4 層スケジューリング**: デフォルトでは再起動可能な単一のメインロジック goroutine（`scheduler.Global()`）上でハンドラーを逐次実行し、ゲームロジック内のロック競合を排除します。スケールが必要なコンポーネントでは、専用レーン（`component.WithDedicatedScheduler()`）、キー単位の直列レーン（`component.WithKeyedScheduler`、`WithUIDScheduler`、`WithSessionScheduler`）、あるいはステートレス並列実行（`component.WithConcurrent()`）を選択でき、その基盤を `scheduler.Async`/`Result`、`scheduler.KeyedQueue[K]`、`scheduler.Actor[K, S]` が支えます。
- **柔軟なトランスポートと接続ガバナンス**: 生 TCP（平文・`WithTLS` による TLS）、WebSocket（`WithWebSocket`）、単一ポートでの TCP+WebSocket 多重化（`WithHybridTransport`）、プラガブルな `cluster.Transport`（KCP/QUIC 対応）、接続数制限（`WithMaxConnections`）、ハンドシェイクタイムアウト、IP フィルタリングを標準サポートしています。
- **Unified Node Architecture と組み込みクラスタリング**: すべての役割を RPC ゼロの単一 **Unified** プロセス内で実行することも、gRPC 経由で **Seed**（またはプラガブルな `cluster.Discovery`）、**Edge**、**Domain** ノードへ水平スケールすることもできます。ロケーション透過な `s.Call`、ファイア・アンド・フォーゲットの `s.Notify`、自動ダーティセッション同期（`s.SyncIfDirty` / `s.Sync`）、スティッキーセッションルーティング、クロスエッジ一括プッシュ、サーバー主導の切断（`s.Kick`）を備えています。
- **公式 CLI（`nano`）**: Cobra（`spf13/cobra`）ベースでシェル補完も内蔵。Unified／クラスタープロジェクトのスキャフォールド（`nano init`）、コンポーネントやノードの生成（`nano add`）、`/readyz` 待機とホットリロード付きのローカルマルチノード起動（`nano dev`）、リアルタイム `/stats` 検査（`nano stats`）をサポートします。
- **プラガブルなコーデック、パイプライン、オブザーバビリティ**: `nano.WithCodec` による Protocol Buffers（`codec.Protobuf()`、デフォルト）と JSON（`codec.JSON()`）、バージョン管理対応のルート辞書圧縮、結合マルチキャスト／ブロードキャスト向けセッショングループ、コンテキスト対応のインバウンド／アウトバウンドパイプライン、メトリクスフック（`WithMetrics`）、`/healthz`・`/readyz`・`/stats` プローブ（`WithHealthAddr`）を標準搭載しています。

## アーキテクチャ概要

Nano は、トランスポートフレーミング、メッセージパイプライン、コンポーネント単位のスケジューリング、そしてオプションの gRPC クラスタールーティングを明確に分離しています。

![Nano アーキテクチャ](../../media/architecture.svg)

Nano サーバーは 1 つ以上の[コンポーネント](./get_started.md#コンポーネント)で構成されます。各コンポーネントは `<Component>.<Handler>` 形式のルートでアドレス指定されるハンドラーメソッドを公開します。クライアントからリクエストまたは通知が届くと、Nano はパケットをデコードし、インバウンドパイプラインフックを実行したうえで、設定された `codec.Codec` でペイロードをアンマーシャルし、対象コンポーネントのスケジューラーレーンへディスパッチするか gRPC 経由でリモート Domain ノードへ転送します。

ハンドラーは正規の 3 引数 Go シグネチャを使用します：

- `ctx context.Context`: `*session.Session`、不変のリクエストメッセージ ID（`session.MIDFromContext`）、ルート（`session.RouteFromContext`）、およびアクティブな `scheduler.Scheduler` を保持し、セッションが閉じると自動的にキャンセルされます。
- `s *session.Session`: 接続中のクライアントを表し、スレッドセーフな接続ごとの状態を保持します。
- `req *PayloadType` または `raw []byte`: デシリアライズ済みのリクエストペイロード、または生のワイヤバイト列。

ハンドラーから `(*Resp, error)` を返すと `ctx` 内の不変メッセージ ID を使って自動的に返信され、明示的に返信したい場合は `s.Respond(ctx, payload)` を呼び出します。サーバー主導のイベントは `s.Push("eventName", payload)` でプッシュでき、ローカルまたはリモートサービスは `s.Call(ctx, "Service.Method", req, &resp)` や `s.Notify("Service.Method", payload)` で透過的に呼び出せます。クライアントの切断は `s.Kick("reason")` で適切に行えます。

## 動作要件

- Go 1.26 以降

## インストール

Go ライブラリをインストールします：

```bash
go get github.com/nano-ecosystem/nano
```

必要に応じて、プロジェクトのスキャフォールド、ローカルマルチノードクラスターのオーケストレーション（`nano dev`）、リアルタイム `/stats` 検査（`nano stats`）を行う公式 `nano` CLI もインストールできます：

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano init --template cluster --module github.com/acme/mygame mygame
cd mygame && go mod tidy && nano dev
```

すべてのコマンド（`init`、`add`、`dev`、`stats`、`proto`、`template`、`doctor`）については [Nano CLI ガイド](./cli.md) をご覧ください。

## クイックスタート

```go
package main

import (
	"context"
	"net/http"
	"strings"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/session"
)

type (
	Room struct {
		component.Base
		group *nano.Group
	}

	UserMessage struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	}

	JoinResponse struct {
		Code   int    `json:"code"`
		Result string `json:"result"`
	}
)

func NewRoom() *Room {
	return &Room{group: nano.NewGroup("room")}
}

// OnSessionClosed はクライアント切断時に Room 自身のスケジューラーレーン上で実行されます。
func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}

func (r *Room) Join(_ context.Context, s *session.Session, _ []byte) (*JoinResponse, error) {
	if err := s.Bind(s.ID()); err != nil {
		return nil, err
	}
	if err := r.group.Add(s); err != nil {
		return nil, err
	}
	return &JoinResponse{Result: "success"}, nil
}

func (r *Room) Message(_ context.Context, _ *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

func main() {
	nano.Listen(":3250",
		nano.WithWebSocket(),
		nano.WithWSPath("/nano"),
		nano.WithCheckOrigin(func(_ *http.Request) bool { return true }),
		nano.WithCodec(codec.JSON()),
		nano.WithComponent(
			NewRoom(),
			component.WithName("room"),
			component.WithNameFunc(strings.ToLower),
		),
	)
}
```

### 非同期処理の扱い方

データベースクエリや外部 HTTP 呼び出しといったブロッキング I/O は、直列スケジューラーレーンの外で実行します。`scheduler.Async` で非同期処理を起動し、`.Then(...)` で**呼び出し元と完全に同じスケジューラーレーン**に復帰できます。手動の goroutine 管理、ミューテックス、MID の控えは一切不要です。

```go
func (m *PlayerManager) Login(ctx context.Context, s *session.Session, req *LoginRequest) error {
	scheduler.Async(ctx, func(ctx context.Context) (*Player, error) {
		return db.QueryPlayer(ctx, req.PlayerID)
	}).Then(func(player *Player, err error) error {
		if err != nil {
			return err // このレーン上の nano.WithErrorHandler へ自動的に渡されます
		}
		m.players[player.ID] = player
		return s.Respond(ctx, &LoginResponse{Player: player})
	})
	return nil
}
```

### 分散クラスタリング

Nano は **Unified Node Architecture**（`Unified`、`Seed`、`Edge`、`Domain`）を実装しています。単一の Unified プロセスから始めて、コンポーネントハンドラーを書き換えることなく、ステートフルな **Edge** イングレスノードと **Domain** サービスノードを gRPC 越しに分離して水平スケールできます。`s.Call` はローカルのレーン上へのディスパッチとリモートへの gRPC 転送を透過的に切り替え、セッションの変更はハンドラー復帰時に自動的に Edge へ同期されます。

すぐに実行できる構成例については、[分散チャットクラスターサンプル](../../examples/cluster)および[カスタムリモートサービスルーティングサンプル](../../examples/customroute)をご覧ください。

## パッケージ構成

| パッケージ | 責務 |
| --- | --- |
| `nano` | サーバーのエントリポイント（`Listen`、`Shutdown`）、関数型 `Option`、`Logger`、セッション `Group` |
| `cluster` | クラスター `Node` のライフサイクル、TCP/WebSocket/Hybrid ハンドラー、gRPC メンバーシップ、接続プール |
| `component` | コンポーネントのライフサイクル（`Base`、`SessionCloser`）、`Registry`、4 層スケジューラーオプション、ハンドラー検出 |
| `session` | クライアントセッションの状態管理、UID バインド、不変リクエストコンテキスト、自動ダーティ同期、Snowflake `Connections`、スティッキールーター、切断フック |
| `scheduler` | 再起動可能なグローバルスケジューラー（`Run`、`Post`）、タイマー（`Every`、`After`、`Repeat`、`ScheduleCondition`）、`Lane`、`KeyedQueue[K]`、`Actor[K, S]`、`Async`/`Result` |
| `pipeline` | コンテキスト対応の組み合わせ可能なインバウンド／アウトバウンドインターセプター（`HandlerFunc`）とアラウンド型 `Middleware` |
| `codec` | 組み込みの `Protobuf()`（デフォルト）および `JSON()` 実装を備えたプラガブルな `Codec` インターフェース |
| `nanotest` | ハンドラーのユニットテスト向けのスレッドセーフなインメモリ `NetworkEntity`、`NewSession`、`NewRequestContext` |
| `cmd/nano` | Cobra ベースの公式 `nano` CLI（`init`、`add`、`dev`、`stats`、`proto`、`template`、`doctor`、`completion`） |

## ドキュメント

インタラクティブなドキュメントサイト **[nanogg.dev](https://nanogg.dev)** を閲覧するか、リポジトリ内の各ガイドを直接お読みください。

| ガイド | 内容 |
| --- | --- |
| [はじめに（Getting Started）](./get_started.md) | コア概念、3 引数ハンドラー、コンポーネント、セッション、グループ、チャットサーバー構築チュートリアル |
| [Nano CLI](./cli.md) | プロジェクト生成（`init`）、ジェネレーター（`add`）、ローカルクラスターオーケストレーター（`dev`）、`stats`、`doctor` |
| [設計パターン](./design_patterns.md) | Pit-of-Success 並行処理、4 層スケジューリング、`Async`/`Result`、`Actor`、`SessionCloser`、ロケーション透過な `s.Call` |
| [通信プロトコル](./communication_protocol.md) | パケットフレーミング、ハンドシェイクネゴシエーション（`user`、`500`/`501`、`dictVersion`）、ハートビート、`Kick` |
| [ルート圧縮](./route_compression.md) | 2 バイト辞書ルートコードと SHA-256 `dictVersion` による再接続キャッシュ |
| [分散クラスタリング](./clustering.md) | Unified Node Architecture（`Unified`/`Seed`/`Edge`/`Domain`）、自動ダーティ同期、`Session.Call`、カスタムシャーディング、バッチプッシュ、`Discovery` |
| [トランスポートとセキュリティ](./transports_and_security.md) | TCP、ネイティブ TCP TLS 1.2+、WS/WSS、Hybrid TCP+WS、カスタム `Transport`、接続ガバナンス、`SingleSession` |
| [オブザーバビリティと運用](./observability_and_operations.md) | `MetricsHooks`、`/healthz`・`/readyz`・`/stats`、Kubernetes デプロイ、グレースフルシャットダウン、E2E テスト |
| [設定リファレンス](./configuration_reference.md) | すべての `nano.Option`、`component.Option`、`session`、`scheduler`、`codec`、`pipeline`、`nanotest` API の完全リファレンス |
| [API リファレンス (pkg.go.dev)](https://pkg.go.dev/github.com/nano-ecosystem/nano) | 自動生成された Go パッケージドキュメント |

## クライアント SDK とサンプル

### クライアント SDK

- **JavaScript**: [nano-websocket-client](https://github.com/nano-ecosystem/nano-websocket-client), [nano-egret-client](https://github.com/nano-ecosystem/nano-egret-client)
- **TypeScript / Cocos Creator**: [nano-client-ts](https://github.com/adoontheway/nano-client-ts)

### エコシステムとサードパーティプラグイン

公式のサードパーティプラグインや外部連携（etcd / Consul / NATS / Kubernetes 向け `cluster.Discovery` バックエンド、KCP / QUIC などのカスタム `cluster.Transport` アダプター、Prometheus / OpenTelemetry 向け `cluster.Metrics` エクスポーター、カスタムコーデック）およびクライアント SDK は **[Nano Ecosystem](https://github.com/nano-ecosystem)** 組織でメンテナンスされており、コアライブラリ `github.com/nano-ecosystem/nano` の軽量性と最小依存性を保っています。

### サンプル集

- [WebSocket チャットルーム](../../examples/demo/chat) — 約 100 行の Go コードで実装した完全なチャットサーバー
- [Tadpole デモ](../../examples/demo/tadpole) — ブラウザ向けリアルタイムマルチプレイヤーデモ
- [分散クラスターチャット](../../examples/cluster) — Seed、Edge、Chat Domain サービスによるマルチノード構成
- [カスタムリモートサービスルーティング](../../examples/customroute) — カスタム Domain シャード選択
- [Nano 麻雀サーバー](https://github.com/nano-ecosystem/nanoserver) — 実践的なマルチプレイヤーゲームサーバー実装

## 開発

### テストの実行

```bash
make test
# または直接実行:
go test -v -race -count=1 ./...
```

### コンテナ化されたエンドツーエンド（E2E）テスト

Nano は [`tests/e2e`](../../tests/e2e/README.md) にマルチトポロジー対応のコンテナ化 E2E テストスイートを備えています。Unified の TCP/TLS/Hybrid トランスポート、マルチノードシャードクラスター、`examples/cluster`、コンテナ障害注入カオステスト、並行負荷テストを網羅しています。

```bash
make e2e-unified-tcp-tls
make e2e-cluster-sharded
make e2e-chaos
# すべてのトポロジーを順次実行する場合:
make e2e
```

### リントとフォーマット

```bash
make vet
make lint
```

### Protocol Buffers の再生成

Protocol Buffers コンパイラと Go プラグインをインストールします。

```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
```

その後、次のコマンドでクラスター用 gRPC 定義を再生成します。

```bash
make proto
```

### ベンチマーク

```bash
make bench
# または直接実行:
go test -v -tags benchmark ./benchmark/io
```

## AI・エージェント対応

Nano はフレームワークを利用するアプリケーション開発者とリポジトリへのコントリビューターの双方に向けて、AI エージェントフレンドリーな構成を備えています：

- **リポジトリ指針**：[AGENTS.md](../../AGENTS.md)（[CLAUDE.md](../../CLAUDE.md) から自動読み込みされ、[.github/copilot-instructions.md](../../.github/copilot-instructions.md) とも整合）
- **Agent Skills（`skills/`）**：[スキルカタログ](../../skills/README.md) を参照するか `npx skills add nano-ecosystem/nano` で導入できます（Nano アプリ・クラスター開発から、PR・Issue 作成、E2E テスト、6 言語ドキュメント同期まで網羅）
- **機械可読エンドポイント**：[nanogg.dev/llms.txt](https://nanogg.dev/llms.txt)、[nanogg.dev/agents.md](https://nanogg.dev/agents.md)、[nanogg.dev/skills.json](https://nanogg.dev/skills.json)

## コントリビュート

コントリビューションを歓迎します！プルリクエストを作成する前に [CONTRIBUTING.md](../../CONTRIBUTING.md) をお読みください。

## ライセンス

Nano は [MIT ライセンス](../../LICENSE) のもとで公開されています。
