---
title: "시작하기"
description: "컴포넌트, 핸들러, 세션, 그룹, 미들웨어를 활용해 첫 번째 실시간 Nano 서버를 구축합니다."
group: start
order: 10
---

# Nano 시작하기

이 가이드에서는 Nano로 완전한 실시간 서버를 처음부터 구축하는 과정을 단계별로 안내합니다. WebSocket과 TCP를 동시에 지원하는 채팅방을 구현하며 컴포넌트, 표준 3인자 핸들러, 세션, 그룹, 미들웨어, `nanotest` 기반 단위 테스트, 그리고 체계적인 오류 처리까지 Nano의 핵심 기능을 모두 다룹니다.

## 사전 준비

- **Go 1.26 이상**
- Go 모듈에 대한 기본 이해

이 튜토리얼의 전체 실행 코드는 [`examples/demo/chat`](../../examples/demo/chat)에서 확인할 수 있습니다.

## 설치

```bash
go get github.com/nano-ecosystem/nano
```

`nano.yaml`, 미들웨어, 상태 점검 프로브, `nanotest` 단위 테스트가 포함된 프로젝트를 몇 초 만에 스캐폴딩하려면 공식 [`nano` CLI](./cli.md)도 함께 설치할 수 있습니다.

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

`component.Base`를 임베딩하면 기본 빈(no-op) 구현을 상속받으므로 필요한 훅만 선택적으로 오버라이드할 수 있습니다. 방 멤버십이나 플레이어 맵처럼 세션별 상태를 관리하는 컴포넌트라면 `component.SessionCloser`(`OnSessionClosed(s *session.Session)`)를 구현하십시오. 연결 종료 정리 작업이 수동 뮤텍스 없이도 **해당 컴포넌트 자신의 스케줄러 레인**에서 자동으로 실행됩니다.

```go
type Room struct {
	component.Base
	group *nano.Group
}

func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}
```

컴포넌트는 `nano.WithComponent(comp, opts...)`로 개별 등록하거나, `component.NewRegistry()`에 모아 `nano.WithRegistry(reg)`로 전달할 수 있습니다.

### 핸들러

**핸들러(Handler)**는 클라이언트 메시지를 처리하는 컴포넌트의 외부 노출(exported) 메서드입니다. 메서드가 다음 네 가지 표준 3인자 시그니처 중 하나와 일치하면 Nano가 리플렉션을 통해 자동으로 핸들러를 탐색합니다.

```go
// 요청/응답 핸들러: (*Resp, error)를 반환하면 ctx에 담긴 불변 요청 메시지 ID로 자동 응답합니다.
func (r *Room) Join(ctx context.Context, s *session.Session, req *JoinReq) (*JoinResp, error) {
	return &JoinResp{Result: "success"}, nil
}

// Notify(또는 수동 응답) 핸들러: error만 반환하거나 s.Respond(ctx, resp)를 명시적으로 호출합니다.
func (r *Room) Message(ctx context.Context, s *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

// 원시 페이로드 핸들러: 와이어 바이트를 직접 수신합니다(([]byte, error) 또는 error 반환).
func (r *Room) Ping(ctx context.Context, s *session.Session, raw []byte) ([]byte, error) {
	return raw, nil
}
```

Nano는 기본적으로 Protocol Buffers(`codec.Protobuf()`)를 사용합니다. JSON을 사용하려면 `nano.WithCodec(codec.JSON())` 옵션을 전달하거나 사용자 정의 `codec.Codec`을 지정하십시오.

### 라우트

**라우트(Route)**는 핸들러 또는 푸시 이벤트를 식별하는 주소입니다.

- **클라이언트 → 서버 라우트**: `<Service>.<Handler>` 형식을 사용합니다(예: `room.message`, `Room.Message`). `component.WithName` 및 `component.WithNameFunc`로 이름을 사용자 정의할 수 있습니다.
- **서버 → 클라이언트 라우트**: 클라이언트가 처리할 푸시 이벤트를 식별합니다(예: `onMessage`, `onNewUser`).

### 세션

`*session.Session`은 활성 클라이언트 연결을 나타냅니다. 다음과 같은 기능을 제공합니다.

