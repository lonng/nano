---
title: 設計パターン
description: "Nano でロックフリーかつスケーラブルな本番品質サーバーを構築するための推奨アーキテクチャパターン。"
group: start
order: 20
---

# 設計パターン

このガイドでは、Nano を使ってクリーンかつ高スループットなサーバーを構築するための実践的なアーキテクチャパターンをまとめています。

## 1. コンポーネントのライフサイクルと依存関係の配線

ドメインロジックは凝集度の高いコンポーネント単位（例: `Auth`、`Lobby`、`Room`、`Inventory`）に分割します。`component.Base` を埋め込み、ライフサイクルフェーズを明確に分担させましょう。

- **`Init()`**: 内部マップの初期化や依存関係の配線を行います。
- **`AfterInit()`**: `session.Lifetime.OnClosed` / `OnBound` コールバックの登録、`scheduler.NewTimer` ジョブの開始、初期化済み他コンポーネントの参照を行います。
- **`BeforeShutdown()`**: タイマーの停止、未保存状態のフラッシュ、接続中プレイヤーへの通知を行います。
- **`Shutdown()`**: 外部コネクションプール（データベース、キャッシュ、メッセージキューなど）をクローズします。

Nano は Go の `defer` と同じセマンティクスで、`BeforeShutdown` と `Shutdown` を登録の逆順で呼び出します。

## 2. 単一 goroutine ロジックモデルと非同期 I/O

デフォルトでは、Nano はすべてのコンポーネントハンドラーと `scheduler.Timer` コールバックを単一のメインロジック goroutine（`scheduler.Sched`）上で逐次実行します。

- **メリット**: プレイヤーマップ、ルーム、対戦状態といったドメイン状態を、ミューテックスやデッドロックの懸念なしにハンドラーやタイマー内から直接変更できます。
- **ルール**: スケジューラー goroutine 上ではブロッキング I/O（SQL、Redis、HTTP など）を決して実行しないでください。ブロッキング処理はワーカー goroutine に逃がし、後続の状態更新を `scheduler.PushTask` でスケジューラーへ戻します。

```go
func (a *Account) LoadProfile(s *session.Session, req *LoadProfileReq) error {
	mid := s.LastMid()
	go func() {
		profile, err := a.repo.Fetch(req.UserID)
		scheduler.PushTask(func() {
			if err != nil {
				_ = s.ResponseMID(mid, &LoadProfileResp{Err: err.Error()})
				return
			}
			a.online[req.UserID] = profile
			_ = s.ResponseMID(mid, &LoadProfileResp{Profile: profile})
		})
	}()
	return nil
}
```

> [!TIP]
> goroutine を起動する前に `mid := s.LastMid()` をキャプチャし、`s.ResponseMID(mid, ...)` で返信してください。これにより、非同期呼び出しの完了を待つ間に同一セッションで後続のリクエストが到着しても、相関 ID（メッセージ ID）が上書きされるのを防げます。

## 3. `LocalScheduler` によるホットコンポーネントのスケール

単一のロジック goroutine が CPU ボトルネックになった場合（たとえば、物理演算や AI ティックを実行する多数の対戦ルームが同時に稼働しているケース）、`component.WithSchedulerName` を使ってコンポーネントをセッションスコープのスケジューラーに紐付けられます。

1. コンポーネント登録時に `component.WithSchedulerName("room_sched")` を指定します。
2. `scheduler.LocalScheduler`（`Schedule(task scheduler.Task)`）を実装します。一般的には、バッファ付きタスクチャネルを単一 goroutine で消費する実装にします。
3. プレイヤーがルームに参加した際、そのルームのスケジューラーをセッションへ設定します: `s.Set("room_sched", roomSched)`。

Nano は該当コンポーネント宛てのリクエストをセッションの `LocalScheduler` へ直接ディスパッチするため、各ルーム内の状態をロックフリーに保ったままルーム単位の並列性を引き出せます。

## 4. `scheduler.KeyedQueue[K]` によるキー単位の直列化

複数の goroutine や `LocalScheduler` インスタンスをまたぐ並行ワークロードにおいて、**同一エンティティキー**（プレイヤーのウォレット、ギルド銀行、対戦状態など）に対する操作だけを厳密な FIFO 順で実行したい場合は、`scheduler.KeyedQueue[K comparable]` を使用します。

```go
q := scheduler.NewKeyedQueue[int64]()
defer q.Close()

err := q.Enqueue(s.UID(), func() {
	// この UID に対しては厳密に直列実行され、異なる UID 同士は並列に実行されます。
	// panic が発生しても自動的にリカバリされ、レーンが詰まることはありません。
})
```

`KeyedQueue` はコンテキストによるキャンセル（`EnqueueContext`）、panic の隔離、アイドル状態になったキーレーンの自動回収をサポートしています。

## 5. 横断的関心事：ミドルウェアとパイプライン

Nano には相互補完的な 2 つのインターセプション層があります。

- **アラウンド型ミドルウェア（`nano.WithMiddleware`）**: ローカルハンドラーの実行をラップします（`func(next pipeline.HandlerFunc) pipeline.HandlerFunc`）。レイテンシ計測、構造化ロギング、トレーススパン付与、panic を考慮したエラー情報の付加、ルート単位の認可に最適です。
- **メッセージパイプライン（`nano.WithPipeline`）**:
  - `Inbound()`: ハンドラーへのディスパッチ前に実行されます。エラーを返すと実行を短絡（ショートサーキット）します。
  - `Outbound()`: アウトバウンドの `Push` / `Response` のエンコード前に実行されます。ペイロード圧縮、暗号化、帯域計測などに適しています。
- **一元エラーハンドリング（`nano.WithErrorHandler`）**: ハンドラーが返したすべての非 nil エラー**および**リカバリされたハンドラーの panic を受け取ります。ハンドラーと同じスケジューラー goroutine 上で実行されるため、`s.Response` で統一形式のエラーレスポンスを安全に返せます。

## 6. `nano.Group` によるブロードキャスト・ファンアウト

複数セッションへのブロードキャストやマルチキャストには `nano.Group` を使用してください。

- `Group.Broadcast(route, v)` は `v` を 1 度だけシリアライズし、全メンバーへ配信します。
- `Group.Multicast(route, v, filter)` は `v` を 1 度だけシリアライズし、`filter(s)` が `true` を返すセッションにのみ配信します。
- 分散クラスターでは、`Group` が Domain セッションを接続元の Edge ノードごとにグルーピングし、`N` 回の個別プッシュ RPC ではなく Edge あたり 1 回の `HandleBatchPush` RPC としてまとめて送信します。
- 古い参照が残らないよう、必ず `session.Lifetime.OnClosed` 内で `group.Leave(s)` を呼び出してください。

## 7. 分散環境でのセッション所有権とクラスター呼び出し

マルチノードクラスターでは以下の点に留意します。

- Domain ノード上で `s.Bind(uid)` を呼び出したり、接続元の Edge ノードへ永続化したいセッション KV キーを更新したりした場合は、必ず `s.Sync()` を呼び出してください。
- 型付きレスポンスやリモートエラーの伝播が必要な同期セッションスコープ RPC には `s.Call(ctx, "Service.Method", req, &resp)` を使用します。
- ファイア・アンド・フォーゲット型のセッションスコープ通知には `s.RPC("Service.Method", payload)` を使用します（ルーティングエラーやトランスポートエラーは呼び出し元へ返されます）。
- シャーディング、フェイルオーバー、プラガブルなサービスディスカバリーの詳細は [分散クラスタリング](./clustering.md) を参照してください。
