---
title: "분산 클러스터링"
description: "gRPC 라우팅, Session.Call, Session.Sync, 사용자 정의 샤딩 및 확장 가능한 Discovery를 갖춘 Unified Node Architecture로 Unified, Seed, Edge, Domain 노드로 Nano를 확장합니다."
group: production
order: 10
---

# 분산 클러스터링 및 Unified Node Architecture

Nano는 **Unified Node Architecture**를 구현합니다. 모든 프로세스가 동일한 `cluster.Node` 런타임을 실행하며, 비즈니스 로직은 표준 `component.Component` 타입으로 한 번만 작성합니다. 처음에는 모든 역할을 단일 **Unified** 프로세스 안에서 RPC 오버헤드 없이 실행하고, 필요할 때 핸들러를 단 한 줄도 수정하지 않고 gRPC 기반의 **Seed**, **Edge**, **Domain** 노드로 수평 분리할 수 있습니다.

![Nano Unified Node Architecture](../../media/architecture.svg)

## 노드 역할

| 역할 | 설정 | 책임 |
| --- | --- | --- |
| **Unified** | `nano.Listen(addr, nano.WithRegistry(...))` / `nano.WithComponent(...)` (탄력적 수평 확장을 위해 `nano.WithSeed()` + `nano.WithClientAddr(...)` 추가 가능) | 단일 프로세스 안에서 클라이언트 인그레스와 모든 도메인 컴포넌트를 실행합니다. 기본 모드에서는 gRPC 서버를 시작하지 않으며 `s.Call`이 RPC 오버헤드 없이 대상 컴포넌트의 스케줄러 레인으로 로컬 디스패치됩니다. |
| **Seed** | `nano.WithSeed()` | 내장 클러스터 컨트롤 플레인: 클러스터 멤버십을 유지하고 `NewMember` / `DelMember` 업데이트를 브로드캐스트하며, 피어 하트비트를 모니터링(`4 * Heartbeat` 초과 시 제거, 선택적 `nano.WithOnMemberRemoved` 훅 호출)하고 Seed 재시작 후 피어를 자가 복구합니다. 비즈니스 트래픽을 전혀 처리하지 않으며 `nano.WithDiscovery`로 완전히 대체할 수 있습니다. |
| **Edge** | `nano.WithSeedAddr(seed)` (또는 `nano.WithDiscovery`) + `nano.WithClientAddr(addr)` | TCP, TLS, WebSocket, WSS, 하이브리드 또는 사용자 정의 `cluster.Transport` 클라이언트 연결을 종단하는 상태 저장 전송 인그레스입니다. 핸드셰이크/하트비트를 처리하고, Snowflake 세션 ID를 할당하며, 원격 라우트를 gRPC로 포워딩하고 `HandleBatchPush` 브로드캐스트를 팬아웃합니다. |
| **Domain** | `nano.WithSeedAddr(seed)` (또는 `nano.WithDiscovery`) + `nano.WithRegistry(...)` / `nano.WithComponent(...)` (`ClientAddr` 미설정) | 상태 저장 또는 무상태 도메인 컴포넌트(`Room`, `Match`, `Inventory`, `Chat`)를 호스팅하며 원본 Edge 노드를 통해 클라이언트에게 투명하게 응답, 푸시 및 협업하는 내부 클러스터 노드입니다. |

> [!IMPORTANT]
> 여러 Edge 노드를 운영하는 경우 클러스터 전역에서 고유한 세션 ID를 보장하기 위해 각 Edge마다 `nano.WithNodeID(id)`로 고유한 Snowflake 노드 ID를 할당해야 합니다.

## 지원되는 배포 토폴로지

1. **Unified (단일 프로세스 풀스택)**: 하나의 프로세스가 gRPC 오버헤드 없이 클라이언트 연결과 모든 도메인 컴포넌트를 처리합니다. 로컬 개발, 인디 게임, 프로세스 단위 샤딩 렐름(realm-per-process) 배포에 적합합니다.
2. **Elastic Unified (단일 프로세스 시작, 스케일 아웃 준비)**: 하나의 프로세스에 `nano.WithSeed()` + `nano.WithClientAddr(addr)` + `nano.WithRegistry(...)`(또는 `nano.WithComponent(...)`)를 조합합니다. 초기에는 단일 바이너리로 실행하다가 트래픽이 증가하면 해당 프로세스의 `ServiceAddr`를 가리키는 추가 `Edge` 또는 `Domain` 노드를 연결하여 확장할 수 있습니다.
3. **Seed Cluster (외부 의존성 없는 3계층 클러스터)**: 전용 `Seed` 컨트롤 플레인 + 수평 확장되는 `Edge` 인그레스 + 수평 샤딩되는 `Domain` 노드가 gRPC 메시로 직접 통신합니다.
4. **Discovery Mesh (클라우드 네이티브 / Seed 없는 클러스터)**: 내장 `Seed`를 완전히 제외하고 모든 `Edge` 및 `Domain` 노드에 `nano.WithDiscovery(d)`(etcd, Consul, NATS 또는 Kubernetes Endpoints)를 구성합니다.

