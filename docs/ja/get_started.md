---
title: はじめに
description: "コンポーネント、ハンドラー、セッション、グループ、ミドルウェアを使って最初のリアルタイム Nano サーバーを構築します。"
group: start
order: 10
---

# Nano をはじめる

このガイドでは、Nano を使って実践的なリアルタイムサーバーを構築する手順を順を追って解説します。WebSocket と TCP の両方に対応するチャットルームを作成しながら、コンポーネント、正規の 3 引数ハンドラー、セッション、グループ、ミドルウェア、`nanotest` を使ったユニットテスト、統一エラーハンドリングといった Nano のコア機能を一通り体験できます。

## 前提条件

- **Go 1.26 以降**
- Go Modules の基本的な知識

このチュートリアルの完全な実行可能コードは [`examples/demo/chat`](../../examples/demo/chat) にあります。

## インストール

```bash
go get github.com/nano-ecosystem/nano
```

`nano.yaml`、ミドルウェア、ヘルスプローブ、`nanotest` ユニットテストを備えたプロジェクトを数秒でスキャフォールドするには、公式の [`nano` CLI](./cli.md) もインストールできます：

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano init --template unified mygame
```

## コア概念

### コンポーネント

Nano アプリケーションは疎結合な**コンポーネント（Component）**の組み合わせとして構成されます。すべてのコンポーネントは `component.Component` を実装し、以下の 4 つのライフサイクルフックを提供します。

- `Init()` — サーバーがクライアントからのトラフィックを受け付ける前の起動時に実行されます。
- `AfterInit()` — 登録されたすべてのコンポーネントの `Init()` が完了した後に実行されます。
- `BeforeShutdown()` — サーバーのシャットダウン開始時に、登録とは逆順で実行されます。
- `Shutdown()` — すべての `BeforeShutdown()` フックが完了した後に、登録とは逆順で実行されます。

`component.Base` を埋め込むことで何もしないデフォルト実装を継承でき、必要なフックだけをオーバーライドできます。ルームメンバーやプレイヤーマップなどのセッションごとの状態を保持するコンポーネントでは、`component.SessionCloser`（`OnSessionClosed(s *session.Session)`）を実装すると、手動のミューテックスなしで**そのコンポーネント自身のスケジューラーレーン上**で切断クリーンアップが自動実行されます。

```go
type Room struct {
	component.Base
	group *nano.Group
}

func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}
```

コンポーネントは `nano.WithComponent(comp, opts...)` で個別に登録するか、`component.NewRegistry()` にまとめて `nano.WithRegistry(reg)` で渡します。

### ハンドラー

**ハンドラー（Handler）**は、クライアントからのメッセージを処理するコンポーネント上のエクスポートされたメソッドです。以下の 4 つの正規の 3 引数シグネチャのいずれかに一致するメソッドを、Nano がリフレクションで自動検出します。

```go
// リクエスト／レスポンスハンドラー：(*Resp, error) を返すと、
// ctx に含まれる不変のリクエストメッセージ ID を使って自動的に返信します。
func (r *Room) Join(ctx context.Context, s *session.Session, req *JoinReq) (*JoinResp, error) {
	return &JoinResp{Result: "success"}, nil
}

