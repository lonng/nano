---
title: はじめに
description: "コンポーネント、ハンドラー、セッション、グループ、ミドルウェアを使って最初のリアルタイム Nano サーバーを構築します。"
group: start
order: 10
---

# Nano をはじめる

このガイドでは、Nano を使って実践的なリアルタイムサーバーを構築する手順を順を追って解説します。WebSocket と TCP の両方に対応するチャットルームを作成しながら、コンポーネント、ハンドラー、セッション、グループ、ミドルウェア、統一エラーハンドリングといった Nano のコア機能を一通り体験できます。

## 前提条件

- **Go 1.26 以降**
- Go Modules の基本的な知識

このチュートリアルの完全な実行可能コードは [`examples/demo/chat`](../../examples/demo/chat) にあります。

## インストール

```bash
go get github.com/nano-ecosystem/nano
```

`nano.yaml`、ミドルウェア、ヘルスプローブ、ユニットテストを備えたプロジェクトを数秒でスキャフォールドするには、公式の [`nano` CLI](./cli.md) もインストールできます：

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano init --template standalone mygame
```

## コア概念

### コンポーネント

Nano アプリケーションは疎結合な**コンポーネント（Component）**の組み合わせとして構成されます。すべてのコンポーネントは `component.Component` を実装し、以下の 4 つのライフサイクルフックを提供します。

- `Init()` — サーバーがクライアントからのトラフィックを受け付ける前の起動時に実行されます。
- `AfterInit()` — 登録されたすべてのコンポーネントの `Init()` が完了した後に実行されます。
- `BeforeShutdown()` — サーバーのシャットダウン開始時に、登録とは逆順で実行されます。
- `Shutdown()` — すべての `BeforeShutdown()` フックが完了した後に、登録とは逆順で実行されます。

`component.Base` を埋め込むことで何もしないデフォルト実装を継承でき、必要なフックだけをオーバーライドできます。

```go
type Room struct {
	component.Base
	group *nano.Group
}
```

### ハンドラー

**ハンドラー（Handler）**は、クライアントからのメッセージを処理するコンポーネント上のエクスポートされたメソッドです。以下の 2 つのシグネチャのいずれかに一致するメソッドを Nano がリフレクションで自動検出します。

```go
// 型付きペイロードハンドラー（設定済みの Serializer で自動デシリアライズされます）
func (r *Room) Message(s *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

// 生ペイロードハンドラー（ワイヤバイト列をそのまま受け取ります）
func (r *Room) Ping(s *session.Session, raw []byte) error {
	return s.Response(raw)
}
```

Nano はデフォルトで Protocol Buffers（`serialize/protobuf`）を使用します。JSON を使用する場合は `nano.WithSerializer(json.NewSerializer())` を指定してください。

### ルート

**ルート（Route）**はハンドラーまたはプッシュイベントの宛先を識別します。

- **クライアント → サーバーのルート**は `<Service>.<Handler>` 形式です（例: `room.message` や `Room.Message`）。名前は `component.WithName` および `component.WithNameFunc` でカスタマイズできます。
- **サーバー → クライアントのルート**は、クライアント側で処理されるプッシュイベントを識別します（例: `onMessage`、`onNewUser`）。

### セッション

`*session.Session` はアクティブなクライアント接続を表し、以下の機能を提供します。

- グローバルに一意な Snowflake ID（`s.ID()`）と任意のユーザーバインド（`s.Bind(uid)` / `s.UID()`）
- スレッドセーフな接続ごとのキーバリュー状態管理（`s.Set`、`s.String`、`s.Int64`、`s.State`、`s.Restore`）
- クライアントへのメッセージ送信（`s.Response`、`s.Push`、`s.Kick("reason")`）およびクラスター RPC（`s.Call`、`s.RPC`、`s.Sync`）
- グローバルなライフサイクルフック（`session.Lifetime.OnClosed`、`session.Lifetime.OnBound`）

### グループ

`*nano.Group` は名前付きのセッション集合を管理し、`Broadcast` や条件付き `Multicast` による効率的なファンアウトを実現します。ペイロードは 1 回の呼び出しにつき 1 度だけシリアライズされ、条件に一致するすべてのセッションへ配信されます。クラスター構成では、同一 Gate ノードに属するセッションへのプッシュが自動的に 1 回のバッチ RPC（`HandleBatchPush`）に集約されます。

### メッセージ種別

| 種別 | 方向 | 説明 |
| --- | --- | --- |
| **Request** | クライアント → サーバー | メッセージ ID で対応付けられます。サーバーは `s.Response(v)` で返信します。 |
| **Response** | サーバー → クライアント | 対応するメッセージ ID を持つクライアントの `Request` に対する応答です。 |
| **Notify** | クライアント → サーバー | 応答を期待しないファイア・アンド・フォーゲット型のメッセージです。 |
| **Push** | サーバー → クライアント | `s.Push`、`Group.Broadcast`、`Group.Multicast` によって送信されるサーバー主導のイベントです。 |

## チャットサーバーの構築

以下のサンプルでは、`nano.WithHybridTransport(true)` を使ってポート `:3250` で生 TCP と WebSocket の両方のクライアントを受け付け、`nano.WithMiddleware` でハンドラーのレイテンシを記録し、`nano.WithErrorHandler` で構造化されたエラーレスポンスを返します。

```go
package main

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/serialize/json"
	"github.com/nano-ecosystem/nano/session"
)

