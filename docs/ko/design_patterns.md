---
title: "설계 패턴"
description: "Nano의 pit-of-success 동시성 모델, 4계층 컴포넌트 스케줄링, 레이스 프리 비동기 I/O, Actor 및 위치 투명한 호출에 대한 공식 가이드입니다."
group: start
order: 20
---

# 설계 패턴

Nano는 **pit-of-success 동시성 모델**을 중심으로 설계되었습니다. 가장 자연스럽고 관용적인 Go 코드를 작성하기만 해도, 단일 Unified 프로세스에서 실행되든 Edge와 Domain 노드로 수평 확장된 클러스터에서 실행되든 자동으로 데이터 레이스가 없고(race-free), 데드락이 없으며(deadlock-free), 위치 투명성(location-transparent)이 보장됩니다.

이 가이드에서는 Nano로 프로덕션 수준의 서버를 구축하기 위한 핵심 아키텍처 패턴을 다룹니다.

## 1. Pit-of-Success 동시성 모델

실시간 게임 및 메시징 서버에서는 전통적으로 세 가지 유형의 버그가 반복적으로 발생합니다.
1. 메시지 핸들러, 타이머 콜백, 비동기 I/O 완료 처리, 세션 종료 훅 사이의 **공유 상태 데이터 레이스**.
2. 비동기 핸들러가 데이터베이스나 RPC 응답을 기다리는 동안 동일한 연결에서 다음 요청이 도착해 발생하는 **요청 상관관계(MID) 오염**.
3. 직렬 고루틴을 가로질러 한 컴포넌트가 다른 컴포넌트를 동기 호출할 때 발생하는 **컴포넌트 간 데드락**.

Nano는 구조적으로 이 세 가지 문제를 모두 제거합니다.

- **불변 요청 컨텍스트 (`ctx`)**: 모든 수신 요청에는 `*session.Session`(`session.FromContext`), 불변 요청 메시지 ID(`session.MIDFromContext`), 라우트(`session.RouteFromContext`), 활성 스케줄러(`scheduler.FromContext`)를 담은 `context.Context`가 전달됩니다. `(*Resp, error)`를 반환하면 해당 MID로 자동 응답하며, 명시적 `s.Respond(ctx, v)` 호출 또한 최대 1회 응답을 강제(`session.ErrReplyAlreadySent`)하고 `Notify` 요청에 대한 응답을 차단합니다(`session.ErrNoRequestMID`).
- **자동 취소 세션 컨텍스트**: `s.Close()`, `s.Kick()`, 또는 `session.Lifetime.Close()`가 실행되면 `s.Context()`가 자동으로 취소되며 모든 요청 `ctx`는 `s.Context()`에서 파생됩니다. 따라서 플레이어 연결이 끊기면 하위의 DB 쿼리와 RPC도 즉시 중단됩니다.
- **컴포넌트 바인딩 순차 레인**: 각 컴포넌트는 등록 시점에 자신의 동시성 티어를 한 번만 선언합니다. 핸들러, `component.SessionCloser` 종료 훅, 레인 바인딩 타이머, `scheduler.Async(...).Then(...)` 후속 작업은 모두 해당 컴포넌트 **자신의 레인**에서 실행됩니다.
- **위치 투명한 `s.Call`**: `s.Call(ctx, "Svc.Method", req, &resp)`를 통한 컴포넌트 간 호출은 대상이 로컬이면 대상 컴포넌트의 레인으로 디스패치하고(이미 정확히 같은 레인 위에 있다면 자기 데드락을 막기 위해 **인라인 실행**), 원격이면 gRPC를 통해 투명하게 포워딩합니다.

## 2. 컴포넌트 라이프사이클 및 동일 레인 연결 종료 정리

도메인 로직은 응집도 높은 컴포넌트 단위(`Auth`, `Lobby`, `Room`, `Inventory`, `Guild`)로 구성하십시오. `component.Base`를 임베딩하고 라이프사이클 단계를 명확하게 구분합니다.

- **`Init()`**: 내부 맵, 큐 또는 `scheduler.Actor` 인스턴스를 할당하고 의존성을 연결합니다.
- **`AfterInit()`**: 타이머(`scheduler.Every`, `lane.Every`, `actor.Every`)를 시작하고 이미 초기화된 다른 컴포넌트를 상호 참조합니다.
- **`BeforeShutdown()`**: 타이머를 중지하고, 변경된 상태를 플러시하며, 연결된 플레이어에게 종료 알림을 보냅니다.
- **`Shutdown()`**: 외부 풀(데이터베이스, 캐시, 큐) 및 사용자 정의 `scheduler.Lane` / `KeyedQueue` / `Actor` 인스턴스를 닫습니다.

