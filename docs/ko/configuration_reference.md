---
title: "설정 레퍼런스"
description: "모든 nano.Option, component.Option, session 메서드 및 scheduler 기본 API에 대한 전체 레퍼런스입니다."
group: reference
order: 10
---

# 설정 레퍼런스

이 레퍼런스는 `nano` 패키지의 모든 서버 옵션, `component` 패키지의 컴포넌트 등록 옵션, 그리고 `session`, `scheduler`, `codec`, `pipeline`, `nanotest` 패키지의 핵심 런타임 API를 총망라합니다.

## 서버 옵션 (`nano.Option`)

아래 함수형 옵션들을 `nano.Listen(addr, opts...)`에 전달합니다.

### 코어 및 직렬화

| 옵션 | 기본값 | 설명 |
| --- | --- | --- |
| `WithComponent(comp component.Component, opts ...component.Option)` | 없음 | `component.Registry`를 직접 생성하지 않고 단일 컴포넌트와 옵션을 노드에 바로 등록합니다. |
| `WithRegistry(reg *component.Registry)` | 빈 `Registry` | 이 노드에서 로컬로 서비스할 사전 구성된 `component.Registry`를 등록합니다. |
| `WithCodec(c codec.Codec)` | `codec.Protobuf()` | 핸들러 인자, 응답, 푸시용 페이로드 코덱을 지정합니다(`codec.Protobuf()`, `codec.JSON()`, 또는 사용자 정의 `codec.Codec`). |
| `WithDictionary(dict map[string]uint16)` | 비활성화 | 정적 라우트 압축 맵을 설정합니다. 16자리 SHA-256 `dictVersion`을 자동으로 계산합니다. |
| `WithTimerPrecision(precision time.Duration)` | `1s` | 전역 스케줄러 타이머 틱 간격입니다. `1ms` 미만이면 패닉이 발생합니다. |
| `WithDebug()` | `false` | 상세한 내부 진단 로깅을 활성화합니다. |
| `WithLogger(l nano.Logger)` | 표준 `log` | Nano의 내부 로거를 교체합니다(`Println`, `Fatal`, `Fatalf` — `*log.Logger`가 구현). |

### 전송 계층 및 TLS

| 옵션 | 기본값 | 설명 |
| --- | --- | --- |
| `WithClientAddr(addr string)` | Unified 모드에서는 `addr` | Unified 또는 Edge 노드에서 클라이언트 연결을 수락할 TCP, TLS, WebSocket 또는 하이브리드 리슨 주소입니다. |
| `WithWebSocket()` | `false` | 순수 TCP 대신 WebSocket 전송 계층(`ws://` 또는 `wss://`)을 활성화합니다. |
| `WithHybridTransport()` | `false` | 단일 포트 순수 TCP + WebSocket 멀티플렉싱을 활성화합니다. |
| `WithWSPath(path string)` | `""` (`"/"`) | WebSocket 업그레이드에 등록할 HTTP 경로입니다(예: `"/nano"`). |
| `WithCheckOrigin(fn func(*http.Request) bool)` | 모두 허용 | 들어오는 WebSocket 업그레이드 요청의 Origin 검증 함수입니다. |
| `WithTrustedWebSocketProxies(prefixes ...netip.Prefix)` | `nil` | 지정된 프록시 네트워크에서 전달한 WebSocket 주소만 신뢰합니다. |
| `WithTLS(certFile, keyFile string)` | 평문 | 네이티브 TCP TLS 및 WSS 리스너 모두에서 TLS 1.2+를 활성화합니다. |
| `WithTransport(t cluster.Transport)` | `cluster.TCPTransport` | 사용자 정의 `net.Listener` 전송 계층(KCP, QUIC, Unix 소켓 등)을 주입합니다. |

### 핸드셰이크, 거버넌스 및 성능

