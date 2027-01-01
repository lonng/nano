---
title: "설계 패턴"
description: "Nano로 락 프리(lock-free) 구조의 확장 가능하고 프로덕션 수준의 서버를 구축하기 위한 권장 아키텍처 패턴을 소개합니다."
group: start
order: 20
---

# 설계 패턴

이 가이드는 Nano로 깔끔하고 처리량이 높은 서버를 구축하기 위한 검증된 아키텍처 패턴을 정리합니다.

## 1. 컴포넌트 라이프사이클과 의존성 구성

도메인 로직은 응집도 높은 컴포넌트 단위(예: `Auth`, `Lobby`, `Room`, `Inventory`)로 분리하십시오. `component.Base`를 임베딩하고 라이프사이클 단계를 명확하게 구분하는 것이 좋습니다.

- **`Init()`**: 내부 맵을 할당하고 의존성을 연결합니다.
- **`AfterInit()`**: `session.Lifetime.OnClosed` / `OnBound` 콜백을 등록하고, `scheduler.NewTimer` 작업을 시작하며, 이미 초기화된 다른 컴포넌트를 상호 참조합니다.
- **`BeforeShutdown()`**: 타이머를 중지하고, 변경된 상태를 플러시하며, 연결된 플레이어에게 종료 알림을 보냅니다.
- **`Shutdown()`**: 외부 연결 풀(데이터베이스, 캐시, 메시지 큐 등)을 닫습니다.

Nano는 Go의 `defer` 의미론과 동일하게 등록된 역순으로 `BeforeShutdown`과 `Shutdown`을 호출합니다.

## 2. 단일 고루틴 로직 모델과 비동기 I/O

기본적으로 Nano는 모든 컴포넌트 핸들러와 `scheduler.Timer` 콜백을 단일 메인 로직 고루틴(`scheduler.Sched`)에서 순차적으로 실행합니다.

- **장점**: 핸들러와 타이머 내부에서 뮤텍스나 데드락 위험 없이 도메인 상태(플레이어 맵, 방 정보, 매치 상태 등)를 직접 수정할 수 있습니다.
- **원칙**: 스케줄러 고루틴에서는 절대로 블로킹 I/O(SQL, Redis, HTTP 등)를 수행하지 마십시오. 블로킹 작업은 별도의 워커 고루틴에서 실행한 뒤, `scheduler.PushTask`를 사용해 후속 처리를 스케줄러로 다시 전달해야 합니다.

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
> 비동기 호출이 진행되는 동안 동일한 세션에서 후속 요청이 들어와 상관관계 ID를 덮어쓰지 않도록, 고루틴을 생성하기 전에 `mid := s.LastMid()`를 캡처하고 `s.ResponseMID(mid, ...)`로 응답하십시오.

## 3. `LocalScheduler`를 활용한 핫 컴포넌트 확장

단일 로직 고루틴이 CPU 병목이 되는 경우(예: 수백 개의 활성 매치 룸이 물리 연산이나 AI 틱을 실행하는 경우), `component.WithSchedulerName`을 사용해 컴포넌트를 세션 범위 스케줄러에 바인딩할 수 있습니다.

1. 컴포넌트를 `component.WithSchedulerName("room_sched")` 옵션으로 등록합니다.
2. `scheduler.LocalScheduler`(`Schedule(task scheduler.Task)`) 인터페이스를 구현합니다. 일반적으로 버퍼링된 작업 채널을 소비하는 전용 고루틴으로 구현합니다.
3. 플레이어가 방에 입장할 때 해당 방의 스케줄러를 세션에 연결합니다: `s.Set("room_sched", roomSched)`.

Nano는 해당 컴포넌트의 요청을 세션에 설정된 `LocalScheduler`로 직접 디스패치합니다. 이를 통해 각 방 내부의 상태는 락 프리로 유지하면서도 방 단위의 병렬 실행을 달성할 수 있습니다.

## 4. `scheduler.KeyedQueue[K]`를 활용한 키별 직렬화

