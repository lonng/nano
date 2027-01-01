---
title: "시작하기"
description: "컴포넌트, 핸들러, 세션, 그룹, 미들웨어를 활용해 첫 번째 실시간 Nano 서버를 구축합니다."
group: start
order: 10
---

# Nano 시작하기

이 가이드에서는 Nano로 완전한 실시간 서버를 처음부터 구축하는 과정을 단계별로 안내합니다. WebSocket과 TCP를 동시에 지원하는 채팅방을 구현하며 컴포넌트, 핸들러, 세션, 그룹, 미들웨어, 그리고 체계적인 오류 처리까지 Nano의 핵심 기능을 모두 다룹니다.

## 사전 준비

- **Go 1.26 이상**
- Go 모듈에 대한 기본 이해

이 튜토리얼의 전체 실행 코드는 [`examples/demo/chat`](../../examples/demo/chat)에서 확인할 수 있습니다.

## 설치

```bash
go get github.com/nano-ecosystem/nano
```

`nano.yaml`, 미들웨어, 상태 점검 프로브, 단위 테스트가 포함된 프로젝트를 몇 초 만에 스캐폴딩하려면 공식 [`nano` CLI](./cli.md)도 함께 설치할 수 있습니다.

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano init --template unified mygame
```

## 핵심 개념

### 컴포넌트

Nano 애플리케이션은 느슨하게 결합된 여러 **컴포넌트(Component)**로 조립됩니다. 모든 컴포넌트는 네 가지 라이프사이클 훅을 제공하는 `component.Component` 인터페이스를 구현합니다.

- `Init()` — 서버가 클라이언트 트래픽을 수락하기 전에 시작 시점에서 실행됩니다.
- `AfterInit()` — 등록된 모든 컴포넌트의 `Init()`이 완료된 후 실행됩니다.
- `BeforeShutdown()` — 서버 종료가 시작될 때 등록된 역순으로 실행됩니다.
- `Shutdown()` — 모든 `BeforeShutdown()` 훅이 완료된 후 등록된 역순으로 실행됩니다.

`component.Base`를 임베딩하면 기본 빈(no-op) 구현을 상속받으므로 필요한 훅만 선택적으로 오버라이드할 수 있습니다.

```go
type Room struct {
	component.Base
	group *nano.Group
}
```

### 핸들러

**핸들러(Handler)**는 클라이언트 메시지를 처리하는 컴포넌트의 외부 노출(exported) 메서드입니다. 메서드가 다음 두 시그니처 중 하나와 일치하면 Nano가 리플렉션을 통해 자동으로 핸들러를 탐색합니다.

```go
// 타입이 지정된 페이로드 핸들러 (설정된 Serializer로 자동 역직렬화)
func (r *Room) Message(s *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

// 원시 페이로드 핸들러 (와이어 바이트를 직접 수신)
func (r *Room) Ping(s *session.Session, raw []byte) error {
	return s.Response(raw)
}
```

Nano는 기본적으로 Protocol Buffers(`serialize/protobuf`)를 사용합니다. JSON을 사용하려면 `nano.WithSerializer(json.NewSerializer())` 옵션을 전달하십시오.

### 라우트

**라우트(Route)**는 핸들러 또는 푸시 이벤트를 식별하는 주소입니다.

- **클라이언트 → 서버 라우트**: `<Service>.<Handler>` 형식을 사용합니다(예: `room.message`, `Room.Message`). `component.WithName` 및 `component.WithNameFunc`로 이름을 사용자 정의할 수 있습니다.
- **서버 → 클라이언트 라우트**: 클라이언트가 처리할 푸시 이벤트를 식별합니다(예: `onMessage`, `onNewUser`).

### 세션

`*session.Session`은 활성 클라이언트 연결을 나타냅니다. 다음과 같은 기능을 제공합니다.

- 전역적으로 고유한 Snowflake ID(`s.ID()`) 및 선택적 사용자 바인딩(`s.Bind(uid)` / `s.UID()`)
- 스레드 안전한 연결별 키-값 상태 저장소(`s.Set`, `s.String`, `s.Int64`, `s.State`, `s.Restore`)
- 클라이언트 메시징(`s.Response`, `s.Push`, `s.Kick("reason")`) 및 클러스터 RPC(`s.Call`, `s.RPC`, `s.Sync`)
- 전역 라이프사이클 훅(`session.Lifetime.OnClosed`, `session.Lifetime.OnBound`)

### 그룹

`*nano.Group`은 `Broadcast` 및 조건부 `Multicast`를 통해 효율적인 팬아웃(fan-out)을 수행할 수 있도록 이름이 지정된 세션 집합을 관리합니다. 호출당 페이로드를 한 번만 직렬화하여 일치하는 모든 세션에 푸시합니다. 클러스터 모드에서는 동일한 Edge 노드에 속한 세션으로 향하는 푸시를 자동으로 단일 일괄 RPC(`HandleBatchPush`)로 병합합니다.

### 메시지 유형

| 유형 | 방향 | 설명 |
| --- | --- | --- |
| **Request** | 클라이언트 → 서버 | 메시지 ID로 상관관계를 추적합니다. 서버는 `s.Response(v)`로 응답합니다. |
| **Response** | 서버 → 클라이언트 | 일치하는 메시지 ID를 통해 클라이언트의 `Request`에 응답합니다. |
| **Notify** | 클라이언트 → 서버 | 응답을 기대하지 않는 단방향(fire-and-forget) 메시지입니다. |
| **Push** | 서버 → 클라이언트 | `s.Push`, `Group.Broadcast`, `Group.Multicast`로 전송하는 서버 주도 이벤트입니다. |

## 채팅 서버 구축하기

아래 예제는 `nano.WithHybridTransport(true)`를 사용해 `:3250` 포트에서 순수 TCP와 WebSocket 클라이언트를 모두 수락하며, `nano.WithMiddleware`로 핸들러 지연 시간을 기록하고 `nano.WithErrorHandler`로 구조화된 오류를 반환합니다.

```go
package main

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/serialize/json"
	"github.com/nano-ecosystem/nano/session"
)

