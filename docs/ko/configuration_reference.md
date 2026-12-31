---
title: "설정 레퍼런스"
description: "모든 nano.Option, component.Option, session 메서드 및 scheduler 기본 API에 대한 전체 레퍼런스입니다."
group: reference
order: 10
---

# 설정 레퍼런스

이 레퍼런스는 `nano` 패키지의 모든 서버 옵션, `component` 패키지의 컴포넌트 등록 옵션, 그리고 `session` 및 `scheduler` 패키지의 핵심 런타임 API를 총망라합니다.

## 서버 옵션 (`nano.Option`)

아래 함수형 옵션들을 `nano.Listen(addr, opts...)`에 전달합니다.

### 코어 및 직렬화

| 옵션 | 기본값 | 설명 |
| --- | --- | --- |
| `WithComponents(c *component.Components)` | 비어 있음 | 이 노드에서 로컬로 서비스할 컴포넌트들을 등록합니다. |
| `WithSerializer(s serialize.Serializer)` | `protobuf.NewSerializer()` | 핸들러 인자, 응답, 푸시용 페이로드 직렬화기를 지정합니다(`serialize/protobuf` 또는 `serialize/json`). |
| `WithDictionary(dict map[string]uint16)` | 비활성화 | 정적 라우트 압축 맵을 설정합니다. 16자리 SHA-256 `dictVersion`을 자동으로 계산합니다. |
| `WithTimerPrecision(d time.Duration)` | `1s` | 전역 스케줄러 타이머 틱 간격입니다. `1ms` 미만이면 패닉이 발생합니다. |
| `WithDebugMode()` | `false` | 상세한 내부 연결 및 메시지 디버그 로깅을 활성화합니다. |
| `WithLogger(l log.Logger)` | 표준 `log` | Nano의 내부 로거를 교체합니다. |

### 전송 계층 및 TLS

| 옵션 | 기본값 | 설명 |
| --- | --- | --- |
| `WithClientAddr(addr string)` | 단독 모드에서는 `addr` | Gate 또는 단독 노드에서 클라이언트 연결을 수락할 TCP/WebSocket 리슨 주소입니다. |
| `WithIsWebsocket(enable bool)` | `false` | 순수 TCP 대신 WebSocket 전송 계층(`ws://` 또는 `wss://`)을 활성화합니다. |
| `WithHybridTransport(enable bool)` | `false` | 단일 포트 순수 TCP + WebSocket 멀티플렉싱을 활성화합니다. |
| `WithWSPath(path string)` | `""` (`"/"`) | WebSocket 업그레이드에 등록할 HTTP 경로입니다(예: `"/nano"`). |
| `WithCheckOriginFunc(fn func(*http.Request) bool)` | 모두 허용 | 들어오는 WebSocket 업그레이드 요청의 Origin 검증 함수입니다. |
| `WithTLSConfig(cert, key string)` | 평문 | 네이티브 TCP TLS 및 WSS 리스너 모두에서 TLS 1.2+를 활성화합니다. (`WithTSLConfig`는 하위 호환성 별칭으로 유지됩니다.) |
| `WithTransport(t cluster.Transport)` | `cluster.TCPTransport` | 사용자 정의 `net.Listener` 전송 계층(KCP, QUIC, Unix 소켓 등)을 주입합니다. |

### 핸드셰이크, 거버넌스 및 성능