type (
	Room struct {
		component.Base
		group *nano.Group
		timer *scheduler.Timer
	}

	UserMessage struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	}

	NewUser struct {
		Content string `json:"content"`
	}

	AllMembers struct {
		Members []int64 `json:"members"`
	}

	JoinResponse struct {
		Code   int    `json:"code"`
		Result string `json:"result"`
	}

	ErrorResponse struct {
		Error string `json:"error"`
	}
)

func NewRoom() *Room {
	return &Room{group: nano.NewGroup("room")}
}

func (r *Room) AfterInit() {
	session.Lifetime.OnClosed(func(s *session.Session) {
		_ = r.group.Leave(s)
	})
	r.timer = scheduler.NewTimer(time.Minute, func() {
		log.Printf("active room members: %d", r.group.Count())
	})
}

func (r *Room) BeforeShutdown() {
	if r.timer != nil {
		r.timer.Stop()
	}
}

func (r *Room) Join(s *session.Session, _ []byte) error {
	if err := s.Bind(s.ID()); err != nil {
		return err
	}
	if err := s.Push("onMembers", &AllMembers{Members: r.group.Members()}); err != nil {
		return err
	}
	if err := r.group.Broadcast("onNewUser", &NewUser{
		Content: fmt.Sprintf("User %d joined the room", s.UID()),
	}); err != nil {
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
		nano.WithHybridTransport(true),
		nano.WithWSPath("/nano"),
		nano.WithCheckOriginFunc(func(_ *http.Request) bool { return true }),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithComponents(components),
		nano.WithHealthAddr(":18080"),
		nano.WithMiddleware(func(next pipeline.HandlerFunc) pipeline.HandlerFunc {
			return func(s *session.Session, msg *pipeline.Message) error {
				start := time.Now()
				err := next(s, msg)
				log.Printf("route=%s sid=%d duration=%s err=%v", msg.Route, s.ID(), time.Since(start), err)
				return err
			}
		}),
		nano.WithErrorHandler(func(s *session.Session, _ string, err error) {
			if s.LastMid() > 0 {
				_ = s.Response(&ErrorResponse{Error: err.Error()})
			}
		}),
	)
}
```

## サーバーの動作確認

このサーバーには、Pomelo 互換の WebSocket/TCP SDK から接続できるほか、Nano のマルチトランスポートテストクライアント（`tests/e2e/client`）を使って Go から直接接続することもできます。

```go
ctx := context.Background()
c, err := client.DialWS(ctx, "ws://127.0.0.1:3250/nano")
// または同じポートへ生 TCP で接続する場合:
// c, err := client.DialTCP(ctx, "127.0.0.1:3250")
```

`nano.WithHealthAddr(":18080")` で有効にしたヘルスサーバーを通じて、ランタイムの診断情報をいつでも確認できます。

```bash
curl http://127.0.0.1:18080/healthz
curl http://127.0.0.1:18080/readyz
curl http://127.0.0.1:18080/stats
```

## 次のステップ

- [Nano CLI](./cli.md) で、スタンドアロンやマルチノードクラスターをスキャフォールドし、`nano dev` と `nano stats` でローカル実行する方法を学びましょう。
- [設計パターン](./design_patterns.md) で、単一 goroutine スケジューリング、非同期 I/O、`LocalScheduler`、`KeyedQueue` を学びましょう。
- [通信プロトコル](./communication_protocol.md) と [ルート圧縮](./route_compression.md) で、ワイヤフレーミングの仕組みを確認しましょう。
- [分散クラスタリング](./clustering.md) で、Coordinator・Gate・Backend ノードによる水平スケール手法を確認しましょう。
