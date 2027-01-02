# Nano

[![Release][release-badge]][release-url]
[![Go Version][goversion-badge]][goversion-url]
[![Go Reference][pkg-badge]][pkg-url]
[![Website][site-badge]][site-url]
[![Agent Skills][skills-badge]][skills-url]
[![License: MIT][license-badge]][license-url]

[![Go CI][ci-badge]][ci-url]
[![E2E Unified][e2e-unified-badge]][e2e-unified-url]
[![E2E Cluster][e2e-cluster-badge]][e2e-cluster-url]
[![E2E Resilience][e2e-resilience-badge]][e2e-resilience-url]
[![Coverage][coverage-badge]][coverage-url]
[![OpenSSF Scorecard][scorecard-badge]][scorecard-url]
[![Discord][discord-badge]][discord-url]

[English](../../README.md) | [简体中文](../zh-CN/README.md) | [繁體中文](../zh-TW/README.md) | **日本語** | [한국어](../ko/README.md) | [Español](../es/README.md)

[release-badge]: https://img.shields.io/github/v/release/nano-ecosystem/nano?sort=semver
[release-url]: https://github.com/nano-ecosystem/nano/releases/latest
[goversion-badge]: https://img.shields.io/github/go-mod/go-version/nano-ecosystem/nano
[goversion-url]: ../../go.mod
[pkg-badge]: https://pkg.go.dev/badge/github.com/nano-ecosystem/nano.svg
[pkg-url]: https://pkg.go.dev/github.com/nano-ecosystem/nano
[site-badge]: https://img.shields.io/badge/docs-nanogg.dev-0d9488.svg
[site-url]: https://nanogg.dev
[skills-badge]: https://img.shields.io/badge/AI-Agent_Skills-0d9488.svg
[skills-url]: https://nanogg.dev/skills.json
[license-badge]: https://img.shields.io/badge/license-MIT-blue.svg
[license-url]: ../../LICENSE
[ci-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml/badge.svg?branch=main
[ci-url]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml
[e2e-unified-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-unified.yml/badge.svg?branch=main
[e2e-unified-url]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-unified.yml
[e2e-cluster-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-cluster.yml/badge.svg?branch=main
[e2e-cluster-url]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-cluster.yml
[e2e-resilience-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-resilience.yml/badge.svg?branch=main
[e2e-resilience-url]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-resilience.yml
[coverage-badge]: https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/nano-ecosystem/nano/badges/coverage.json
[coverage-url]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml
[scorecard-badge]: https://api.scorecard.dev/projects/github.com/nano-ecosystem/nano/badge
[scorecard-url]: https://scorecard.dev/viewer/?uri=github.com/nano-ecosystem/nano
[discord-badge]: https://img.shields.io/badge/Discord-community-5865F2.svg?logo=discord&logoColor=white
[discord-url]: https://discord.gg/eHEDrBH5PV

Nano は、Go 向けの軽量かつ高性能なゲームサーバーネットワーキングフレームワークです。公式の開発者 CLI（`nano`）、クリーンなコンポーネントモデル、コンパクトなバイナリワイヤフレーミング、自然に安全なコードを書ける（Pit-of-Success）コンポーネント単位の並行処理、そして組み込みの gRPC クラスタリングを統合しており、ゼロから数秒で単一プロセスまたはマルチノードのゲームサーバーを立ち上げられます。

完全なドキュメントはオンラインの **[nanogg.dev](https://nanogg.dev)**、または本リポジトリの [`docs/`](./get_started.md) にて 6 言語で公開しています。

コミュニティへの参加は [Discord](https://discord.gg/eHEDrBH5PV) または [Reddit](https://www.reddit.com/r/nanolabs/) からどうぞ。

## 動作要件

- Go 1.26 以降

## `nano` CLI によるクイックスタート

### 1. `nano` CLI をインストール

Go でインストールします：

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
```

または、[GitHub Releases](https://github.com/nano-ecosystem/nano/releases) から macOS・Linux・Windows 向けのビルド済みバイナリをダウンロードしてください。次のコマンドで環境を確認できます：

```bash
nano doctor
```

### 2. テンプレートからプロジェクトを初期化

`nano.yaml`、スターターコンポーネント、ユニットテストを含む実行可能なプロジェクトを生成します：

```bash
# 単一プロセスの Unified サーバー（デフォルト — 1 ポートで TCP + WebSocket に対応）
nano init mygame

# 分散 Seed + Edge + Domain クラスター構成
nano init mygame -t cluster -m github.com/acme/mygame

# ブラウザ UI 付きのインタラクティブな WebSocket チャットサーバー
nano init mygame -t ws-chat
```

### 3. `nano dev` で開発を開始

```bash
cd mygame
go mod tidy
nano dev
```

`nano dev` は `nano.yaml` を読み込み、依存関係順（`seed` → `domain` → `edge` / `unified`）に全ノードを起動して `NANO_SEED_ADDR` を注入し、`/readyz` ヘルスプローブの通過を待機します。また、`.go` ファイルを編集すると該当ノードを自動で再ビルド＆再起動します。

### 4. トポロジーの拡張とリアルタイム監視

```bash
# 新しいコンポーネントと nanotest ユニットテストを生成
nano add component Match

# 新しい Domain ノードを追加し、nano.yaml に登録
nano add node match -r domain

# 全ノードの /healthz、/readyz、ロール、/stats をリアルタイム監視
nano stats --watch
```

すべてのコマンド（`init`、`add`、`dev`、`stats`、`proto`、`template`、`doctor`、`completion`）については [Nano CLI ガイド](./cli.md) をご覧ください。

> **Nano を Go ライブラリとして直接利用する場合**は、既存のモジュールに `go get github.com/nano-ecosystem/nano` で追加してください。

## コンポーネントの作成

`nano init` でサーバーの雛形を生成したら、あとはコンポーネントのロジックだけに集中できます。ハンドラーは正規の 3 引数 Go シグネチャを採用しており、`(*Resp, error)` を返すだけで `ctx` に保持された不変のリクエストメッセージ ID を使って自動的に返信されます。また、`OnSessionClosed` はロック不要でコンポーネント自身のスケジューラーレーン上で実行されます：

```go
type Room struct {
	component.Base
	group *nano.Group
}

func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}

func (r *Room) Join(_ context.Context, s *session.Session, _ []byte) (*JoinResp, error) {
	if err := s.Bind(s.ID()); err != nil {
		return nil, err
	}
	if err := r.group.Add(s); err != nil {
		return nil, err
	}
	return &JoinResp{Members: r.group.Count()}, nil
}
```

### 非同期 I/O とロケーション透過な呼び出し

DB クエリや外部 HTTP などのブロッキング I/O は `scheduler.Async` で直列レーンの外へ逃がします。`.Then(...)` は手動のミューテックスや MID 管理なしに**呼び出し元と完全に同じスケジューラーレーン**上で再開します。別コンポーネントの呼び出しには `s.Call(ctx, "Service.Method", req, &resp)` を使用します。Unified モードではローカルの同一レーンへディスパッチされ、分散クラスターでは gRPC 経由で透過的に転送されます：

```go
func (m *PlayerManager) Login(ctx context.Context, s *session.Session, req *LoginReq) error {
	scheduler.Async(ctx, func(ctx context.Context) (*Player, error) {
		return db.QueryPlayer(ctx, req.PlayerID)
	}).Then(func(player *Player, err error) error {
		if err != nil {
			return err // このレーン上の nano.WithErrorHandler へ自動的に渡されます
		}
		m.players[player.ID] = player
		return s.Respond(ctx, &LoginResp{Player: player})
	})
	return nil
}
```

## 主な機能

- **CLI ファーストの開発ワークフロー（`nano`）**: Cobra（`spf13/cobra`）ベースでシェル補完も内蔵。Unified／クラスタープロジェクトのスキャフォールド（`nano init`）、コンポーネントやノードの生成（`nano add`）、`/readyz` ゲートとホットリロード付きのローカルマルチノード起動（`nano dev`）、リアルタイム `/stats` 検査（`nano stats`）をサポートします。
- **コンポーネントベースのアーキテクチャ**: ライフサイクルフック（`Init`、`AfterInit`、`BeforeShutdown`、`Shutdown`）、同一レーンでの切断クリーンアップ（`component.SessionCloser`）、コンテキスト対応のアラウンド型ミドルウェア（`WithMiddleware`）、統一エラーハンドリング（`WithErrorHandler`）、正規の 3 引数リフレクションによる自動ルート検出を備え、再利用可能なコンポーネント単位でハンドラーを整理できます。
- **Pit-of-Success な並行処理と 4 層スケジューリング**: デフォルトでは再起動可能な単一のメインロジック goroutine（`scheduler.Global()`）上でハンドラーを逐次実行し、ゲームロジック内のロック競合を排除します。スケールが必要なコンポーネントでは、専用レーン（`component.WithDedicatedScheduler()`）、キー単位の直列レーン（`component.WithKeyedScheduler`、`WithUIDScheduler`、`WithSessionScheduler`）、あるいはステートレス並列実行（`component.WithConcurrent()`）を選択でき、その基盤を `scheduler.Async`/`Result`、`scheduler.KeyedQueue[K]`、`scheduler.Actor[K, S]` が支えます。
- **柔軟なトランスポートと接続ガバナンス**: 生 TCP（平文・`WithTLS` による TLS）、WebSocket（`WithWebSocket`）、単一ポートでの TCP+WebSocket 多重化（`WithHybridTransport`）、プラガブルな `cluster.Transport`（KCP/QUIC 対応）、接続数制限（`WithMaxConnections`）、ハンドシェイクタイムアウト、IP フィルタリングを標準サポートしています。
- **Unified Node Architecture と組み込みクラスタリング**: すべての役割を RPC ゼロの単一 **Unified** プロセス内で実行することも、gRPC 経由で **Seed**（またはプラガブルな `cluster.Discovery`）、**Edge**、**Domain** ノードへ水平スケールすることもできます。ロケーション透過な `s.Call`、ファイア・アンド・フォーゲットの `s.Notify`、自動ダーティセッション同期（`s.SyncIfDirty` / `s.Sync`）、スティッキーセッションルーティング、クロスエッジ一括プッシュ、サーバー主導の切断（`s.Kick`）を備えています。
- **プラガブルなコーデック、パイプライン、オブザーバビリティ**: `nano.WithCodec` による Protocol Buffers（`codec.Protobuf()`、デフォルト）と JSON（`codec.JSON()`）、バージョン管理対応のルート辞書圧縮、結合マルチキャスト／ブロードキャスト向けセッショングループ、コンテキスト対応のインバウンド／アウトバウンドパイプライン、メトリクスフック（`WithMetrics`）、`/healthz`・`/readyz`・`/stats` プローブ（`WithHealthAddr`）を標準搭載しています。

## アーキテクチャ概要

Nano は、トランスポートフレーミング、メッセージパイプライン、コンポーネント単位のスケジューリング、そしてオプションの gRPC クラスタールーティングを明確に分離しています。

![Nano アーキテクチャ](../../media/architecture.svg)

Nano サーバーは 1 つ以上の[コンポーネント](./get_started.md#コンポーネント)で構成されます。各コンポーネントは `<Component>.<Handler>` 形式のルートでアドレス指定されるハンドラーメソッドを公開します。クライアントからリクエストまたは通知が届くと、Nano はパケットをデコードし、インバウンドパイプラインフックを実行したうえで、設定された `codec.Codec` でペイロードをアンマーシャルし、対象コンポーネントのスケジューラーレーンへディスパッチするか gRPC 経由でリモート Domain ノードへ転送します。

すぐに実行できるクラスター構成例については、[分散チャットクラスターサンプル](../../examples/cluster)および[カスタムリモートルーティングサンプル](../../examples/customroute)をご覧ください。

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

| 言語 / ランタイム | リポジトリ | トランスポート | ステータス |
| --- | --- | --- | --- |
| **Go** | [nano-client-go](https://github.com/nano-ecosystem/nano-client-go) | TCP, TLS 1.2+, WS/WSS | [![CI](https://github.com/nano-ecosystem/nano-client-go/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-go/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-go?sort=semver)](https://github.com/nano-ecosystem/nano-client-go/releases/latest) |
| **TypeScript / JavaScript**（ブラウザ・Node.js・Bun・Cocos・WeChat） | [nano-client-ts](https://github.com/nano-ecosystem/nano-client-ts) | WebSocket / WSS | [![CI](https://github.com/nano-ecosystem/nano-client-ts/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-ts/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-ts?sort=semver)](https://github.com/nano-ecosystem/nano-client-ts/releases/latest) |
| **Python**（`asyncio`、3.10+、外部依存なし） | [nano-client-python](https://github.com/nano-ecosystem/nano-client-python) | TCP, TLS, WebSocket | [![CI](https://github.com/nano-ecosystem/nano-client-python/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-python/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-python?sort=semver)](https://github.com/nano-ecosystem/nano-client-python/releases/latest) |
| **C# / .NET・Unity**（UPM） | [nano-client-csharp](https://github.com/nano-ecosystem/nano-client-csharp) | TCP, TLS, WebSocket | [![CI](https://github.com/nano-ecosystem/nano-client-csharp/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-csharp/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-csharp?sort=semver)](https://github.com/nano-ecosystem/nano-client-csharp/releases/latest) |
| **Rust**（`tokio` 非同期） | [nano-client-rust](https://github.com/nano-ecosystem/nano-client-rust) | TCP | [![CI](https://github.com/nano-ecosystem/nano-client-rust/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-rust/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-rust?sort=semver)](https://github.com/nano-ecosystem/nano-client-rust/releases/latest) |

レガシー JavaScript SDK: [nano-websocket-client](https://github.com/nano-ecosystem/nano-websocket-client), [nano-egret-client](https://github.com/nano-ecosystem/nano-egret-client)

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
# または従来のネットワーク I/O ベンチマーク:
make bench-io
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
