---
title: "관측 가능성 및 운영"
description: "Metrics 훅, /healthz /readyz /stats 상태 점검 프로브, Kubernetes 매니페스트, 우아한 종료 및 컨테이너 기반 E2E 테스트로 프로덕션 환경에서 Nano를 운영합니다."
group: production
order: 30
---

# 관측 가능성 및 운영

프로브뿐 아니라 실제 요청으로도 배포를 확인하세요. Go 1.26 이상, Make, Docker, Compose v2를 준비하고 새로 내려받은 Nano 저장소 루트에서 아래 [클러스터 예제](https://github.com/nano-ecosystem/nano/tree/v0.12.0/examples/cluster) 스모크 테스트를 실행하세요. Seed, Edge, 채팅 Domain을 시작하고 클라이언트 통신을 확인한 뒤 테스트 환경을 정리합니다. 예제 포트를 사용할 수 있는 격리된 환경에서 실행하세요.

```bash
make e2e-examples-cluster
```

| 상태 | 기능 및 근거 |
| --- | --- |
| 기본 제공 | [클라이언트 TLS](./transports_and_security.md) · [Seed / Edge / Domain](./clustering.md) · [`/readyz`](./configuration_reference.md) |
| 생태계 출시 버전 | [Go SDK v0.1.0](https://github.com/nano-ecosystem/nano-client-go/releases/tag/v0.1.0) |
| 어댑터 필요 | [외부 레지스트리 (`cluster.Discovery`)](./clustering.md) |
| 계획 단계 | [Operator](https://github.com/nano-ecosystem/nano/issues/275) · [Seed HA](https://github.com/nano-ecosystem/nano/issues/277) · [KCP / QUIC](https://github.com/nano-ecosystem/nano/issues/280) |

노드 간 gRPC는 기본적으로 평문입니다. **모든** Seed, Edge, Domain에서 `WithClusterMTLS`를 설정하면 서비스 검색으로 찾은 노드, 역방향 푸시와 노드 간 호출에 TLS 1.3 상호 인증을 적용합니다. `WithTLS`는 클라이언트 진입점만 보호합니다. `WithGRPCOptions`와 함께 사용할 수 없습니다.

`/stats`에서 `clusterMTLS: true`와 실제 요청 및 푸시를 확인하세요. 평문과 혼용할 수 없습니다. 별도 보안 클러스터를 검증한 후 기존 연결을 정리하고 트래픽을 전환하세요. 롤백하려면 기존 클러스터로 되돌리세요. 교체 시 두 루트를 함께 배포하고 리프를 바꾼 후 기존 루트를 제거하세요. 단계마다 노드를 다시 시작해 재연결하세요.

## 상태 점검, 준비 상태 및 런타임 통계 (`WithHealthAddr`)

`nano.WithHealthAddr(":18080")` 옵션으로 Nano의 내장 HTTP 진단 서버를 활성화합니다.

| 엔드포인트 | 목적 | 응답 |
| --- | --- | --- |
| `GET /healthz` | 활성 프로브 (Liveness Probe) | 프로세스가 실행 중인 동안 항상 `200 OK` (`{"status":"ok"}`)를 반환합니다. |
| `GET /readyz` | 준비 프로브 (Readiness Probe) | 서버가 시작되면 `200 OK` (`{"status":"ready"}`)를 반환하며, `Node.Shutdown()`이 호출되는 즉시 `503 Service Unavailable` (`{"status":"not_ready"}`)로 전환됩니다. |
| `GET /stats` | 실시간 JSON 스냅샷 | 대시보드, 알림, 누수 검증에 활용할 수 있는 직렬화된 `cluster.StatsSnapshot`을 반환합니다. |

`/stats` 응답 예시:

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

[`nano stats`](./cli.md#실시간-토폴로지-진단-nano-stats)(`nano stats --watch 2s` 또는 `nano stats --json`)를 사용하면 `nano.yaml` 토폴로지의 모든 노드에서 `/healthz`, `/readyz`, `/stats`를 한 번에 폴링할 수 있습니다.

## 메트릭 연동 (`WithMetrics`)

Nano에 서드파티 의존성을 추가하지 않고도 `nano.WithMetrics(&cluster.MetricsHooks{...})`를 연결하여 Prometheus, OpenTelemetry, StatsD 등으로 카운터와 지연 시간 히스토그램을 내보낼 수 있습니다.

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

또한 언제든지 `scheduler.QueueLen()`으로 전역 스케줄러 백프레셔를 확인하고, `session.Connections.Count()`로 실시간 연결 수를 조회할 수 있습니다. 재사용 가능한 Prometheus 및 OpenTelemetry 익스포터 플러그인은 [Nano Ecosystem](https://github.com/nano-ecosystem) 조직에서 관리됩니다.

## 우아한 종료 절차

Nano 프로세스가 `SIGINT`, `SIGQUIT`, `SIGTERM` 시그널을 수신하거나 `nano.Shutdown()`이 호출되면, `Node.Shutdown()`은 다음 순서에 따라 결정론적으로 종료를 수행합니다.

1. `ready = false`로 설정하여 `/readyz`가 즉시 `503 Service Unavailable`을 반환하게 하고 로드 밸런서가 신규 트래픽 유입을 중단하도록 합니다.
2. 컴포넌트의 `BeforeShutdown()` 및 `Shutdown()` 훅을 등록된 역순으로 실행합니다.
3. 클러스터 하트비트 고루틴을 중지합니다.
4. Edge/Unified 노드에서 활성 클라이언트 세션을 정리하고, 세션이 방문한 모든 Domain 노드에 `SessionClosed`를 전달(동일 레인의 `component.SessionCloser` 정리 트리거)한 뒤 클라이언트 연결을 닫습니다.
5. Seed 노드(또는 외부 `cluster.Discovery`)에서 노드 등록을 해제합니다.
6. 아웃바운드 gRPC 연결 풀, 클라이언트 리스너, HTTP 상태 점검 서버를 닫고 `grpc.Server.GracefulStop()`을 호출하며, `scheduler.Close()`와 함께 컴포넌트 스케줄러 레인들을 드레이닝합니다.

## Kubernetes 배포 예시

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

## 컨테이너 기반 E2E, 카오스 및 동시성 테스트

Nano는 [`tests/e2e`](../../tests/e2e/README.md) 아래에 5개의 Docker Compose 토폴로지와 4개의 병렬 GitHub Actions 워크플로로 구성된 완전한 컨테이너 기반 E2E 테스트 프레임워크를 제공합니다.

```bash
# Unified TCP, TLS 1.2+, IPFilter, MaxConnections, HandshakeTimeout, SingleSession, 하이브리드 TCP+WS
make e2e-unified-tcp-tls
make e2e-unified-hybrid

# 멀티 노드 클러스터 라우팅, Session.Sync, Session.Call, Edge 간 일괄 푸시, KeyedQueue
make e2e-cluster-minimal
make e2e-cluster-sharded
make e2e-examples-cluster

# 실시간 컨테이너 장애 주입(docker kill, seed 재시작, edge SIGTERM) 및 48-클라이언트 스트레스/누수 검증
make e2e-chaos
make e2e-stress
```