| 옵션 | 기본값 | 설명 |
| --- | --- | --- |
| `WithHeartbeatInterval(d time.Duration)` | `30s` | 클라이언트 하트비트 핑 간격(타임아웃은 `2 * d`) 및 클러스터 멤버 연결 유지 간격(`4 * d` 초과 시 제거)입니다. |
| `WithHandshakeTimeout(d time.Duration)` | `0` (비활성화) | 새로 수락된 연결에 `HandshakeAck`가 도착할 때까지 적용하는 읽기 데드라인입니다. |
| `WithHandshakeValidator(fn func(*session.Session, []byte) error)` | 빈 동작(no-op) | 핸드셰이크를 완료하기 전에 들어온 핸드셰이크 JSON 바이트를 검증합니다. |
| `WithHandshakeHandler(fn func(*session.Session, []byte) (any, error))` | `nil` | 핸드셰이크 바이트를 검증하고, 선택적으로 사용자 정의 `"user"` 객체 또는 `*cluster.HandshakeError`(`500`/`501`)를 반환합니다. |
| `WithMaxConnections(maxConns int64)` | `0` (무제한) | 이 노드가 수락할 최대 동시 클라이언트 연결 수를 제한합니다. |
| `WithIPFilter(fn func(net.Addr) bool)` | `nil` | `fn`이 `false`를 반환하면 들어오는 연결을 거부합니다. |
| `WithSingleSession(reason ...string)` | 비활성화 | 동일한 UID에 바인딩된 기존 세션을 자동으로 강제 종료합니다(기본 사유: `"duplicate login"`). |
| `WithWriteBacklog(size int)` | `16` | 세션별 아웃바운드 채널 용량입니다. `<= 0`인 값은 무시됩니다. |
| `WithWriteFlushInterval(d time.Duration)` | `0` (즉시 전송) | `d` 간격마다(또는 64 KiB 도달 시) 플러시하는 세션별 TCP 쓰기 병합을 활성화합니다. |

### 인터셉터, 오류 처리 및 관측 가능성

| 옵션 | 기본값 | 설명 |
| --- | --- | --- |
| `WithPipeline(p pipeline.Pipeline)` | `nil` | 인바운드 및 아웃바운드 메시지 인터셉터를 연결합니다. |
| `WithMiddleware(mw ...pipeline.Middleware)` | 없음 | 모든 로컬 컴포넌트 핸들러 실행을 감싸는 래핑 방식 미들웨어를 추가합니다. |
| `WithErrorHandler(fn func(ctx context.Context, s *session.Session, route string, err error))` | 오류 로깅 | 핸들러 또는 `Result.Then` 후속 콜백이 오류를 반환하거나 패닉이 발생할 때마다 해당 핸들러의 스케줄러 레인에서 호출됩니다. |
| `WithMetrics(m cluster.Metrics)` | `nil` | 라이프사이클 및 지연 시간 콜백(`cluster.MetricsHooks`)을 연결합니다. |
| `WithHealthAddr(addr string)` | 비활성화 | `/healthz`, `/readyz`, `/stats`를 제공하는 HTTP 진단 서버를 시작합니다. |

### 클러스터링 및 서비스 디스커버리

| 옵션 | 기본값 | 설명 |
| --- | --- | --- |
| `WithSeed()` | `false` | 멤버 등록, 하트비트, 토폴로지 브로드캐스트를 담당하는 내장 Seed 컨트롤 플레인을 활성화합니다. |
| `WithSeedAddr(addr string, retryInterval ...time.Duration)` | `""` (재시도 `3s`) | Edge 및 Domain 노드가 등록할 Seed 노드 주소입니다. |
| `WithLabel(label string)` | `""` | 클러스터 메타데이터 및 `/stats`에 노출되는 사람이 읽기 쉬운 노드 레이블입니다. |
| `WithNodeID(nodeID uint64)` | OS PID | 멀티 Edge 세션 ID 생성을 위한 고유한 Snowflake 노드 ID입니다(`session.ResetNodeID` 호출). |
| `WithRemoteServiceRoute(route cluster.RemoteServiceRoute)` | 무작위 선택 | 상태 저장 샤딩을 위한 결정론적 사용자 정의 Domain 선택 함수입니다. |
| `WithRPCTimeout(d time.Duration)` | `10s` | 노드 간 gRPC 호출의 컨텍스트 데드라인입니다(`<= 0`이면 타임아웃 비활성화). |
| `WithGRPCOptions(opts ...grpc.DialOption)` | 비암호화 자격 증명 | 발신 연결만 설정하며 gRPC 서버를 보호하지 않습니다. |
| `WithClusterMTLS(caFile, certFile, keyFile string)` | 꺼짐 | 클러스터 RPC 상호 인증에 PEM 파일 세 개를 지정합니다. [TLS 1.3](./transports_and_security.md) |
| `WithOnMemberRemoved(fn func(member cluster.Member))` | `nil` | 피어가 등록 해제되거나 타임아웃될 때 Seed 노드에서 호출됩니다. |
| `WithDiscovery(d cluster.Discovery)` | 내장 Seed | 외부 서비스 디스커버리 백엔드(etcd, Consul, NATS, Kubernetes 등)를 주입합니다. |

### 센티넬 오류 및 타입 (`nano`)

