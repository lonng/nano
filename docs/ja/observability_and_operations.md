---
title: オブザーバビリティと運用
description: "Metrics フック、/healthz・/readyz・/stats プローブ、Kubernetes マニフェスト、グレースフルシャットダウン、コンテナ化 E2E テストによる Nano の本番運用。"
group: production
order: 30
---

# オブザーバビリティと運用

デプロイの確認にはプローブだけでなく実際のリクエストも使います。Go 1.26 以上、Make、Docker、Compose v2 を用意し、新しく取得した Nano リポジトリのルートで以下の[クラスタ例](https://github.com/nano-ecosystem/nano/tree/v0.12.0/examples/cluster)のスモークテストを実行します。Seed、Edge、チャット用 Domain を起動し、通信を確認してからテスト環境を削除します。必要なポートが空いている隔離環境を使ってください。

```bash
make e2e-examples-cluster
```

| 状態 | 機能と参照先 |
| --- | --- |
| 組み込み | [クライアント TLS](./transports_and_security.md) · [Seed / Edge / Domain](./clustering.md) · [`/readyz`](./configuration_reference.md) |
| 公開済みの関連製品 | [Go SDK v0.1.0](https://github.com/nano-ecosystem/nano-client-go/releases/tag/v0.1.0) |
| 要アダプター | [外部レジストリ (`cluster.Discovery`)](./clustering.md) |
| 計画中 | [Operator](https://github.com/nano-ecosystem/nano/issues/275) · [Seed HA](https://github.com/nano-ecosystem/nano/issues/277) · [KCP / QUIC](https://github.com/nano-ecosystem/nano/issues/280) |

ノード間 gRPC は既定で平文です。**すべての** Seed、Edge、Domain で `WithClusterMTLS` を指定すると、サービス検出先、逆方向のプッシュ、ノード間呼び出しに TLS 1.3 の相互認証を適用します。`WithTLS` はクライアント入口専用です。`WithGRPCOptions` とは併用できません。

`/stats` の `clusterMTLS: true` と実際の要求・プッシュを確認します。平文との混在はできません。移行時は別に構築した安全なクラスタを検証し、旧クラスタを排出して切り替えます。復旧時は接続先を戻します。更新時は新旧両方のルートを配布し、リーフを交換してから旧ルートを削除します。各段階で再起動し、再接続します。

## ヘルス・レディネス・ランタイム統計（`WithHealthAddr`）

`nano.WithHealthAddr(":18080")` を指定すると、Nano 組み込みの HTTP 診断サーバーが有効になります。

| エンドポイント | 用途 | レスポンス |
| --- | --- | --- |
| `GET /healthz` | Liveness プローブ | プロセス稼働中は常に `200 OK`（`{"status":"ok"}`）。 |
| `GET /readyz` | Readiness プローブ | 起動完了後は `200 OK`（`{"status":"ready"}`）。`Node.Shutdown()` 開始と同時に `503 Service Unavailable`（`{"status":"not_ready"}`）へ切り替わります。 |
| `GET /stats` | リアルタイム JSON スナップショット | ダッシュボード、アラート、リーク検証用のシリアライズ済み `cluster.StatsSnapshot`。 |

`/stats` レスポンス例：

```json
{
  "serviceAddr": "edge-1:24561",
  "label": "edge-1",
  "role": "edge",
  "ready": true,
  "connections": 1420,
  "activeSessions": 1420,
  "schedulerQueueDepth": 0,
  "localServices": ["edge"],
  "remoteServices": ["chat", "room"],
  "clusterMembers": 5
}
```

[`nano stats`](./cli.md)（`nano stats --watch 2s` または `nano stats --json`）を使うと、`nano.yaml` トポロジー内のすべてのノードの `/healthz`・`/readyz`・`/stats` をまとめてポーリングできます。

## メトリクス連携（`WithMetrics`）

`nano.WithMetrics(&cluster.MetricsHooks{...})` を設定すると、Nano 本体にサードパーティ依存を追加することなく、Prometheus、OpenTelemetry、StatsD などへカウンターやレイテンシヒストグラムをエクスポートできます。

```go
nano.WithMetrics(&cluster.MetricsHooks{
	ConnectionOpened: func() { activeConnsGauge.Inc() },
	ConnectionClosed: func() { activeConnsGauge.Dec() },
	HandlerCompleted: func(route string, d time.Duration, err error) {
		status := "ok"
		if err != nil {
			status = "error"
		}
		handlerLatency.WithLabelValues(route, status).Observe(d.Seconds())
	},
	RPCCallCompleted: func(route string, d time.Duration, err error) {
		rpcLatency.WithLabelValues(route).Observe(d.Seconds())
	},
})
```

また、グローバルスケジューラーのバックプレッシャーは `scheduler.QueueLen()` で、現在の接続数は `session.Connections.Count()` でいつでも取得できます。再利用可能な Prometheus や OpenTelemetry のエクスポータープラグインは [Nano Ecosystem](https://github.com/nano-ecosystem) 組織で提供されます。

## グレースフルシャットダウンのシーケンス

Nano プロセスが `SIGINT`、`SIGQUIT`、`SIGTERM` を受信したとき（または `nano.Shutdown()` が呼び出されたとき）、`Node.Shutdown()` は以下の決定論的な終了シーケンスを実行します。

1. `ready = false` に設定し、`/readyz` が即座に `503 Service Unavailable` を返すようにして、ロードバランサーからの新規トラフィック流入を止めます。
2. 各コンポーネントの `BeforeShutdown()` および `Shutdown()` フックを登録の逆順で実行します。
3. クラスターのハートビート goroutine を停止します。
4. Edge／Unified ノードでは、アクティブなクライアントセッションをドレインし、経由済みのすべての Domain ノードへ `SessionClosed` を配信（同一レーンでの `component.SessionCloser` クリーンアップを発火）したうえでクライアント接続を閉じます。
5. Seed ノード（または外部の `cluster.Discovery`）から自ノードの登録を解除します。
6. アウトバウンド gRPC 接続プール、クライアントリスナー、HTTP ヘルスサーバーをクローズし、`grpc.Server.GracefulStop()` を呼び出し、`scheduler.Close()` と併せて各コンポーネントのスケジューラーレーンをドレインします。

## Kubernetes デプロイメント例

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: nano-edge
spec:
  replicas: 2
  selector:
    matchLabels:
      app: nano-edge
  template:
    metadata:
      labels:
        app: nano-edge
    spec:
      terminationGracePeriodSeconds: 30
      containers:
        - name: edge
          image: ghcr.io/your-org/nano-game:latest
          args:
            - --role=edge
            - --seed=nano-seed:24560
            - --client-addr=:24590
            - --health-addr=:28081
          ports:
            - name: client
              containerPort: 24590
            - name: health
              containerPort: 28081
          livenessProbe:
            httpGet:
              path: /healthz
              port: health
            initialDelaySeconds: 5
            periodSeconds: 10
          readinessProbe:
            httpGet:
              path: /readyz
              port: health
            initialDelaySeconds: 2
            periodSeconds: 5
```

## コンテナ化 E2E・カオス・並行テスト

Nano には、5 つの Docker Compose トポロジーと 4 つの並列 GitHub Actions ワークフローを備えた完全なコンテナ化エンドツーエンドテストフレームワーク（[`tests/e2e`](../../tests/e2e/README.md)）が同梱されています。

```bash
# Unified TCP、TLS 1.2+、IPFilter、MaxConnections、HandshakeTimeout、SingleSession、Hybrid TCP+WS
make e2e-unified-tcp-tls
make e2e-unified-hybrid

# マルチノードクラスタールーティング、Session.Sync、Session.Call、クロスエッジ一括プッシュ、KeyedQueue
make e2e-cluster-minimal
make e2e-cluster-sharded
make e2e-examples-cluster

# 実コンテナ障害注入（docker kill、Seed 再起動、Edge SIGTERM）および 48 クライアント負荷・リーク検証
make e2e-chaos
make e2e-stress
```