Nano는 Go의 `defer` 의미론과 동일하게 등록된 역순으로 `BeforeShutdown`과 `Shutdown`을 호출합니다.

### 전역 `OnClosed` 대신 `component.SessionCloser` 사용 권장

전용 스케줄러나 키별 스케줄러를 사용하는 컴포넌트에서 전역 `session.Lifetime.OnClosed` 콜백 내부에서 컴포넌트 소유 맵을 수정하면 고루틴 간 데이터 레이스가 발생합니다. 대신 `component.SessionCloser`를 구현하십시오.

```go
type Room struct {
	component.Base
	group   *nano.Group
	players map[int64]*Player
}

// OnSessionClosed는 Room의 정확한 스케줄러 레인에서 실행되므로 뮤텍스가 필요 없습니다.
func (r *Room) OnSessionClosed(s *session.Session) {
	delete(r.players, s.ID())
	_ = r.group.Leave(s)
}
```

> [!TIP]
> `session.Lifetime.OnClosed`와 `session.Lifetime.OnBound`는 이미 동시성 안전한 상태를 가진 횡단 인프라(메트릭, 감사 로깅, 연결 레지스트리)에만 사용하고, 컴포넌트가 소유한 상태 정리에는 `component.SessionCloser`를 사용하십시오.

## 3. 4계층 컴포넌트 바인딩 스케줄링

`nano.WithComponent` 또는 `component.NewRegistry().Register`로 컴포넌트를 등록할 때 각 컴포넌트에 적합한 격리 티어를 선택합니다.

| 티어 | 옵션 | 기반 프리미티브 | 적합한 용도 | 상태 잠금 |
| --- | --- | --- | --- | --- |
| **1. 전역 순차** | *(기본값)* | `scheduler.Global()` | 대부분의 게임 로직, 중소규모 서버, 단일 루프 위 컴포넌트 간 공유 상태 | 불필요 (단일 고루틴) |
| **2. 전용 레인** | `component.WithDedicatedScheduler()` | `scheduler.Lane` | 부하가 높은 독립 서브시스템(매치메이커, 채팅 허브, 리더보드) | 컴포넌트 내부 불필요 |
| **3. 키별 순차 레인** | `component.WithKeyedScheduler(fn)`<br>`component.WithUIDScheduler()`<br>`component.WithSessionScheduler()` | `scheduler.KeyedQueue[string]` | CPU 코어 전반에 걸친 방별·플레이어별·길드별 병렬화 | 키별 불필요 |
| **4. 무상태 동시 실행** | `component.WithConcurrent()` | 요청별 고루틴 | 순수 I/O 게이트웨이, 인증 검증기, 읽기 전용 DB/HTTP 프록시 | 무상태 또는 스레드 안전 필수 |
| **사용자 정의 리졸버** | `component.WithSchedulerResolver(fn)` | 임의의 `scheduler.Scheduler` | 동적 세션별 레인 라우팅(예: `scheduler.Lane` 또는 `actor.Lane(roomID)`로 직접 라우팅) | 대상 레인 내부 불필요 |

```go
reg := component.NewRegistry()

// 티어 1: 전역 단일 고루틴 루프 (기본값)
reg.Register(NewLobby())

// 티어 2: 매치메이킹을 위한 전용 순차 고루틴
reg.Register(NewMatchMaker(), component.WithDedicatedScheduler())

// 티어 3: 세션에 저장된 room_id당 하나의 순차 레인
reg.Register(NewRoomService(), component.WithKeyedScheduler(func(s *session.Session) string {
	return s.String("room_id")
}))

// 티어 3 단축 옵션: UID별 또는 세션 ID별로 엄격하게 직렬화
reg.Register(NewInventory(), component.WithUIDScheduler())
reg.Register(NewSessionGate(), component.WithSessionScheduler())

// 티어 4: 무상태 I/O를 위한 요청별 고루틴 실행
reg.Register(NewAuthProxy(), component.WithConcurrent())

// 사용자 정의 리졸버: 외부 Actor 또는 방 Lane으로 직접 라우팅
reg.Register(NewArena(), component.WithSchedulerResolver(func(s *session.Session) scheduler.Scheduler {
	return arenaActor.Lane(s.String("arena_id"))
}))
```

### 레인 바인딩 타이머