- 전역적으로 고유한 Snowflake ID(`s.ID()`) 및 선택적 사용자 바인딩(`s.Bind(uid)` / `s.UID()`, `uid < 1`인 경우 `session.ErrInvalidUID` 반환)
- 스레드 안전한 연결별 키-값 상태 저장소(`s.Set`, `s.Has`, `s.Delete`, `s.String`, `s.Int64`, `s.State`, `s.Restore`)
- 요청 컨텍스트 통합: `s.Context()`(`Close()` / `Kick()` 시 자동 취소), `s.Respond(ctx, v)`(중복 응답을 `session.ErrReplyAlreadySent`로 차단하고 Notify 컨텍스트에서는 `session.ErrNoRequestMID` 반환), `session.MIDFromContext(ctx)`, `session.RouteFromContext(ctx)`, `session.FromContext(ctx)`
- 클라이언트 메시징(`s.Push`, `s.Kick("reason")`) 및 위치 투명한 서비스 호출(`s.Call(ctx, "Service.Method", req, &resp)`, `s.Notify("Service.Method", payload)`)
- Domain 노드에서의 자동 더티 세션 동기화: `s.Bind`, `s.Set`, `s.Delete`가 세션을 더티 상태로 표시하므로 핸들러 완료 후 클러스터 디스패치가 자동으로 `s.SyncIfDirty()`를 호출합니다(핸들러 중간에 즉시 동기화가 필요할 때는 `s.Sync()`를 명시적으로 호출할 수 있습니다).
- 전역 라이프사이클 훅(`session.Lifetime.OnClosed`, `session.Lifetime.OnBound`)

### 그룹

`*nano.Group`은 `Broadcast` 및 조건부 `Multicast`를 통해 효율적인 팬아웃(fan-out)을 수행할 수 있도록 이름이 지정된 세션 집합을 관리합니다(`Close()` 이후 작업 시 `nano.ErrGroupClosed` 반환). 호출당 페이로드를 한 번만 직렬화하여 일치하는 모든 세션에 푸시합니다. 클러스터 모드에서는 동일한 Edge 노드에 속한 세션으로 향하는 푸시를 자동으로 단일 일괄 RPC(`HandleBatchPush`)로 병합합니다.

### 메시지 유형

| 유형 | 방향 | 설명 |
| --- | --- | --- |
| **Request** | 클라이언트 → 서버 | `ctx`의 불변 메시지 ID로 상관관계를 추적합니다. `(*Resp, error)` / `([]byte, error)`를 반환하거나 `s.Respond(ctx, v)`로 응답합니다. |
| **Response** | 서버 → 클라이언트 | 일치하는 메시지 ID를 통해 클라이언트의 `Request`에 응답합니다. |
| **Notify** | 클라이언트 → 서버 | 응답을 기대하지 않는 단방향(fire-and-forget) 메시지입니다(`s.Respond`는 `session.ErrNoRequestMID`를 반환합니다). |
| **Push** | 서버 → 클라이언트 | `s.Push`, `Group.Broadcast`, `Group.Multicast`로 전송하는 서버 주도 이벤트입니다. |

## 채팅 서버 구축하기

아래 예제는 `nano.WithHybridTransport()`를 사용해 `:3250` 포트에서 순수 TCP와 WebSocket 클라이언트를 모두 수락하며, `nano.WithMiddleware`로 핸들러 지연 시간을 기록하고, `component.SessionCloser`로 동일 레인에서 연결 종료를 정리하며, `nano.WithErrorHandler`로 구조화된 오류를 반환합니다.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/scheduler"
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
	r.timer = scheduler.Every(time.Minute, func() {
		log.Printf("active room members: %d", r.group.Count())
	})
}

func (r *Room) BeforeShutdown() {
	if r.timer != nil {
		r.timer.Stop()
	}
}

// OnSessionClosed는 component.SessionCloser를 구현하며 Room 자신의 레인에서 실행됩니다.
func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}

func (r *Room) Join(_ context.Context, s *session.Session, _ []byte) (*JoinResponse, error) {
	if err := s.Bind(s.ID()); err != nil {
		return nil, err
	}
	if err := s.Push("onMembers", &AllMembers{Members: r.group.Members()}); err != nil {
		return nil, err
	}
	if err := r.group.Broadcast("onNewUser", &NewUser{
		Content: fmt.Sprintf("User %d joined the room", s.UID()),
	}); err != nil {
		return nil, err
	}
	if err := r.group.Add(s); err != nil {
		return nil, err
	}
	return &JoinResponse{Result: "success"}, nil
}