// Notify（または手動返信）ハンドラー：error のみを返すか、明示的に s.Respond(ctx, resp) を呼び出します。
func (r *Room) Message(ctx context.Context, s *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

// 生ペイロードハンドラー：ワイヤバイト列をそのまま受け取ります（([]byte, error) または error を返します）。
func (r *Room) Ping(ctx context.Context, s *session.Session, raw []byte) ([]byte, error) {
	return raw, nil
}
```

Nano はデフォルトで Protocol Buffers（`codec.Protobuf()`）を使用します。JSON を使用する場合は `nano.WithCodec(codec.JSON())` を指定するか、任意のカスタム `codec.Codec` を渡してください。

### ルート

**ルート（Route）**はハンドラーまたはプッシュイベントの宛先を識別します。

- **クライアント → サーバーのルート**は `<Service>.<Handler>` 形式です（例: `room.message` や `Room.Message`）。名前は `component.WithName` および `component.WithNameFunc` でカスタマイズできます。
- **サーバー → クライアントのルート**は、クライアント側で処理されるプッシュイベントを識別します（例: `onMessage`、`onNewUser`）。

### セッション

`*session.Session` はアクティブなクライアント接続を表し、以下の機能を提供します。

- グローバルに一意な Snowflake ID（`s.ID()`）と任意のユーザーバインド（`s.Bind(uid)` / `s.UID()`。`uid < 1` の場合は `session.ErrInvalidUID` を返します）。
- スレッドセーフな接続ごとのキーバリュー状態管理（`s.Set`、`s.Has`、`s.Delete`、`s.String`、`s.Int64`、`s.State`、`s.Restore`）。
- リクエストコンテキスト統合：`s.Context()`（`Close()` / `Kick()` で自動キャンセル）、`s.Respond(ctx, v)`（二重返信を `session.ErrReplyAlreadySent` で防止し、Notify コンテキストでは `session.ErrNoRequestMID` を返します）、`session.MIDFromContext(ctx)`、`session.RouteFromContext(ctx)`、`session.FromContext(ctx)`。
- クライアントへのメッセージ送信（`s.Push`、`s.Kick("reason")`）およびロケーション透過なサービス呼び出し（`s.Call(ctx, "Service.Method", req, &resp)`、`s.Notify("Service.Method", payload)`）。
- Domain ノードにおける自動ダーティセッション同期：`s.Bind`、`s.Set`、`s.Delete` がセッションをダーティとしてマークし、ハンドラー完了後にクラスターディスパッチが `s.SyncIfDirty()` を自動実行します（ハンドラー途中で即座に同期したい場合は明示的な `s.Sync()` も利用できます）。
- グローバルなライフサイクルフック（`session.Lifetime.OnClosed`、`session.Lifetime.OnBound`）。

### グループ

`*nano.Group` は名前付きのセッション集合を管理し、`Broadcast` や条件付き `Multicast` による効率的なファンアウトを実現します（`Close()` 後の操作では `nano.ErrGroupClosed` を返します）。ペイロードは 1 回の呼び出しにつき 1 度だけシリアライズされ、条件に一致するすべてのセッションへ配信されます。クラスター構成では、同一 Edge ノードに属するセッションへのプッシュが自動的に 1 回のバッチ RPC（`HandleBatchPush`）に集約されます。

### メッセージ種別

| 種別 | 方向 | 説明 |
| --- | --- | --- |
| **Request** | クライアント → サーバー | `ctx` 内の不変メッセージ ID で対応付けられます。`(*Resp, error)` / `([]byte, error)` を返すか、`s.Respond(ctx, v)` で返信します。 |
| **Response** | サーバー → クライアント | 対応するメッセージ ID を持つクライアントの `Request` に対する応答です。 |
| **Notify** | クライアント → サーバー | 応答を期待しないファイア・アンド・フォーゲット型のメッセージです（`s.Respond` は `session.ErrNoRequestMID` を返します）。 |
| **Push** | サーバー → クライアント | `s.Push`、`Group.Broadcast`、`Group.Multicast` によって送信されるサーバー主導のイベントです。 |

## チャットサーバーの構築

以下のサンプルでは、`nano.WithHybridTransport()` を使ってポート `:3250` で生 TCP と WebSocket の両方のクライアントを受け付け、`nano.WithMiddleware` でハンドラーのレイテンシを記録し、`component.SessionCloser` で同一レーン上の切断クリーンアップを行い、`nano.WithErrorHandler` で構造化されたエラーレスポンスを返します。

```go
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/scheduler"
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
	r.timer = scheduler.Every(time.Minute, func() {
		log.Printf("active room members: %d", r.group.Count())
	})
}

func (r *Room) BeforeShutdown() {
	if r.timer != nil {
		r.timer.Stop()
	}
}

// OnSessionClosed は component.SessionCloser を実装し、Room 自身のレーン上で実行されます。
func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}