전역 타이머(`scheduler.Every`, `scheduler.After`, `scheduler.Repeat`, `scheduler.ScheduleCondition`)는 `scheduler.Global()`에서 실행됩니다. 전용 `scheduler.Lane`, `scheduler.KeyedQueue[K]`, 또는 `scheduler.Actor[K, S]`를 소유한 경우, 타이머 콜백이 엔티티 상태 변경과 **동일한 순차 레인**에서 실행되도록 반드시 해당 레인의 메서드를 통해 타이머를 등록하십시오(`lane.Every`, `lane.After`, `queue.Every`, `queue.After`, `actor.Every`, `actor.After`).

## 4. `scheduler.Async` 및 `Result[T]`를 활용한 레이스 프리 비동기 I/O

**순차 레인(티어 1–3)의 황금률**: 공유 순차 고루틴을 SQL, Redis, HTTP 또는 디스크 I/O로 절대로 블로킹하지 마십시오.

Nano는 `scheduler.Async[T](ctx, fn) *scheduler.Result[T]`와 두 가지 실용적인 소비 패턴을 제공합니다.

### 패턴 A: 논블로킹 동일 레인 후속 실행 (`.Then` / `ThenMap`)

공유 순차 레인(`Global()`, `WithDedicatedScheduler()`, 방 키별 레인 등)에서는 `.Then(...)`을 사용하여 I/O가 백그라운드에서 실행되는 동안에도 레인이 다른 플레이어 요청을 계속 처리하도록 유지하십시오. 백그라운드 작업이 끝나면 Nano가 `ctx`에서 캡처한 **정확히 원래의 스케줄러 레인**으로 `.Then(...)`을 자동 마샬링합니다.

```go
func (a *Account) LoadProfile(ctx context.Context, s *session.Session, req *LoadProfileReq) error {
	scheduler.Async(ctx, func(ctx context.Context) (*Profile, error) {
		// 워커 고루틴에서 실행되며 클라이언트 연결이 끊기면 ctx가 자동 취소됩니다.
		return a.repo.Fetch(ctx, req.UserID)
	}).Then(func(profile *Profile, err error) error {
		// Account의 정확한 순차 레인으로 돌아와 실행됩니다!
		if err != nil {
			return err // 이 레인의 nano.WithErrorHandler로 자동 전달됩니다.
		}
		a.online[req.UserID] = profile
		return s.Respond(ctx, &LoadProfileResp{Profile: profile})
	})
	return nil
}
```

최종 `.Then(...)`이나 `.Await(ctx)` 이전에 타입 변환을 연결하려면 `scheduler.ThenMap(res, transformFn)`을 사용하십시오.

> [!IMPORTANT]
> `ctx`는 불변 요청 MID를 유지하므로, 쿼리가 진행되는 동안 클라이언트가 추가 요청을 다섯 개 더 보냈더라도 `.Then(...)` 내부에서 `s.Respond(ctx, ...)`를 호출하면 항상 정확히 원래 요청에 응답합니다. 또한 `.Then(...)`에서 오류를 반환하면 동일한 `ctx`, `s`, `route`와 함께 `nano.WithErrorHandler`로 직접 라우팅됩니다.

### 패턴 B: 직선형 `Await(ctx)`

무상태 동시 핸들러(`component.WithConcurrent()`)나 다른 사용자를 막지 않고 단일 사용자의 I/O만 대기해도 되는 UID별/세션별 레인에서는 여러 비동기 작업을 병렬 팬아웃한 뒤 `.Await(ctx)`로 합류할 수 있습니다.

```go
func (p *ProfileGateway) Dashboard(ctx context.Context, s *session.Session, req *DashReq) (*DashResp, error) {
	profileRes := scheduler.Async(ctx, func(ctx context.Context) (*Profile, error) {
		return p.profiles.Fetch(ctx, req.UserID)
	})
	walletRes := scheduler.Async(ctx, func(ctx context.Context) (*Wallet, error) {
		return p.wallets.Fetch(ctx, req.UserID)
	})

	profile, err := profileRes.Await(ctx)
	if err != nil {
		return nil, err
	}
	wallet, err := walletRes.Await(ctx)
	if err != nil {
		return nil, err
	}
	return &DashResp{Profile: profile, Wallet: wallet}, nil
}
```

전역 루프에 저수준으로 작업을 직접 예약할 때는 `scheduler.Post(task)`와 `scheduler.PostContext(ctx, task)`도 사용할 수 있습니다.

## 5. `KeyedQueue[K]` 및 `Actor[K, S]`를 통한 엔티티 상태 소유권

### `scheduler.KeyedQueue[K]`

