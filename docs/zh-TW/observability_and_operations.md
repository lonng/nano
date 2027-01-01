---
title: 可觀測性與維運
description: "透過 Metrics 掛鉤、/healthz /readyz /stats 探針、Kubernetes 部署清單、優雅關閉與容器化 E2E 測試，在正式環境穩健維運 Nano。"
group: production
order: 30
---

# 可觀測性與維運

Nano 提供零外部相依的遙測掛鉤、相容 Kubernetes 的健康檢查端點、優雅 Session 排空流程，以及多拓撲容器化 E2E 測試套件，讓你安心維運正式環境遊戲叢集。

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
