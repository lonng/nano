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

Nano は、Go 向けの軽量かつ高性能なゲームサーバーネットワーキングフレームワークです。クリーンなコンポーネントアーキテクチャ、コンパクトなバイナリワイヤプロトコル、単一 goroutine によるロジックスケジューリング、そして組み込みの gRPC クラスタリングを備えており、定型的なネットワーク処理に煩わされることなくゲームプレイやアプリケーションロジックの開発に集中できます。

完全なドキュメントはオンラインの **[nanogg.dev](https://nanogg.dev)**、または本リポジトリの [`docs/`](./get_started.md) にて 6 言語で公開しています。

Nano は、リアルタイムマルチプレイヤーゲーム、ソーシャルゲーム、モバイルゲームのバックエンド、あらゆる規模のインタラクティブな WebSocket サービスに最適です。

コミュニティへの参加は [Discord](https://discord.gg/eHEDrBH5PV) または [Reddit](https://www.reddit.com/r/nanolabs/) からどうぞ。

## 主な機能

- **コンポーネントベースのアーキテクチャ**: ライフサイクルフック（`Init`、`AfterInit`、`BeforeShutdown`、`Shutdown`）、アラウンド型のミドルウェア（`WithMiddleware`）、統一エラーハンドリング（`WithErrorHandler`）、リフレクションによる自動ルート検出を備え、再利用可能なコンポーネント単位でハンドラーを整理できます。
- **逐次ロジックスケジューリング**: デフォルトではすべてのハンドラーとタイマーを単一のメインロジック goroutine 上で逐次実行し、ゲームロジック内のロック競合を排除します。並列処理が必要なワークロード向けには、コンポーネント単位の `scheduler.LocalScheduler` ルーティングや `scheduler.KeyedQueue` も選択できます。
- **柔軟なトランスポートと接続ガバナンス**: 生 TCP（平文・TLS）、WebSocket（WS/WSS）、単一ポートでの TCP+WebSocket 多重化（`WithHybridTransport`）、プラガブルな `cluster.Transport`（KCP/QUIC 対応）、接続数制限（`WithMaxConnections`）、ハンドシェイクタイムアウト、IP フィルタリングを標準サポートしています。
- **Unified Node Architecture と組み込みクラスタリング**: すべての役割を RPC ゼロの単一 **Unified** プロセス内で実行することも、gRPC 経由で **Seed**（またはプラガブルな `cluster.Discovery`）、**Edge**、**Domain** ノードへ水平スケールすることもできます。スティッキーセッションルーティング、セッション同期（`s.Sync`）、セッションスコープのリクエスト・レスポンス型 RPC（`s.Call`）、クロスエッジ一括プッシュ、サーバー主導の切断（`s.Kick`）を備えています。
- **公式 CLI（`nano`）**: Cobra（`spf13/cobra`）ベースでシェル補完も内蔵。Unified／クラスタープロジェクトのスキャフォールド（`nano init`）、コンポーネントやノードの生成（`nano add`）、`/readyz` 待機とホットリロード付きのローカルマルチノード起動（`nano dev`）、リアルタイム `/stats` 検査（`nano stats`）をサポートします。
- **プラガブルなシリアライズ、パイプライン、オブザーバビリティ**: Protocol Buffers（デフォルト）と JSON のシリアライザー、バージョン管理対応のルート辞書圧縮、結合マルチキャスト／ブロードキャスト向けセッショングループ、インバウンド／アウトバウンドパイプライン、メトリクスフック（`WithMetrics`）、`/healthz`・`/readyz`・`/stats` プローブ（`WithHealthAddr`）を標準搭載しています。

## アーキテクチャ概要

Nano は、トランスポートフレーミング、メッセージパイプライン、単一 goroutine でのコンポーネント実行、そしてオプションの gRPC クラスタールーティングを明確に分離しています。

![Nano アーキテクチャ](../../media/architecture.svg)

Nano サーバーは 1 つ以上の[コンポーネント](./get_started.md#コンポーネント)で構成されます。各コンポーネントは `<Component>.<Handler>` 形式のルートでアドレス指定されるハンドラーメソッドを公開します。クライアントからリクエストまたは通知が届くと、Nano はパケットをデコードし、インバウンドパイプラインフックを実行したうえでペイロードをハンドラーの引数型にデシリアライズし、ローカルスケジューラーへディスパッチするか gRPC 経由でリモート Domain ノードへ転送します。

- `*session.Session`: 接続中のクライアントを表し、接続ごとの状態を保持します。
- `*PayloadType` または `[]byte`: デシリアライズ済みのリクエストペイロード、または生のワイヤバイト列。

ハンドラー内からは、`s.Response(payload)` で呼び出し元へ返信し、`s.Push("eventName", payload)` でサーバー主導のイベントをプッシュできます。また、`s.Call(ctx, "Service.Method", req, &resp)` や `s.RPC("Service.Method", payload)` でセッションスコープのリモートサービスを呼び出したり、`s.Kick("reason")` でクライアントを適切に切断したりできます。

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
	"net/http"
	"strings"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/serialize/json"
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

func (r *Room) AfterInit() {
	session.Lifetime.OnClosed(func(s *session.Session) {
		_ = r.group.Leave(s)
	})
}

func (r *Room) Join(s *session.Session, _ []byte) error {
	if err := s.Bind(s.ID()); err != nil {
		return err
	}
	if err := r.group.Add(s); err != nil {
		return err
	}
	return s.Response(&JoinResponse{Result: "success"})
}

func (r *Room) Message(_ *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

func main() {
	components := &component.Components{}
	components.Register(
		NewRoom(),
		component.WithName("room"),
		component.WithNameFunc(strings.ToLower),
	)

	nano.Listen(":3250",
		nano.WithWebSocket(true),
		nano.WithWSPath("/nano"),
		nano.WithCheckOriginFunc(func(_ *http.Request) bool { return true }),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithComponents(components),
	)
}
```

### 非同期処理の扱い方

データベースクエリや外部 HTTP 呼び出しといったブロッキング I/O は、メインロジック goroutine 上で実行しないでください。時間のかかる処理は別の goroutine で実行し、状態の更新だけを `scheduler.PushTask` でスケジューラーへ戻します。

```go
func (m *PlayerManager) Login(s *session.Session, req *LoginRequest) error {
	go func() {
		player, err := db.QueryPlayer(req.PlayerID)
		scheduler.PushTask(func() {
			if err != nil {
				_ = s.Response(&LoginResponse{Error: err.Error()})
				return
			}
			m.players[player.ID] = player
			_ = s.Push("Player.LoginSuccess", &LoginResponse{Player: player})
		})
	}()
	return nil
}
```

### 分散クラスタリング

Nano は **Unified Node Architecture**（`Unified`、`Seed`、`Edge`、`Domain`）を実装しています。単一の Unified プロセスから始めて、コンポーネントハンドラーを書き換えることなく、ステートフルな **Edge** イングレスノードと **Domain** サービスノードを gRPC 越しに分離して水平スケールできます。

すぐに実行できる構成例については、[分散チャットクラスターサンプル](../../examples/cluster)および[カスタムリモートサービスルーティングサンプル](../../examples/customerroute)をご覧ください。

## パッケージ構成

| パッケージ | 責務 |
| --- | --- |
| `nano` | サーバーのエントリポイント（`Listen`、`Shutdown`）、関数型 `Option`、セッション `Group` |
| `cluster` | クラスター `Node` のライフサイクル、TCP/WebSocket ハンドラー、gRPC メンバーシップ、接続プール |
| `component` | コンポーネントのライフサイクルインターフェースとリフレクションベースのハンドラー検出 |
| `session` | クライアントセッションの状態管理、UID バインド、スティッキーサービスルーター、切断フック |
| `scheduler` | 単一 goroutine タスクキュー、タイマー、`LocalScheduler` 拡張ポイント |
| `pipeline` | 組み合わせ可能なインバウンド／アウトバウンドメッセージインターセプター |
| `serialize` | プラガブルな `Serializer` インターフェースと `protobuf` / `json` 実装 |
| `service` | 接続数カウントと分散 Snowflake セッション ID 生成 |
| `mock` | ハンドラーのユニットテスト向けインメモリ `NetworkEntity` テストダブル |
| `cmd/nano` | Cobra ベースの公式 `nano` CLI（`init`、`add`、`dev`、`stats`、`proto`、`template`、`doctor`、`completion`） |

## ドキュメント

インタラクティブなドキュメントサイト **[nanogg.dev](https://nanogg.dev)** を閲覧するか、リポジトリ内の各ガイドを直接お読みください。

| ガイド | 内容 |
| --- | --- |
| [はじめに（Getting Started）](./get_started.md) | コア概念、コンポーネント、ハンドラー、セッション、グループ、チャットサーバー構築チュートリアル |
| [Nano CLI](./cli.md) | プロジェクト生成（`init`）、ジェネレーター（`add`）、ローカルクラスターオーケストレーター（`dev`）、`stats`、`doctor` |
| [設計パターン](./design_patterns.md) | 単一 goroutine スケジューリング、非同期 I/O、`LocalScheduler`、`KeyedQueue`、ミドルウェアとパイプライン |
| [通信プロトコル](./communication_protocol.md) | パケットフレーミング、ハンドシェイクネゴシエーション（`user`、`500`/`501`、`dictVersion`）、ハートビート、`Kick` |
| [ルート圧縮](./route_compression.md) | 2 バイト辞書ルートコードと SHA-256 `dictVersion` による再接続キャッシュ |
| [分散クラスタリング](./clustering.md) | Unified Node Architecture（`Unified`/`Seed`/`Edge`/`Domain`）、`Session.Sync`、`Session.Call`、カスタムシャーディング、バッチプッシュ、`Discovery` |
| [トランスポートとセキュリティ](./transports_and_security.md) | TCP、ネイティブ TCP TLS 1.2+、WS/WSS、Hybrid TCP+WS、カスタム `Transport`、接続ガバナンス、`SingleSession` |
| [オブザーバビリティと運用](./observability_and_operations.md) | `MetricsHooks`、`/healthz`・`/readyz`・`/stats`、Kubernetes デプロイ、グレースフルシャットダウン、E2E テスト |
| [設定リファレンス](./configuration_reference.md) | すべての `nano.Option`、`component.Option`、`session`、`scheduler` API の完全リファレンス |
| [API リファレンス (pkg.go.dev)](https://pkg.go.dev/github.com/nano-ecosystem/nano) | 自動生成された Go パッケージドキュメント |

## クライアント SDK とサンプル

### クライアント SDK

- **JavaScript**: [nano-websocket-client](https://github.com/nano-ecosystem/nano-websocket-client), [nano-egret-client](https://github.com/nano-ecosystem/nano-egret-client)
- **TypeScript / Cocos Creator**: [nano-client-ts](https://github.com/adoontheway/nano-client-ts)

### エコシステムとサードパーティプラグイン

公式のサードパーティプラグインや外部連携（etcd / Consul / NATS / Kubernetes 向け `cluster.Discovery` バックエンド、KCP / QUIC などのカスタム `cluster.Transport` アダプター、Prometheus / OpenTelemetry 向け `cluster.Metrics` エクスポーター、カスタムシリアライザー）およびクライアント SDK は **[Nano Ecosystem](https://github.com/nano-ecosystem)** 組織でメンテナンスされており、コアライブラリ `github.com/nano-ecosystem/nano` の軽量性と最小依存性を保っています。

### サンプル集

- [WebSocket チャットルーム](../../examples/demo/chat) — 約 100 行の Go コードで実装した完全なチャットサーバー
- [Tadpole デモ](../../examples/demo/tadpole) — ブラウザ向けリアルタイムマルチプレイヤーデモ
- [分散クラスターチャット](../../examples/cluster) — Seed、Edge、Chat Domain サービスによるマルチノード構成
- [カスタムリモートサービスルーティング](../../examples/customerroute) — カスタム Domain シャード選択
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
