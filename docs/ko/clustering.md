---
title: "분산 클러스터링"
description: "gRPC 라우팅, Session.Call, Session.Sync, 사용자 정의 샤딩 및 확장 가능한 서비스 디스커버리를 통해 Coordinator, Gate, Backend 노드로 Nano를 수평 확장합니다."
group: production
order: 10
---

# 분산 클러스터링

Nano는 컴포넌트 핸들러를 다시 작성하지 않고도 단일 단독 서버에서 멀티 노드 분산 클러스터로 손쉽게 확장할 수 있습니다. 클라이언트 연결은 **Gate** 노드에서 종단되며, 게임플레이 및 도메인 서비스는 gRPC로 연결된 수평 확장 가능한 **Backend** 노드에서 실행됩니다.

![Nano 아키텍처](../../media/architecture.svg)

## 노드 역할

| 역할 | 설정 | 책임 |
| --- | --- | --- |
| **Coordinator** | `nano.WithCoordinator()` | 클러스터 멤버십을 유지하고 `NewMember` / `DelMember` 업데이트를 브로드캐스트하며, 피어 하트비트를 모니터링(`4 * Heartbeat` 초과 시 제거)하고 Coordinator 재시작 후 피어를 자동으로 재등록합니다. |
| **Gate** | `nano.WithAdvertiseAddr(coordinator)` + `nano.WithClientAddr(addr)` | TCP, TLS, WebSocket 또는 하이브리드 클라이언트 연결을 종단하고, 핸드셰이크/하트비트를 처리하며, Snowflake 세션 ID를 할당하고 원격 라우트를 gRPC로 백엔드 노드에 포워딩합니다. |
| **Backend** | `nano.WithAdvertiseAddr(coordinator)` (`ClientAddr` 미설정) | 상태 저장 또는 무상태 도메인 컴포넌트(`Room`, `Match`, `Inventory`, `Chat`)를 호스팅하고, 원본 Gate 노드를 통해 클라이언트에게 투명하게 응답 및 푸시를 전송합니다. |

> [!IMPORTANT]
> 여러 Gate 노드를 운영하는 경우 클러스터 전역에서 고유한 세션 ID를 보장하기 위해 각 Gate마다 `nano.WithNodeID(id)`로 고유한 Snowflake 노드 ID를 할당해야 합니다.

## 최소 클러스터 구성

> [!TIP]
> [`nano init --template cluster`](./cli.md)를 사용하면 `nano.yaml`과 Docker Compose가 포함된 완전한 Coordinator + Gate + Room 클러스터를 스캐폴딩하고 `nano dev`로 모든 노드를 로컬에서 실행할 수 있습니다.

```go
// 1. Coordinator 노드
nano.Listen("coordinator:34567",
	nano.WithCoordinator(),
	nano.WithLabel("coordinator"),
	nano.WithHealthAddr(":18080"),
)

// 2. Backend 노드 ("room" 컴포넌트 호스팅)
nano.Listen("room-1:34580",
	nano.WithAdvertiseAddr("coordinator:34567", 500*time.Millisecond),
	nano.WithLabel("room-1"),
	nano.WithComponents(roomComponents),
	nano.WithHealthAddr(":18082"),
)

// 3. Gate 노드 (:24590에서 클라이언트 연결 종단)
nano.Listen("gate-1:34570",
	nano.WithAdvertiseAddr("coordinator:34567", 500*time.Millisecond),
	nano.WithClientAddr(":24590"),
	nano.WithHybridTransport(true),
	nano.WithNodeID(11),
	nano.WithLabel("gate-1"),
	nano.WithComponents(gateComponents),
	nano.WithHealthAddr(":18081"),
)
```

## 실제 세션 미러링 및 `Session.Sync()`

Gate 노드가 클라이언트 요청 또는 알림을 Backend 노드로 포워딩하면, Nano는 백엔드의 `*session.Session`에 클라이언트의 실제 식별 정보를 미러링합니다.

- `s.ID()`는 Gate의 Snowflake 세션 ID와 일치합니다.
- `s.UID()`는 바인딩된 사용자 ID를 반영합니다.
- `s.RemoteAddr()`은 (`0.0.0.0:0`이 아닌) 실제 클라이언트 네트워크 주소를 반환합니다.

Backend 노드에서 UID를 바인딩(`s.Bind(uid)`)하거나 원본 Gate 노드에 유지되어야 하는 세션 키-값 상태(`s.Set("tier", "vip")`)를 수정한 경우 반드시 **`s.Sync()`**를 호출해야 합니다.

```go
func (r *Room) Join(s *session.Session, req *JoinReq) error {
	if err := s.Bind(req.UID); err != nil {
		return err
	}
	s.Set("room", req.Room)
	if err := s.Sync(); err != nil {
		return err
	}
	return s.Response(&JoinResp{UID: s.UID()})
}
```

## 세션 범위 서비스 간 RPC: `Session.Call` vs `Session.RPC`

Nano의 모든 노드 간 호출은 `*session.Session`에 고정되어 사용자 소유권, 라우팅 친화도(affinity), 라이프사이클 정리가 그대로 유지됩니다.

### 동기식 요청-응답 (`s.Call`)

다른 서비스(Gate → Backend 또는 Backend → Backend)로부터 타입이 지정된 응답이나 구조화된 원격 오류가 필요한 경우 `s.Call(ctx, route, req, &resp)`를 사용합니다.