func (r *Room) Join(_ context.Context, s *session.Session, _ []byte) (*JoinResponse, error) {
	if err := s.Bind(s.ID()); err != nil {
		return nil, err
	}
	if err := s.Push("onMembers", &AllMembers{Members: r.group.Members()}); err != nil {
		return nil, err
	}
	if err := r.group.Broadcast("onNewUser", &NewUser{
		Content: fmt.Sprintf("User %d joined the room", s.UID()),
	}); err != nil {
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
	reg := component.NewRegistry()
	reg.Register(
		NewRoom(),
		component.WithName("room"),
		component.WithNameFunc(strings.ToLower),
	)

	nano.Listen(":3250",
		nano.WithHybridTransport(),
		nano.WithWSPath("/nano"),
		nano.WithCheckOrigin(func(_ *http.Request) bool { return true }),
		nano.WithCodec(codec.JSON()),
		nano.WithRegistry(reg),
		nano.WithHealthAddr(":18080"),
		nano.WithMiddleware(func(next pipeline.HandlerFunc) pipeline.HandlerFunc {
			return func(ctx context.Context, s *session.Session, msg *pipeline.Message) error {
				start := time.Now()
				err := next(ctx, s, msg)
				log.Printf("route=%s sid=%d duration=%s err=%v", msg.Route, s.ID(), time.Since(start), err)
				return err
			}
		}),
		nano.WithErrorHandler(func(ctx context.Context, s *session.Session, _ string, err error) {
			if _, ok := session.MIDFromContext(ctx); ok {
				_ = s.Respond(ctx, &ErrorResponse{Error: err.Error()})
			}
		}),
	)
}
```

## サーバーのテスト

### `nanotest` を使ったハンドラーのユニットテスト

`nanotest.NewSession()` と `nanotest.NewRequestContext(...)` を使うと、ネットワークソケットを開かずにコンポーネントハンドラーを直接テストできます。

```go
func TestRoomJoin(t *testing.T) {
	room := NewRoom()
	s, entity := nanotest.NewSession()
	ctx := nanotest.NewRequestContext(s, 1, "room.join", nil)

	resp, err := room.Join(ctx, s, nil)
	if err != nil {
		t.Fatalf("Join failed: %v", err)
	}
	if resp.Result != "success" || entity.FindResponseByRoute("onMembers") == nil {
		t.Fatalf("unexpected join result: %+v", resp)
	}
}
```

### ライブクライアントと診断

このサーバーには、[Go](https://github.com/nano-ecosystem/nano-client-go)、[TypeScript/JavaScript](https://github.com/nano-ecosystem/nano-client-ts)、[Python](https://github.com/nano-ecosystem/nano-client-python)、[C#/.NET & Unity](https://github.com/nano-ecosystem/nano-client-csharp)、[Rust](https://github.com/nano-ecosystem/nano-client-rust) の各公式 Nano クライアント SDK から接続でき、統合テスト・ボット・ゲームクライアントにそのまま利用できます。Go の例（`go get github.com/nano-ecosystem/nano-client-go`）:

```go
ctx := context.Background()
c, err := nanoclient.DialWS(ctx, "ws://127.0.0.1:3250/nano")
// または同じポートへ生 TCP で接続する場合:
// c, err := nanoclient.DialTCP(ctx, "127.0.0.1:3250")
```

`nano.WithHealthAddr(":18080")` で有効にしたヘルスサーバーを通じて、ランタイムの診断情報をいつでも確認できます。

```bash
curl http://127.0.0.1:18080/healthz
curl http://127.0.0.1:18080/readyz
curl http://127.0.0.1:18080/stats
```

## 次のステップ

- [Nano CLI](./cli.md) で、Unified やマルチノードクラスターをスキャフォールドし、`nano dev` と `nano stats` でローカル実行する方法を学びましょう。
- [設計パターン](./design_patterns.md) で、Nano の 4 層スケジューリング、`scheduler.Async`/`Result`、`scheduler.Actor`、`SessionCloser`、ロケーション透過な `s.Call` をマスターしましょう。
- [通信プロトコル](./communication_protocol.md) と [ルート圧縮](./route_compression.md) で、ワイヤフレーミングの仕組みを確認しましょう。
- [分散クラスタリング](./clustering.md) で、Unified・Seed・Edge・Domain ノードによる水平スケール手法を確認しましょう。