func (r *Room) Message(_ context.Context, _ *session.Session, msg *UserMessage) error {
	return r.group.Broadcast("onMessage", msg)
}

func main() {
	reg := component.NewRegistry()
	reg.Register(
		NewRoom(),
		component.WithName("room"),
		component.WithNameFunc(strings.ToLower),
	)

	nano.Listen(":3250",
		nano.WithHybridTransport(),
		nano.WithWSPath("/nano"),
		nano.WithCheckOrigin(func(_ *http.Request) bool { return true }),
		nano.WithCodec(codec.JSON()),
		nano.WithRegistry(reg),
		nano.WithHealthAddr(":18080"),
		nano.WithMiddleware(func(next pipeline.HandlerFunc) pipeline.HandlerFunc {
			return func(ctx context.Context, s *session.Session, msg *pipeline.Message) error {
				start := time.Now()
				err := next(ctx, s, msg)
				log.Printf("route=%s sid=%d duration=%s err=%v", msg.Route, s.ID(), time.Since(start), err)
				return err
			}
		}),
		nano.WithErrorHandler(func(ctx context.Context, s *session.Session, _ string, err error) {
			if _, ok := session.MIDFromContext(ctx); ok {
				_ = s.Respond(ctx, &ErrorResponse{Error: err.Error()})
			}
		}),
	)
}
```

## 서버 테스트하기

### `nanotest`로 핸들러 단위 테스트 작성

`nanotest.NewSession()`과 `nanotest.NewRequestContext(...)`를 사용하면 네트워크 소켓을 열지 않고도 컴포넌트 핸들러를 직접 테스트할 수 있습니다.

```go
func TestRoomJoin(t *testing.T) {
	room := NewRoom()
	s, entity := nanotest.NewSession()
	ctx := nanotest.NewRequestContext(s, 1, "room.join", nil)

	resp, err := room.Join(ctx, s, nil)
	if err != nil {
		t.Fatalf("Join failed: %v", err)
	}
	if resp.Result != "success" || entity.FindResponseByRoute("onMembers") == nil {
		t.Fatalf("unexpected join result: %+v", resp)
	}
}
```

### 실시간 클라이언트 연결 및 진단

[Go](https://github.com/nano-ecosystem/nano-client-go), [TypeScript/JavaScript](https://github.com/nano-ecosystem/nano-client-ts), [Python](https://github.com/nano-ecosystem/nano-client-python), [C#/.NET 및 Unity](https://github.com/nano-ecosystem/nano-client-csharp), [Rust](https://github.com/nano-ecosystem/nano-client-rust) 공식 Nano 클라이언트 SDK로 통합 테스트, 부하 테스트 봇, 게임 클라이언트를 손쉽게 연결할 수 있습니다. Go 예제(`go get github.com/nano-ecosystem/nano-client-go`):

```go
ctx := context.Background()
c, err := nanoclient.DialWS(ctx, "ws://127.0.0.1:3250/nano")
// 또는 완전히 동일한 포트에서 순수 TCP로 연결:
// c, err := nanoclient.DialTCP(ctx, "127.0.0.1:3250")
```

`nano.WithHealthAddr(":18080")`로 설정한 상태 점검 서버를 통해 언제든지 런타임 진단 정보를 확인할 수 있습니다.

```bash
curl http://127.0.0.1:18080/healthz
curl http://127.0.0.1:18080/readyz
curl http://127.0.0.1:18080/stats
```

## 다음 단계

- [Nano CLI](./cli.md)에서 Unified 또는 멀티 노드 클러스터를 스캐폴딩하고 `nano dev` 및 `nano stats`로 로컬에서 실행하는 방법을 확인하십시오.
- [설계 패턴](./design_patterns.md)에서 Nano의 4계층 스케줄링, `scheduler.Async`/`Result`, `scheduler.Actor`, `SessionCloser`, 그리고 위치 투명한 `s.Call`을 익히십시오.
- [통신 프로토콜](./communication_protocol.md)과 [라우트 압축](./route_compression.md)에서 와이어 프레이밍 구조를 이해하십시오.
- [분산 클러스터링](./clustering.md)에서 Unified, Seed, Edge, Domain 노드로 수평 확장하는 방법을 확인하십시오.