| 옵션 | 기본값 | 설명 |
| --- | --- | --- |
| `WithHeartbeatInterval(d time.Duration)` | `30s` | 클라이언트 하트비트 핑 간격(타임아웃은 `2 * d`) 및 클러스터 멤버 연결 유지 간격(`4 * d` 초과 시 제거)입니다. |
| `WithHandshakeTimeout(d time.Duration)` | `0` (비활성화) | 새로 수락된 연결에 `HandshakeAck`가 도착할 때까지 적용하는 읽기 데드라인입니다. |
| `WithHandshakeValidator(fn)` | 빈 동작(no-op) | 핸드셰이크를 완료하기 전에 들어온 핸드셰이크 JSON 바이트를 검증합니다. |
| `WithHandshakeHandler(fn)` | `nil` | 핸드셰이크 바이트를 검증하고, 선택적으로 사용자 정의 `"user"` 객체 또는 `*cluster.HandshakeError`(`500`/`501`)를 반환합니다. |
| `WithMaxConnections(n int64)` | `0` (무제한) | 이 노드가 수락할 최대 동시 클라이언트 연결 수를 제한합니다. |
| `WithIPFilter(fn func(net.Addr) bool)` | `nil` | `fn`이 `false`를 반환하면 들어오는 연결을 거부합니다. |
| `WithSingleSession(reason ...string)` | 비활성화 | 동일한 UID에 바인딩된 기존 세션을 자동으로 강제 종료합니다(기본 사유: `"duplicate login"`). |
| `WithWriteBacklog(size int)` | `16` | 세션별 아웃바운드 채널 용량입니다. `<= 0`인 값은 무시됩니다. |
| `WithWriteFlushInterval(d time.Duration)` | `0` (즉시 전송) | `d` 간격마다(또는 64 KiB 도달 시) 플러시하는 세션별 TCP 쓰기 병합을 활성화합니다. |

### 인터셉터, 오류 처리 및 관측 가능성

| 옵션 | 기본값 | 설명 |
| --- | --- | --- |
| `WithPipeline(p pipeline.Pipeline)` | `nil` | 인바운드 및 아웃바운드 메시지 인터셉터를 연결합니다. |
| `WithMiddleware(mw ...pipeline.Middleware)` | 없음 | 모든 로컬 컴포넌트 핸들러 실행을 감싸는 래핑 방식 미들웨어를 추가합니다. |
| `WithErrorHandler(fn)` | 오류 로깅 | 핸들러가 오류를 반환하거나 패닉이 발생할 때마다 해당 핸들러의 스케줄러 고루틴에서 호출됩니다. |
| `WithMetrics(m cluster.Metrics)` | `nil` | 라이프사이클 및 지연 시간 콜백(`cluster.MetricsHooks`)을 연결합니다. |
| `WithHealthAddr(addr string)` | 비활성화 | `/healthz`, `/readyz`, `/stats`를 제공하는 HTTP 서버를 시작합니다. |

### 클러스터링 및 서비스 디스커버리

| 옵션 | 기본값 | 설명 |
| --- | --- | --- |
| `WithMaster()` | `false` | 노드를 내장 클러스터 Master로 구성합니다. |
| `WithAdvertiseAddr(addr string, retry ...time.Duration)` | `""` (재시도 `3s`) | Gate 및 Backend 노드가 등록할 Master 서비스 주소입니다. |
| `WithLabel(label string)` | `""` | 클러스터 메타데이터 및 `/stats`에 노출되는 사람이 읽기 쉬운 노드 레이블입니다. |
| `WithNodeId(id uint64)` | OS PID | 멀티 Gate 세션 ID 생성을 위한 고유한 Snowflake 노드 ID입니다. |
| `WithCustomerRemoteServiceRoute(fn)` | 무작위 선택 | 상태 저장 샤딩을 위한 결정론적 사용자 정의 백엔드 선택 함수입니다. |
| `WithRPCTimeout(d time.Duration)` | `10s` | 노드 간 gRPC 호출의 컨텍스트 데드라인입니다(`<= 0`이면 타임아웃 비활성화). |
| `WithGrpcOptions(opts ...grpc.DialOption)` | 비암호화 자격 증명 | 노드 간 링크를 위한 사용자 정의 gRPC 다이얼 옵션(예: mTLS)을 추가합니다. |
| `WithUnregisterCallback(fn)` | `nil` | 피어가 등록 해제되거나 타임아웃될 때 Master 노드에서 호출됩니다. |
| `WithDiscovery(d cluster.Discovery)` | 내장 Master | 외부 서비스 디스커버리 백엔드(etcd, Consul, NATS, Kubernetes 등)를 주입합니다. |