여러 고루틴이나 `LocalScheduler` 인스턴스에 걸쳐 동시성 워크로드를 처리할 때, **동일한 엔티티 키**(예: 플레이어 지갑, 길드 금고, 매치 상태)에 대한 연산은 엄격하게 FIFO 순서로 실행되어야 합니다. 이 경우 `scheduler.KeyedQueue[K comparable]`을 사용하십시오.

```go
q := scheduler.NewKeyedQueue[int64]()
defer q.Close()

err := q.Enqueue(s.UID(), func() {
	// 이 UID에 대해서는 엄격하게 순차 실행되며, 서로 다른 UID는 병렬로 실행됩니다.
	// 패닉이 발생해도 자동으로 복구되어 레인이 멈추지 않습니다.
})
```

`KeyedQueue`는 컨텍스트 기반 취소(`EnqueueContext`), 패닉 격리, 유휴 키 레인의 자동 회수를 지원합니다.

## 5. 횡단 관심사: 미들웨어 vs 파이프라인

Nano는 상호 보완적인 두 가지 인터셉트 계층을 제공합니다.

- **래핑 방식 미들웨어 (`nano.WithMiddleware`)**: 로컬 핸들러 실행을 감쌉니다(`func(next pipeline.HandlerFunc) pipeline.HandlerFunc`). 지연 시간 측정, 구조화 로깅, 트레이싱 스팬, 패닉 인지 오류 보강, 라우트 단위 인가 처리에 적합합니다.
- **메시지 파이프라인 (`nano.WithPipeline`)**:
  - `Inbound()`: 핸들러 디스패치 전에 실행되며, 오류를 반환하면 실행을 즉시 중단(short-circuit)합니다.
  - `Outbound()`: 아웃바운드 `Push`/`Response` 인코딩 전에 실행되며, 페이로드 압축, 암호화, 대역폭 집계에 적합합니다.
- **중앙 집중식 오류 처리 (`nano.WithErrorHandler`)**: 핸들러가 반환한 모든 non-nil 오류**와** 복구된 핸들러 패닉을 전달받습니다. 핸들러의 스케줄러 고루틴에서 실행되므로 `s.Response`를 통해 안전하게 일관된 오류 응답을 전송할 수 있습니다.

## 6. `nano.Group`을 활용한 브로드캐스트 팬아웃

여러 세션에 브로드캐스트하거나 멀티캐스트할 때는 항상 `nano.Group`을 사용하십시오.

- `Group.Broadcast(route, v)`는 `v`를 한 번만 직렬화하여 모든 멤버에게 전달합니다.
- `Group.Multicast(route, v, filter)`는 `v`를 한 번만 직렬화하여 `filter(s)`가 `true`를 반환하는 세션에만 전달합니다.
- 분산 클러스터 환경에서 `Group`은 Domain 세션들을 원본 Edge 노드별로 묶어 `N`번의 개별 푸시 RPC 대신 Edge당 하나의 `HandleBatchPush` RPC로 전송합니다.
- 만료된 참조가 남지 않도록 `session.Lifetime.OnClosed` 내부에서 항상 `group.Leave(s)`를 호출하십시오.

## 7. 분산 세션 소유권과 클러스터 호출

멀티 노드 클러스터 환경에서는 다음 패턴을 따르십시오.

- Domain 노드에서 `s.Bind(uid)`를 호출하거나 원본 Edge 노드에 유지되어야 하는 세션 KV 키를 갱신한 후에는 반드시 `s.Sync()`를 호출하십시오.
- 타입이 지정된 응답과 원격 오류 전파가 필요한 동기식 세션 범위 RPC에는 `s.Call(ctx, "Service.Method", req, &resp)`를 사용하십시오.
- 응답을 받지 않는 단방향 세션 범위 알림에는 `s.RPC("Service.Method", payload)`를 사용하십시오(라우팅 및 전송 오류는 호출자에게 반환됩니다).
- 샤딩, 장애 조치, 확장 가능한 서비스 디스커버리에 대한 자세한 내용은 [분산 클러스터링](./clustering.md) 가이드를 참고하십시오.
