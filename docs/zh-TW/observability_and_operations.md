---
title: 可觀測性與維運
description: "透過 Metrics 掛鉤、/healthz /readyz /stats 探針、Kubernetes 部署清單、優雅關閉與容器化 E2E 測試，在正式環境穩健維運 Nano。"
group: production
order: 30
---

# 可觀測性與維運

檢查部署時，除了探針也要驗證實際請求。準備 Go 1.26 以上版本、Make、Docker 和 Compose v2，在全新簽出的 Nano 儲存庫根目錄執行下列[叢集範例](https://github.com/nano-ecosystem/nano/tree/v0.12.0/examples/cluster)冒煙測試。它會啟動 Seed、Edge 和聊天 Domain，驗證用戶端通訊後移除測試環境。請使用範例連接埠未被占用的隔離環境。

```bash
make e2e-examples-cluster
```

| 狀態 | 功能與依據 |
| --- | --- |
| 內建 | [用戶端 TLS](./transports_and_security.md) · [Seed / Edge / Domain](./clustering.md) · [`/readyz`](./configuration_reference.md) |
| 生態系已發布 | [Go SDK v0.1.0](https://github.com/nano-ecosystem/nano-client-go/releases/tag/v0.1.0) |
| 需要介接程式 | [外部登錄服務 (`cluster.Discovery`)](./clustering.md) |
| 規劃中 | [Operator](https://github.com/nano-ecosystem/nano/issues/275) · [Seed HA](https://github.com/nano-ecosystem/nano/issues/277) · [KCP / QUIC](https://github.com/nano-ecosystem/nano/issues/280) |

節點間 gRPC 預設為明文。請在**所有** Seed、Edge、Domain 啟用 `WithClusterMTLS`，以雙向 TLS 1.3 保護服務探索回傳的節點、反向推播與跨節點呼叫。`WithTLS` 只保護用戶端入口。叢集 mTLS 不可與 `WithGRPCOptions` 混用。

確認 `/stats` 顯示 `clusterMTLS: true`，並驗證實際請求和推播。明文節點與 mTLS 節點無法混用。遷移時另建加密叢集，驗證後排空舊叢集再切換流量；復原時切回舊叢集。輪替時先部署新舊根憑證，再更換節點憑證，最後移除舊根。每個階段皆須重新啟動節點以重新載入憑證並連線。

## 健康檢查、就緒狀態與執行期統計（`WithHealthAddr`）

使用 `nano.WithHealthAddr(":18080")` 啟用 Nano 內建的 HTTP 診斷伺服器：

| 端點 | 用途 | 回應內容 |
| --- | --- | --- |
| `GET /healthz` | 存活探針（Liveness probe） | 行程執行期間一律回傳 `200 OK`（`{"status":"ok"}`）。 |
| `GET /readyz` | 就緒探針（Readiness probe） | 啟動完成後回傳 `200 OK`（`{"status":"ready"}`）；呼叫 `Node.Shutdown()` 時立即切換為 `503 Service Unavailable`（`{"status":"not_ready"}`）。 |
| `GET /stats` | 即時 JSON 快照 | 序列化後的 `cluster.StatsSnapshot`，供監控儀表板、告警與資源洩漏驗證使用。 |

`/stats` 回應範例：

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

使用 [`nano stats`](./cli.md)（`nano stats --watch 2s` 或 `nano stats --json`）即可一次同時輪詢 `nano.yaml` 拓撲中所有節點的 `/healthz`、`/readyz` 與 `/stats`。

## 計量指標整合（`WithMetrics`）

透過 `nano.WithMetrics(&cluster.MetricsHooks{...})` 可將計數器與延遲直方圖匯出至 Prometheus、OpenTelemetry 或 StatsD，且無須為 Nano 引入任何第三方相依套件：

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

你也可以隨時透過 `scheduler.QueueLen()` 檢視全域排程器的背壓深度，並以 `session.Connections.Count()` 查詢即時連線數。可重用的 Prometheus 與 OpenTelemetry 匯出器外掛統一維護於 [Nano Ecosystem](https://github.com/nano-ecosystem) 組織。

## 優雅關閉順序

當 Nano 行程收到 `SIGINT`、`SIGQUIT` 或 `SIGTERM`（或主動呼叫 `nano.Shutdown()`）時，`Node.Shutdown()` 會依確定性順序執行清理：

1. 將 `ready` 設為 `false`，使 `/readyz` 立即回傳 `503 Service Unavailable`，讓負載平衡器停止導引新流量。
2. 依註冊的相反順序執行元件的 `BeforeShutdown()` 與 `Shutdown()` 掛鉤。
3. 停止叢集心跳 goroutine。
4. 在 Edge／Unified 節點上排空所有作用中的用戶端 Session、向所有曾存取的 Domain 節點投遞 `SessionClosed`（觸發同車道的 `component.SessionCloser` 清理），並關閉用戶端連線。
5. 向 Seed 節點（或外部 `cluster.Discovery`）註銷目前節點。
6. 關閉對外 gRPC 連線池、用戶端監聽器、HTTP 健康診斷伺服器，呼叫 `grpc.Server.GracefulStop()`，並排空元件排程車道與 `scheduler.Close()`。

## Kubernetes 部署範例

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

## 容器化 E2E、混沌與高並行測試

Nano 於 [`tests/e2e`](../../tests/e2e/README.md) 內建完整的容器化端對端測試框架，包含 5 種 Docker Compose 拓撲與 4 組並行 GitHub Actions 工作流程：

```bash
# Unified 節點 TCP、TLS 1.2+、IPFilter、MaxConnections、HandshakeTimeout、SingleSession、Hybrid TCP+WS
make e2e-unified-tcp-tls
make e2e-unified-hybrid

# 多節點叢集路由、Session.Sync、Session.Call、跨 Edge 批次推播、KeyedQueue
make e2e-cluster-minimal
make e2e-cluster-sharded
make e2e-examples-cluster

# 真實容器故障注入（docker kill、Seed 重啟、Edge SIGTERM）與 48 用戶端壓力／洩漏檢查
make e2e-chaos
make e2e-stress
```