| 심볼 | 설명 |
| --- | --- |
| `nano.Logger` | `WithLogger`가 수락하는 로깅 인터페이스(`Println`, `Fatal`, `Fatalf`). |
| `nano.Group` / `nano.NewGroup(name)` | 동시성 안전한 세션 그룹(`Add`, `Leave`, `LeaveAll`, `Broadcast`, `Multicast`, `Member`, `Members`, `FindMember`, `Contains`, `Count`, `Close`). |
| `nano.ErrGroupClosed` | 이미 닫힌 `Group`을 조작하거나 다시 닫을 때 반환됩니다. |
| `nano.ErrMemberNotFound` | 요청한 세션 또는 UID가 `Group`에 존재하지 않을 때 반환됩니다. |
| `nano.ErrSessionDuplication` | 이미 `Group`에 포함된 세션을 중복 추가할 때 반환됩니다. |

## 컴포넌트 등록 및 옵션 (`component`)

`component.NewRegistry()`로 레지스트리를 생성하고 `reg.Register(comp, opts...)` 또는 `nano.WithComponent(comp, opts...)`에 옵션을 전달합니다.

| 심볼 | 설명 |
| --- | --- |
| `component.Base` | `component.Component`의 기본 빈(no-op) 구현체(`Init`, `AfterInit`, `BeforeShutdown`, `Shutdown`). |
| `component.SessionCloser` | 세션이 종료될 때 컴포넌트 자신의 스케줄러 레인에서 호출되는 선택적 인터페이스(`OnSessionClosed(s *session.Session)`). |
| `component.NewRegistry() *Registry` | `nano.WithRegistry`에 전달할 순서가 유지되는 컴포넌트 레지스트리를 생성합니다. |
| `component.WithName(name string)` | 구조체 타입 이름에서 파생되는 기본 서비스 이름을 재정의합니다. |
| `component.WithNameFunc(fn func(string) string)` | 외부 노출된 핸들러 메서드 이름을 변환합니다(예: `strings.ToLower`). |
| `component.WithDedicatedScheduler()` | 컴포넌트를 전용 단일 고루틴 `scheduler.Lane`에 바인딩합니다. |
| `component.WithKeyedScheduler(keyFn component.KeyFunc)` | 컴포넌트를 `keyFn(s)`로 키잉되는 `scheduler.KeyedQueue[string]`에 바인딩합니다. |
| `component.WithUIDScheduler()` | 바인딩된 UID별로 직렬화하는 키별 스케줄링 단축 옵션(미바인딩 시 세션 ID로 폴백). |
| `component.WithSessionScheduler()` | 세션 ID별로 직렬화하는 키별 스케줄링 단축 옵션. |
| `component.WithConcurrent()` | 무상태 I/O 컴포넌트를 위해 각 핸들러 호출을 별도 고루틴에서 실행합니다. |
| `component.WithSchedulerResolver(fn component.SchedulerResolverFunc)` | 디스패치 시점에 세션별로 `scheduler.Scheduler`를 동적으로 결정합니다. |

## 핵심 런타임 API

### `session` 및 `*session.Session`

| 심볼 / 메서드 | 설명 |
| --- | --- |
| `s.ID() int64` / `s.UID() int64` | Snowflake 세션 ID와 바인딩된 애플리케이션 사용자 ID를 반환합니다. |
| `s.Bind(uid int64) error` | 양수 UID를 바인딩(`uid < 1`이면 `session.ErrInvalidUID` 반환)하고 세션을 더티 표시하며 `session.Lifetime.OnBound`(활성화된 경우 `WithSingleSession` 강제 종료 포함)를 트리거합니다. |
| `s.Context() context.Context` | `Close()`, `Kick()` 또는 `Lifetime.Close()` 실행 시 자동으로 취소되는 컨텍스트를 반환합니다. |
| `s.Respond(ctx context.Context, v any) error` | `ctx`에 담긴 불변 요청 MID에 응답합니다(중복 응답 시 `session.ErrReplyAlreadySent`, Notify의 경우 `session.ErrNoRequestMID` 반환). |
| `s.Push(route string, v any) error` | 서버 주도 이벤트를 클라이언트에 푸시합니다. |
| `s.Call(ctx, route, req, resp) error` | 위치 투명한 RPC: 로컬 대상은 해당 컴포넌트의 레인으로 디스패치(동일 레인 호출 시 자기 데드락 방지를 위해 인라인 실행)하고, 원격 대상은 gRPC로 포워딩합니다. |
| `s.Notify(route string, v any) error` | 로컬 또는 원격 서비스로 단방향 세션 범위 알림을 전송하며 라우팅/전송 오류를 반환합니다. |
| `s.Sync() error` / `s.SyncIfDirty() error` / `s.MarkClean()` | Domain 노드의 바인딩된 UID와 KV 상태를 원본 Edge 노드로 동기화합니다. 클러스터 디스패치는 핸들러 완료 후 `SyncIfDirty()`를 자동 호출합니다. |
| `s.Kick(reason string) error` / `s.Close()` | 프로토콜 수준의 `packet.Kick`을 전송하고 닫거나, 알림 없이 종료합니다. 둘 다 `s.Context()`를 취소합니다. |
| `s.RemoteAddr() net.Addr` / `s.Router() *session.Router` | 실제 클라이언트 원격 주소 및 서비스-Domain 고정 라우팅 바인딩(`Bind`, `Find`, `Delete`, `DeleteAddress`, `Addresses`). |
| `s.Set` / `s.Has` / `s.Delete` / `s.Clear` / `s.State` / `s.Restore` | 동시성 안전한 KV 저장소(`Set`과 `Delete`는 더티 표시) 및 타입 지정 게터(`Int`, `Int8`..`Int64`, `Uint`, `Uint8`..`Uint64`, `Float32`, `Float64`, `String`, `Value`). |
| `session.FromContext(ctx)` / `MIDFromContext(ctx)` / `RouteFromContext(ctx)` | 핸들러의 `context.Context`에서 `*Session`, 불변 요청 MID, 라우트를 추출합니다. |
| `session.Connections` / `session.ResetNodeID(id uint64)` | 실시간 연결 수 추적기 및 분산 Snowflake ID 생성기(제거된 `service` 패키지 대체). |
| `session.Lifetime` | 전역 라이프사이클 훅(`OnClosed`, `OnBound`, `Close`). |

