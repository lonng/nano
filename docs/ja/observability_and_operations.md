---
title: オブザーバビリティと運用
description: "Metrics フック、/healthz・/readyz・/stats プローブ、Kubernetes マニフェスト、グレースフルシャットダウン、コンテナ化 E2E テストによる Nano の本番運用。"
group: production
order: 30
---

# オブザーバビリティと運用

Nano は、外部依存ゼロのテレメトリフック、Kubernetes 対応のヘルスエンドポイント、グレースフルなセッションドレイン、マルチトポロジー対応のコンテナ化 E2E テストスイートを提供しており、ゲームクラスターを安心して本番運用できます。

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