## 최소 클러스터 구성

> [!TIP]
> [`nano init --template cluster`](./cli.md)를 사용하면 `nano.yaml`과 Docker Compose가 포함된 완전한 Seed + Edge + Room 클러스터를 스캐폴딩하고 `nano dev`로 모든 노드를 로컬에서 실행할 수 있습니다.

```go
// 1. Seed 노드
nano.Listen("seed:24560",
	nano.WithSeed(),
	nano.WithLabel("seed"),
	nano.WithHealthAddr(":28080"),
)

// 2. Domain 노드 ("room" 컴포넌트 호스팅)
nano.Listen("room-1:24562",
	nano.WithSeedAddr("seed:24560", 500*time.Millisecond),
	nano.WithLabel("room-1"),
	nano.WithComponent(&Room{}),
	nano.WithHealthAddr(":28082"),
)

// 3. Edge 노드 (:24590에서 클라이언트 연결 종단)
nano.Listen("edge-1:24561",
	nano.WithSeedAddr("seed:24560", 500*time.Millisecond),
	nano.WithClientAddr(":24590"),
	nano.WithHybridTransport(),
	nano.WithNodeID(1),
	nano.WithLabel("edge-1"),
	nano.WithRegistry(edgeRegistry),
	nano.WithHealthAddr(":28081"),
)
```

## 실제 세션 미러링 및 자동 `Session.Sync()`

Edge 노드가 클라이언트 요청 또는 알림을 Domain 노드로 포워딩하면, Nano는 Domain의 `*session.Session`에 클라이언트의 실제 식별 정보를 미러링합니다.

- `s.ID()`는 Edge 노드의 Snowflake 세션 ID와 일치합니다.
- `s.UID()`는 바인딩된 사용자 ID를 반영합니다.
- `s.RemoteAddr()`은 (`0.0.0.0:0`이 아닌) 실제 클라이언트 네트워크 주소를 반환합니다.

Domain 핸들러가 UID를 바인딩(`s.Bind(uid)`)하거나 세션 키-값 상태(`s.Set`, `s.Delete`, `s.Restore`, `s.Clear`)를 수정할 때마다 세션은 자동으로 더티 상태로 표시되며, 핸들러가 완료된 후 Nano가 자동으로 **`s.SyncIfDirty()`**를 호출해 변경 사항을 원본 Edge 노드에 반영합니다. 핸들러 실행 도중에 즉시 동기화가 필요하거나(예: 하위 서비스 호출 전) 타이머/비동기 콜백 내부에서 상태를 변경한 경우에만 **`s.Sync()`**를 직접 호출하면 됩니다.

```go
func (r *Room) Join(ctx context.Context, s *session.Session, req *JoinReq) (*JoinResp, error) {
	if err := s.Bind(req.UID); err != nil {
		return nil, err
	}
	s.Set("room", req.Room)
	// 이 핸들러가 완료되면 Nano가 자동으로 s.SyncIfDirty()를 호출합니다.
	return &JoinResp{UID: s.UID()}, nil
}
```

Domain 미러는 식별 정보로 시작하며 Edge의 키와 값을 복사하지 않습니다. Sync는 마지막으로 확인된 JSON 값과 비교해 변경 및 삭제된 키만 전송합니다. JSON null은 삭제가 아닙니다. Clear는 해당 미러가 동기화했던 키만 지우며 UID 0은 Edge 바인딩을 해제하지 않습니다. 키별로 마지막에 적용된 변경이 우선하며 여러 키의 원자성은 보장하지 않습니다. 동기화가 실패하거나 겹치면 재시도하세요. 방 참여 정보와 복구 데이터는 별도로 저장하세요.

**롤링 업데이트:** 모든 Edge를 먼저 업그레이드하고 그다음 Domain을 업그레이드하세요. 롤백은 Domain부터 시작합니다. 이전 Domain은 전체 스냅샷을 전송합니다. 이전 Edge가 변경 사항을 확인하지 않으면 새 Domain은 오류를 반환합니다.

## 위치 투명한 호출 및 알림: `Session.Call` vs `Session.Notify`

Nano의 모든 서비스 간 호출은 `*session.Session`에 고정되어, 대상 컴포넌트가 같은 프로세스에서 실행되든 원격 Domain 노드에서 실행되든 사용자 소유권, 라우팅 친화도(affinity), 라이프사이클 정리가 그대로 유지됩니다.