컴포넌트 핸들러 디스패치 바깥(예: 백그라운드 웹훅, 서비스 간 콜백, 지갑 잔액 갱신)에서 엔티티별 FIFO 실행 순서가 필요할 때는 `scheduler.KeyedQueue[K comparable]`을 사용하십시오.

```go
q := scheduler.NewKeyedQueue[int64]()
defer q.Close()

err := q.Submit(ctx, s.UID(), func() {
	// 이 UID에 대해서는 엄격하게 순차 실행되며, 서로 다른 UID는 병렬로 실행됩니다.
	// 패닉이 발생해도 자동으로 복구되어 레인이 멈추지 않습니다.
})
```

`KeyedQueue`는 단방향 `Enqueue(key, fn)`, 컨텍스트 인지 `Submit(ctx, key, fn)`, 레인 바인딩 `After`/`Every`, `Lane(key)`, `ActiveKeys()`, 패닉 격리, 유휴 키 레인의 자동 회수를 지원합니다.

### `scheduler.Actor[K, S]`

상태 저장 도메인 엔티티(매치, 방, 길드, 경매 등)의 경우 `scheduler.Actor[K, S]`가 `KeyedQueue[K]`와 팩토리 함수를 통한 지연 엔티티 생성을 결합합니다. 호출자는 Actor의 레인 외부에서 `S`의 원시 포인터를 직접 보유하지 않으므로 구조적으로 데이터 레이스가 제거됩니다.

```go
type RoomState struct {
	ID      string
	Players map[int64]string
	Tick    int
}

rooms := scheduler.NewActor(func(roomID string) *RoomState {
	return &RoomState{ID: roomID, Players: make(map[int64]string)}
})
defer rooms.Close()

// 엔티티 순차 레인에 대한 타입 지정 요청-응답:
count, err := scheduler.Do(ctx, rooms, "room-42", func(st *RoomState) (int, error) {
	st.Players[s.UID()] = "ready"
	return len(st.Players), nil
})

// 단방향 상태 변경, 오류를 반환하는 Exec, 레인 바인딩 타이머 및 제거:
_ = rooms.Post("room-42", func(st *RoomState) { st.Tick++ })
_ = rooms.Exec(ctx, "room-42", func(st *RoomState) error { return nil })
tickTimer := rooms.Every("room-42", 100*time.Millisecond, func(st *RoomState) { st.Tick++ })
defer tickTimer.Stop()
_ = rooms.Delete("room-42")
```

## 6. 위치 투명한 컴포넌트 간 호출 (`s.Call` & `s.Notify`)

Nano의 `s.Call(ctx, "Service.Method", req, &resp)`는 `"Service"`가 같은 Unified 바이너리에 있든 클러스터의 별도 Domain 노드에 있든 완전히 동일하게 동작합니다.

```go
func (l *Lobby) QuickMatch(ctx context.Context, s *session.Session, req *QuickMatchReq) (*QuickMatchResp, error) {
	var invResp InventoryResp
	if err := s.Call(ctx, "Inventory.CheckTicket", &TicketReq{UID: s.UID()}, &invResp); err != nil {
		return nil, err
	}
	if !invResp.Valid {
		return nil, ErrNoTicket
	}
	s.Set("ticket_id", invResp.TicketID)
	// Domain 노드에서는 QuickMatch가 반환될 때 세션 변경 사항이 Edge로 자동 동기화됩니다!
	return &QuickMatchResp{Matched: true}, nil
}
```

Nano가 내부적으로 `s.Call`을 안전하게 디스패치하는 방식은 다음과 같습니다.

1. **로컬 컴포넌트, 다른 레인**: 호출을 대상 컴포넌트의 스케줄러 레인으로 디스패치하고 `ctx` 취소를 준수하며 결과를 대기합니다.
2. **로컬 컴포넌트, 동일한 레인**: `scheduler.LaneIDFromContext(ctx)`와 대상 레인 ID를 비교합니다. 호출자가 **이미 정확히 같은 순차 레인에서 실행 중**이라면(예: `scheduler.Global()` 위의 기본 티어 컴포넌트 두 개 사이), 블로킹된 레인에 다시 큐잉하는 대신 **인라인 실행**하여 자기 데드락을 자동으로 방지합니다.
3. **원격 컴포넌트 (클러스터 모드)**: 고정 `s.Router()`, `WithRemoteServiceRoute` 또는 로드 밸런싱을 통해 대상 Domain 노드를 선택하고, `ctx` 데드라인을 전파하며 gRPC로 요청을 포워딩한 뒤 타입 지정 응답이나 원격 오류를 디코딩합니다.

### 자동 더티 세션 동기화 및 `s.Notify`