## 컴포넌트 옵션 (`component.Option`)

아래 옵션들을 `components.Register(comp, opts...)`에 전달합니다.

| 옵션 | 설명 |
| --- | --- |
| `component.WithName(name string)` | 구조체 타입 이름에서 파생되는 기본 서비스 이름을 재정의합니다. |
| `component.WithNameFunc(fn func(string) string)` | 외부 노출된 핸들러 메서드 이름을 변환합니다(예: `strings.ToLower`). |
| `component.WithSchedulerName(key string)` | 세션의 `key`에 저장된 `scheduler.LocalScheduler`로 호출을 디스패치합니다. |

## 핵심 런타임 API

### `*session.Session`

| 메서드 | 설명 |
| --- | --- |
| `ID() int64` / `UID() int64` | Snowflake 세션 ID와 바인딩된 애플리케이션 사용자 ID를 반환합니다. |
| `Bind(uid int64) error` | 양수 UID를 세션에 바인딩하고 `session.Lifetime.OnBound`(활성화된 경우 `WithSingleSession` 강제 종료 포함)를 트리거합니다. |
| `Response(v any) error` / `ResponseMID(mid uint64, v any) error` | 현재 요청 또는 명시적으로 캡처한 요청 메시지 ID에 대한 응답을 전송합니다. |
| `Push(route string, v any) error` | 서버 주도 이벤트를 클라이언트에 푸시합니다. |
| `Call(ctx, route, req, resp) error` | 타입이 지정된 응답 디코딩을 지원하는 동기식 세션 범위 RPC를 로컬 또는 원격 서비스에서 호출합니다. |
| `RPC(route string, v any) error` | 원격 서비스로 단방향 세션 범위 알림을 전송하며 라우팅/전송 오류를 반환합니다. |
| `Sync() error` | 백엔드 노드의 바인딩된 UID와 세션 KV 상태를 원본 Gate 노드로 동기화합니다. |
| `Kick(reason string) error` | 프로토콜 수준의 `packet.Kick` 알림을 전송하고 클라이언트 연결을 종료합니다. |
| `Close()` | `Kick` 프레임을 전송하지 않고 세션을 종료합니다. |
| `RemoteAddr() net.Addr` | 클라이언트의 실제 원격 주소를 반환합니다(백엔드 노드에서도 보존됨). |
| `Router() *session.Router` | 서비스-백엔드 고정 라우팅 바인딩(`Bind`, `Find`, `Delete`, `DeleteAddress`, `Addresses`)을 제어합니다. |
| `Set` / `Remove` / `Clear` / `State` / `Restore` | 스레드 안전한 타입 지정 KV 저장소(`Int`, `Int64`, `String`, `Bool`, `Float64`, `Value` 등)를 제공합니다. |

### `scheduler`

| 심볼 | 설명 |
| --- | --- |
| `scheduler.PushTask(task)` | 클로저를 Nano의 단일 메인 로직 고루틴 큐에 추가합니다. |
| `scheduler.QueueLen() int` | 전역 스케줄러 큐에 대기 중인 현재 작업 수를 반환합니다. |
| `scheduler.NewTimer(interval, fn)` / `NewAfterTimer(delay, fn)` | 스케줄러 고루틴에서 실행되는 반복 또는 일회성 타이머를 생성합니다. |
| `scheduler.LocalScheduler` | 방 단위 또는 엔티티 단위 동시 실행을 위한 인터페이스(`Schedule(Task)`)입니다. |
| `scheduler.NewKeyedQueue[K]()` | `Enqueue`, `EnqueueContext`, 패닉 격리, 유휴 레인 회수를 지원하는 제네릭 키별 FIFO 순차 큐입니다. |