### `scheduler`

| 심볼 | 설명 |
| --- | --- |
| `scheduler.Run()` / `scheduler.Close()` | Nano의 전역 메인 로직 고루틴 루프를 실행(재시작 가능)하고 중지합니다. |
| `scheduler.Global()` / `scheduler.Concurrent()` | 전역 `IdentifiedScheduler` 또는 작업별 무상태 동시 `Scheduler`를 반환합니다. |
| `scheduler.Post(task)` / `scheduler.PostContext(ctx, task)` / `scheduler.QueueLen()` | 전역 스케줄러 루프에 클로저를 예약하고 대기 중인 큐 깊이를 조회합니다. |
| `scheduler.Every(interval, fn)` / `After(delay, fn)` / `Repeat(interval, count, fn)` / `ScheduleCondition(cond, fn)` | 전역 스케줄러에서 반복, 일회성, 횟수 지정, 또는 사용자 정의 조건 타이머를 생성합니다. |
| `scheduler.NewLane() *Lane` | 패닉 안전한 전용 단일 고루틴 순차 레인(`Schedule`, `After`, `Every`, `QueueLen`, `LaneID`, `Close`, `Closed`). |
| `scheduler.NewKeyedQueue[K]() *KeyedQueue[K]` | 패닉 격리와 유휴 레인 회수를 지원하는 제네릭 키별 FIFO 순차 큐(`Enqueue`, `Submit`, `After`, `Every`, `Lane`, `ActiveKeys`, `Close`). |
| `scheduler.Async[T](ctx, fn) *Result[T]` | 레인 밖에서 비동기 작업을 실행하고 `.Await(ctx)`, `.Then(fn)`, `scheduler.ThenMap`, `.Done()`, `scheduler.ReadyResult`를 지원하는 타입 지정 Future를 반환합니다. |
| `scheduler.NewActor[K, S](factory) *Actor[K, S]` | `scheduler.Do`, `Exec`, `Post`, `Delete`, `After`, `Every`, `Lane`, `ActiveKeys`, `Close`를 통해 순차 레인 위에서 키별 엔티티 상태 `S`를 관리합니다. |
| `scheduler.FromContext(ctx)` / `WithScheduler(ctx, s)` / `LaneID(s)` / `LaneIDFromContext(ctx)` | 컨텍스트의 활성 `Scheduler` 및 레인 식별자를 조회하거나 연결합니다. |

### `codec`, `pipeline` 및 `nanotest`

| 패키지 / 심볼 | 설명 |
| --- | --- |
| `codec.Protobuf()` / `codec.JSON()` | `nano.WithCodec`에 전달하는 내장 무상태 `codec.Codec` 구현체(`Protobuf()`가 기본값). |
| `pipeline.New()` / `pipeline.HandlerFunc` / `pipeline.Middleware` | `func(ctx context.Context, s *session.Session, msg *pipeline.Message) error`를 사용하는 조합 가능한 `Inbound()`/`Outbound()` 채널 및 래핑 방식 미들웨어. |
| `nanotest.NewSession()` / `nanotest.NewNetworkEntity()` | 단위 테스트용 동시성 안전 인메모리 `*session.Session`과 기록용 `*nanotest.NetworkEntity`를 생성합니다. |
| `nanotest.NewRequestContext(s, mid, route, sched)` | 단위 테스트에서 컴포넌트 핸들러를 직접 호출하기 위한 불변 요청 `context.Context`를 생성합니다. |