type (
	Room struct {
		component.Base
		group *nano.Group
		timer *scheduler.Timer
	}

	UserMessage struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	}

	NewUser struct {
		Content string `json:"content"`
	}

	AllMembers struct {
		Members []int64 `json:"members"`
	}

	JoinResponse struct {
		Code   int    `json:"code"`
		Result string `json:"result"`
	}

	ErrorResponse struct {
		Error string `json:"error"`
	}
)

func NewRoom() *Room {
	return &Room{group: nano.NewGroup("room")}
}

func (r *Room) AfterInit() {
	session.Lifetime.OnClosed(func(s *session.Session) {
		_ = r.group.Leave(s)
	})
	r.timer = scheduler.NewTimer(time.Minute, func() {
		log.Printf("active room members: %d", r.group.Count())
	})
}

func (r *Room) BeforeShutdown() {
	if r.timer != nil {
		r.timer.Stop()
	}
}

func (r *Room) Join(s *session.Session, _ []byte) error {
	if err := s.Bind(s.ID()); err != nil {
		return err
	}
	if err := s.Push("onMembers", &AllMembers{Members: r.group.Members()}); err != nil {
		return err
	}
	if err := r.group.Broadcast("onNewUser", &NewUser{
		Content: fmt.Sprintf("User %d joined the room", s.UID()),
	}); err != nil {
		return err
	}
	if err := r.group.Add(s); err != nil {
		return err
	}
	return s.Response(&JoinResponse{Result: "success"})
}

func (r *Room) Message(_ *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

func main() {
	components := &component.Components{}
	components.Register(
		NewRoom(),
		component.WithName("room"),
		component.WithNameFunc(strings.ToLower),
	)

	nano.Listen(":3250",
		nano.WithHybridTransport(true),
		nano.WithWSPath("/nano"),
		nano.WithCheckOriginFunc(func(_ *http.Request) bool { return true }),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithComponents(components),
		nano.WithHealthAddr(":18080"),
		nano.WithMiddleware(func(next pipeline.HandlerFunc) pipeline.HandlerFunc {
			return func(s *session.Session, msg *pipeline.Message) error {
				start := time.Now()
				err := next(s, msg)
				log.Printf("route=%s sid=%d duration=%s err=%v", msg.Route, s.ID(), time.Since(start), err)
				return err
			}
		}),
		nano.WithErrorHandler(func(s *session.Session, _ string, err error) {
			if s.LastMid() > 0 {
				_ = s.Response(&ErrorResponse{Error: err.Error()})
			}
		}),
	)
}
```

## 서버 테스트하기

Pomelo 호환 WebSocket/TCP SDK를 사용하거나 Nano의 멀티 전송 계층 테스트 클라이언트(`tests/e2e/client`)를 사용해 Go 코드에서 직접 서버에 연결할 수 있습니다.

```go
ctx := context.Background()
c, err := client.DialWS(ctx, "ws://127.0.0.1:3250/nano")
// 또는 완전히 동일한 포트에서 순수 TCP로 연결:
// c, err := client.DialTCP(ctx, "127.0.0.1:3250")
```

`nano.WithHealthAddr(":18080")`로 설정한 상태 점검 서버를 통해 언제든지 런타임 진단 정보를 확인할 수 있습니다.

```bash
curl http://127.0.0.1:18080/healthz
curl http://127.0.0.1:18080/readyz
curl http://127.0.0.1:18080/stats
```

## 다음 단계

- [Nano CLI](./cli.md)에서 Unified 또는 멀티 노드 클러스터를 스캐폴딩하고 `nano dev` 및 `nano stats`로 로컬에서 실행하는 방법을 확인하십시오.
- [설계 패턴](./design_patterns.md)에서 단일 고루틴 스케줄링, 비동기 I/O, `LocalScheduler`, `KeyedQueue`를 살펴보십시오.
- [통신 프로토콜](./communication_protocol.md)과 [라우트 압축](./route_compression.md)에서 와이어 프레이밍 구조를 이해하십시오.
- [분산 클러스터링](./clustering.md)에서 Unified, Seed, Edge, Domain 노드로 수평 확장하는 방법을 확인하십시오.