- **자동 더티 동기화**: `s.Bind(uid)`, `s.Set(k, v)`, `s.Delete(k)`를 호출하면 세션이 자동으로 더티 상태로 표시됩니다. Domain 노드에서 핸들러가 끝나면 클러스터 디스패치가 자동으로 `s.SyncIfDirty()`를 호출해 갱신된 UID와 KV 상태를 원본 Edge 노드로 푸시합니다. 핸들러 도중에 해당 상태를 참조할 다른 원격 서비스를 호출하기 전에 즉시 반영해야 할 때만 명시적으로 `s.Sync()`를 호출하십시오.
- **단방향 알림**: 응답 페이로드가 필요 없을 때는 `s.Notify("Analytics.Track", event)`를 사용하십시오(라우팅 및 전송 오류는 호출자에게 반환됩니다).

사용자 정의 샤딩, 장애 조치, 확장 가능한 `cluster.Discovery`에 대한 자세한 내용은 [분산 클러스터링](./clustering.md) 가이드를 참고하십시오.

## 7. 횡단 관심사: 미들웨어, 파이프라인 및 오류 처리

Nano는 전송 계층 프레이밍 훅과 핸들러 수준 인터셉션을 분리합니다.

- **래핑 방식 미들웨어 (`nano.WithMiddleware`)**: 3인자 `pipeline.HandlerFunc`(`func(ctx context.Context, s *session.Session, msg *pipeline.Message) error`)으로 로컬 핸들러 실행을 감쌉니다. 지연 시간 측정, 구조화 로깅, OpenTelemetry 스팬, 속도 제한(rate limiting), 라우트 단위 인가 처리에 적합합니다.
- **메시지 파이프라인 (`nano.WithPipeline`)**:
  - `Inbound()`: 핸들러 디스패치 전에 실행되며, 오류를 반환하면 실행을 즉시 중단(short-circuit)합니다.
  - `Outbound()`: 아웃바운드 `Push`/`Respond` 인코딩 전에 실행되며, 페이로드 압축, 암호화, 대역폭 집계에 적합합니다.
- **중앙 집중식 오류 처리 (`nano.WithErrorHandler`)**:

```go
nano.WithErrorHandler(func(ctx context.Context, s *session.Session, route string, err error) {
	log.Printf("route=%s sid=%d err=%v", route, s.ID(), err)
	if _, ok := session.MIDFromContext(ctx); ok {
		_ = s.Respond(ctx, &ErrorResp{Message: err.Error()})
	}
})
```

`WithErrorHandler`는 핸들러가 반환한 모든 non-nil 오류, 복구된 핸들러 패닉, **그리고** `Result.Then` 후속 콜백이 반환한 모든 non-nil 오류까지 전달받습니다. 항상 핸들러의 스케줄러 레인에서 실행되므로 `s.Respond(ctx, ...)`로 응답하는 것이 완전히 안전합니다.

## 8. 브로드캐스트 팬아웃 (`nano.Group`) 및 단위 테스트 (`nanotest`)

### `nano.Group`을 활용한 병합 브로드캐스트

여러 세션에 푸시할 때는 항상 `nano.Group`을 사용하십시오.

- `Group.Broadcast(route, v)`는 설정된 `codec.Codec`으로 `v`를 한 번만 직렬화하여 모든 멤버에게 푸시합니다.
- `Group.Multicast(route, v, filter)`는 `v`를 한 번만 직렬화하여 `filter(s)`가 `true`를 반환하는 세션에만 푸시합니다.
- 분산 클러스터 환경에서 `Group`은 Domain 세션들을 원본 Edge 노드별로 묶어 `N`번의 개별 RPC 대신 Edge당 하나의 `HandleBatchPush` RPC로 전송합니다.
- 만료된 참조가 남지 않도록 `OnSessionClosed(s *session.Session)`(`component.SessionCloser`) 내부에서 멤버십을 정리하십시오.

### `nanotest`를 활용한 빠르고 소켓 없는 단위 테스트

`nanotest` 패키지를 사용하면 핸들러, 미들웨어 및 비동기 흐름을 수 밀리초 만에 결정론적으로 테스트할 수 있습니다.

```go
s, entity := nanotest.NewSession()
ctx := nanotest.NewRequestContext(s, 42, "room.join", scheduler.Global())

resp, err := room.Join(ctx, s, &JoinReq{Room: "alpha"})
// resp, entity.FindResponseByMID(42), entity.FindResponseByRoute("onMembers"),
// entity.Kicked(), entity.KickReason(), entity.Closed() 등을 검증할 수 있습니다.
```