### 동기식 요청-응답 (`s.Call`)

다른 컴포넌트(Unified 프로세스 내부, Edge → Domain, 또는 Domain → Domain)로부터 타입이 지정된 응답이나 구조화된 오류가 필요한 경우 `s.Call(ctx, route, req, &resp)`를 사용합니다.

- **로컬 대상**: 대상 컴포넌트에 설정된 스케줄러 레인으로 디스패치하여(이미 같은 레인이라면 자기 데드락을 피하기 위해 인라인 실행) 원격 호출과 동일한 순차 격리를 유지합니다.
- **원격 대상**: 이 세션의 ID, 바인딩된 UID, 고정 라우터에 연결하여 gRPC로 포워딩합니다.

```go
var resp ComputeResp
err := s.Call(ctx, "room.Compute", &ComputeReq{Text: "ping"}, &resp)
if err != nil {
	return err // 라우팅 오류, RPC 타임아웃, 원격 핸들러 오류를 모두 전달
}
```

### 단방향 알림 (`s.Notify`)

응답 페이로드가 필요 없는 비동기 알림에는 `s.Notify(route, payload)`를 사용합니다. 라우팅 및 전송 오류는 호출자에게 직접 반환됩니다.

```go
if err := s.Notify("audit.RecordLogin", &LoginEvent{UID: s.UID()}); err != nil {
	log.Printf("audit notify failed: %v", err)
}
```

모든 노드 간 gRPC 호출은 `nano.WithRPCTimeout`(기본값 `10s`)으로 설정된 데드라인을 준수합니다.

## 고정 라우팅(Sticky Routing)과 사용자 정의 샤딩

세션이 특정 서비스 이름의 Domain 인스턴스와 한 번 통신하면 Nano는 해당 바인딩을 `s.Router()`에 기록하여 이후 요청도 동일한 상태 저장 인스턴스로 고정(sticky) 라우팅합니다.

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

## Edge 간 일괄 팬아웃

Domain 컴포넌트가 `group.Broadcast(route, v)` 또는 `group.Multicast(route, v, filter)`를 호출하면 다음 순서로 동작합니다.

1. Nano가 `v`를 한 번만 직렬화합니다.
2. 세션들을 각자의 원본 `edgeAddr` 기준으로 그룹화합니다(`session.BatchPusher`).
3. 플레이어당 하나씩 RPC를 보내는 대신 **Edge 노드당 하나의 `HandleBatchPush` gRPC 호출**을 전송하여 대규모 방이나 월드 브로드캐스트 시 노드 간 트래픽을 대폭 절감합니다.

## 장애 복구 및 우아한 정리

- **Domain 장애 조치(Failover)**: Domain 노드가 `4 * Heartbeat` 동안 하트비트를 보내지 않으면 Seed 노드가 해당 노드를 제거하고(설정된 경우 `nano.WithOnMemberRemoved` 훅 호출) 모든 피어에 `DelMember`를 브로드캐스트합니다. 모든 Edge는 `s.Router()`에서 장애 노드를 가리키는 만료된 고정 바인딩을 자동으로 무효화하여 활성 클라이언트 세션이 정상 Domain 노드로 투명하게 재라우팅되도록 합니다.
- **Seed 재시작 자가 복구**: 기존 Edge 및 Domain 피어들은 주기적 하트비트를 계속 전송하며, Seed 노드가 재시작되면 활성 클라이언트 연결을 끊지 않고 자동으로 재등록합니다.
- **연쇄 `SessionClosed` 전파 및 동일 레인 정리**: 클라이언트 연결이 끊어지거나 Edge가 `SIGTERM`을 수신해 `Node.Shutdown()`을 실행하면, Nano는 해당 세션이 실제로 방문했던 Domain 노드에 대해서만 `SessionClosed`를 전달합니다. Domain 노드 역시 `s.Router()`에 기록된 하위 피어들로 `SessionClosed`를 연쇄 전파하여 다중 홉 호출 체인 전반에서 세션 누수가 전혀 발생하지 않도록 보장합니다. 각 노드에서는 `component.SessionCloser`를 구현한 컴포넌트가 메시지 핸들러와 정확히 동일한 순차 스케줄러 레인에서 `OnSessionClosed(s *session.Session)`를 수신하므로 세션별 상태를 레이스 프리로 안전하게 정리할 수 있습니다.

## 확장 가능한 서비스 디스커버리 (`cluster.Discovery`)

Nano의 내장 Seed 노드 대신 etcd, Consul, NATS, Kubernetes Endpoints 같은 외부 레지스트리를 사용하려면 `cluster.Discovery`를 구현하고 `nano.WithDiscovery(d)`로 전달하십시오.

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