```go
var resp ComputeResp
err := s.Call(ctx, "room.Compute", &ComputeReq{Text: "ping"}, &resp)
if err != nil {
	return err // 라우팅 오류, RPC 타임아웃, 원격 핸들러 오류를 모두 전달
}
```

### 단방향 알림 (`s.RPC`)

응답 페이로드가 필요 없는 비동기 알림에는 `s.RPC(route, payload)`를 사용합니다. 라우팅 및 전송 오류는 호출자에게 직접 반환됩니다.

```go
if err := s.RPC("audit.RecordLogin", &LoginEvent{UID: s.UID()}); err != nil {
	log.Printf("audit RPC failed: %v", err)
}
```

모든 노드 간 gRPC 호출은 `nano.WithRPCTimeout`(기본값 `10s`)으로 설정된 데드라인을 준수합니다.

## 고정 라우팅(Sticky Routing)과 사용자 정의 샤딩

세션이 특정 서비스 이름의 백엔드 인스턴스와 한 번 통신하면 Nano는 해당 바인딩을 `s.Router()`에 기록하여 이후 요청도 동일한 상태 저장 인스턴스로 고정(sticky) 라우팅합니다.

결정론적 샤딩(예: `s.UID()` 또는 매치 ID를 해싱하여 여러 `room` 샤드로 분배)을 구현하려면 `nano.WithRemoteServiceRoute`를 등록하십시오.

```go
nano.WithRemoteServiceRoute(func(
	service string,
	s *session.Session,
	members []*clusterpb.MemberInfo,
) *clusterpb.MemberInfo {
	if len(members) == 0 {
		return nil
	}
	sorted := append([]*clusterpb.MemberInfo(nil), members...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].ServiceAddr < sorted[j].ServiceAddr
	})
	key := s.UID()
	if key <= 0 {
		key = s.ID()
	}
	return sorted[key%int64(len(sorted))]
})
```

활성 세션을 다른 샤드로 이전해야 하는 경우(예: 방 이동)에는 `s.Router().Delete("room")`으로 기존 고정 라우팅 항목을 삭제하십시오.

## Gate 간 일괄 팬아웃

백엔드 컴포넌트가 `group.Broadcast(route, v)` 또는 `group.Multicast(route, v, filter)`를 호출하면 다음 순서로 동작합니다.

1. Nano가 `v`를 한 번만 직렬화합니다.
2. 세션들을 각자의 원본 `gateAddr` 기준으로 그룹화합니다(`session.BatchPusher`).
3. 플레이어당 하나씩 RPC를 보내는 대신 **Gate 노드당 하나의 `HandleBatchPush` gRPC 호출**을 전송하여 대규모 방이나 월드 브로드캐스트 시 노드 간 트래픽을 대폭 절감합니다.

## 장애 복구 및 우아한 정리

- **백엔드 장애 조치(Failover)**: 백엔드가 `4 * Heartbeat` 동안 하트비트를 보내지 않으면 Coordinator가 해당 노드를 제거하고 모든 피어에 `DelMember`를 브로드캐스트합니다. 모든 Gate는 `s.Router()`에서 장애 노드를 가리키는 만료된 고정 바인딩을 자동으로 무효화하여 활성 클라이언트 세션이 정상 백엔드로 투명하게 재라우팅되도록 합니다.
- **Coordinator 재시작 자가 복구**: 기존 Gate 및 Backend 피어들은 주기적 하트비트를 계속 전송하며, Coordinator가 재시작되면 활성 클라이언트 연결을 끊지 않고 자동으로 재등록합니다.
- **연쇄 `SessionClosed` 전파**: 클라이언트 연결이 끊어지거나 Gate가 `SIGTERM`을 수신해 `Node.Shutdown()`을 실행하면, Nano는 해당 세션이 실제로 방문했던 백엔드 노드에 대해서만 `SessionClosed`를 전달합니다. 백엔드 노드 역시 `s.Router()`에 기록된 하위 피어들로 `SessionClosed`를 연쇄 전파하여 다중 홉 호출 체인 전반에서 세션 누수가 전혀 발생하지 않도록 보장합니다.

## 확장 가능한 서비스 디스커버리 (`cluster.Discovery`)

Nano의 내장 Coordinator 노드 대신 etcd, Consul, NATS, Kubernetes Endpoints 같은 외부 레지스트리를 사용하려면 `cluster.Discovery`를 구현하고 `nano.WithDiscovery(d)`로 전달하십시오.

```go
type Discovery interface {
	Register(ctx context.Context, self *clusterpb.MemberInfo) ([]*clusterpb.MemberInfo, error)
	Unregister(ctx context.Context, serviceAddr string) error
	Watch(onAdd func(*clusterpb.MemberInfo), onRemove func(serviceAddr string))
	Close() error
}
```

`WithDiscovery`가 설정되면 각 노드는 사용자 정의 디스커버리 구현체에 직접 등록하며, 고정 라우트 자동 무효화 기능과 함께 `onAdd` 및 `onRemove` 콜백에 동적으로 반응합니다.

공식 및 커뮤니티 서드파티 서비스 디스커버리 플러그인(etcd, Consul, NATS, Kubernetes)은 코어 `nano-ecosystem/nano`에 외부 레지스트리 의존성을 추가하지 않도록 [Nano Ecosystem](https://github.com/nano-ecosystem) 조직에서 관리됩니다.
