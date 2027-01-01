# Nano

[![CI][ci-badge]][ci-url]
[![Go Reference][pkg-badge]][pkg-url]
[![Go Report Card][report-badge]][report-url]
[![Website][site-badge]][site-url]
[![License: MIT][license-badge]][license-url]

[English](../../README.md) | [简体中文](../zh-CN/README.md) | [繁體中文](../zh-TW/README.md) | [日本語](../ja/README.md) | **한국어** | [Español](../es/README.md)

[ci-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml/badge.svg?branch=main
[ci-url]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml
[pkg-badge]: https://pkg.go.dev/badge/github.com/nano-ecosystem/nano.svg
[pkg-url]: https://pkg.go.dev/github.com/nano-ecosystem/nano
[report-badge]: https://goreportcard.com/badge/github.com/nano-ecosystem/nano
[report-url]: https://goreportcard.com/report/github.com/nano-ecosystem/nano
[site-badge]: https://img.shields.io/badge/docs-nanogg.dev-0d9488.svg
[site-url]: https://nanogg.dev
[license-badge]: https://img.shields.io/badge/license-MIT-blue.svg
[license-url]: ../../LICENSE

Nano는 Go 언어로 작성된 경량 고성능 게임 서버 네트워킹 프레임워크입니다. 깔끔한 컴포넌트 아키텍처, 간결한 바이너리 와이어 프로토콜, 단일 고루틴 기반 로직 스케줄링, 그리고 내장 gRPC 클러스터링을 제공하여 개발자가 반복적인 네트워킹 코드 대신 게임플레이와 핵심 비즈니스 로직에 집중할 수 있도록 돕습니다.

전체 문서는 **[nanogg.dev](https://nanogg.dev)** 온라인 사이트 및 저장소의 [`docs/ko/`](./get_started.md)에서 6개 언어로 확인할 수 있습니다.

Nano는 실시간 멀티플레이어 게임, 소셜 게임, 모바일 게임 백엔드, 그리고 다양한 규모의 대화형 WebSocket 서비스에 적합합니다.

[Discord](https://discord.gg/eHEDrBH5PV) 또는 [Reddit](https://www.reddit.com/r/nanolabs/) 커뮤니티에 참여해 보세요.

## 주요 기능

- **컴포넌트 기반 아키텍처**: 라이프사이클 훅(`Init`, `AfterInit`, `BeforeShutdown`, `Shutdown`), 래핑 방식 미들웨어(`WithMiddleware`), 통합 오류 처리(`WithErrorHandler`), 리플렉션 기반 자동 라우트 탐색 기능을 갖춘 재사용 가능한 컴포넌트로 핸들러를 구성합니다.
- **순차적 로직 스케줄링**: 기본적으로 모든 핸들러와 타이머가 단일 메인 로직 고루틴에서 순차적으로 실행되어 게임 로직의 락 경합을 제거합니다. 동시성 워크로드가 필요한 경우 컴포넌트별 `scheduler.LocalScheduler` 라우팅과 `scheduler.KeyedQueue`를 선택적으로 활용할 수 있습니다.
- **유연한 전송 계층 및 연결 거버넌스**: 순수 TCP(일반 및 TLS), WebSocket(WS/WSS), 단일 포트 TCP+WebSocket 멀티플렉싱(`WithHybridTransport`), 확장 가능한 `cluster.Transport`(KCP/QUIC 지원), 최대 연결 수 제한(`WithMaxConnections`), 핸드셰이크 타임아웃, IP 필터링을 기본 제공합니다.
- **Unified Node Architecture 및 내장 클러스터링**: 단일 무-RPC **Unified** 프로세스 안에서 모든 역할을 실행하거나, gRPC를 통해 **Seed**(또는 확장 가능한 `cluster.Discovery`), **Edge**, **Domain** 노드로 수평 확장할 수 있습니다. 고정 세션 라우팅(Sticky Session Routing), 세션 동기화(`s.Sync`), 세션 범위 요청-응답 RPC(`s.Call`), Edge 간 일괄 푸시, 서버 주도 연결 종료(`s.Kick`)를 지원합니다.
- **공식 CLI (`nano`)**: Cobra(`spf13/cobra`) 기반으로 셸 자동 완성을 지원하며, Unified 또는 클러스터 프로젝트를 스캐폴딩하고(`nano init`), 컴포넌트와 노드를 생성하며(`nano add`), `/readyz` 준비 상태 확인과 핫 리로드로 로컬 멀티 노드 토폴로지를 실행하고(`nano dev`), 실시간 `/stats`를 점검합니다(`nano stats`).
- **확장 가능한 직렬화, 파이프라인 및 관측 가능성**: Protocol Buffers(기본값)와 JSON 직렬화기, 버전 관리 기반 라우트 사전 압축, 병합 멀티캐스트/브로드캐스트를 위한 세션 그룹, 인바운드/아웃바운드 파이프라인, 메트릭 훅(`WithMetrics`), `/healthz` · `/readyz` · `/stats` 상태 점검 프로브(`WithHealthAddr`)를 내장하고 있습니다.

## 아키텍처 개요

Nano는 전송 계층 프레이밍, 메시지 파이프라인, 단일 고루틴 컴포넌트 실행, 그리고 선택적 gRPC 클러스터 라우팅을 명확하게 분리합니다.

![Nano 아키텍처](../../media/architecture.svg)

Nano 서버는 하나 이상의 [컴포넌트](./get_started.md#컴포넌트)로 구성됩니다. 각 컴포넌트는 `<Component>.<Handler>` 형식의 라우트로 호출할 수 있는 핸들러 메서드를 노출합니다. 클라이언트가 요청(Request)이나 알림(Notify)을 전송하면 Nano는 패킷을 디코딩하고 인바운드 파이프라인 훅을 실행한 뒤, 페이로드를 핸들러 인자 타입으로 역직렬화하여 로컬 스케줄러로 전달하거나 gRPC를 통해 원격 Domain 노드로 포워딩합니다.

- `*session.Session`: 연결된 클라이언트를 나타내며 연결별 상태를 저장합니다.
- `*PayloadType` 또는 `[]byte`: 역직렬화된 요청 페이로드 또는 원시 바이너리 바이트입니다.

핸들러 내부에서는 `s.Response(payload)`로 호출자에게 응답하거나, `s.Push("eventName", payload)`로 서버 주도 이벤트를 푸시할 수 있습니다. 또한 `s.Call(ctx, "Service.Method", req, &resp)` 또는 `s.RPC("Service.Method", payload)`로 세션 범위의 원격 서비스를 호출하고, `s.Kick("reason")`으로 클라이언트의 연결을 우아하게 종료할 수 있습니다.

## 요구 사항

- Go 1.26 이상

## 설치

Go 라이브러리를 설치합니다.

```bash
go get github.com/nano-ecosystem/nano
```

선택적으로 공식 `nano` CLI를 설치하여 프로젝트를 스캐폴딩하고, 로컬 멀티 노드 클러스터를 오케스트레이션하며(`nano dev`), 실시간 `/stats`를 점검(`nano stats`)할 수 있습니다.

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano init --template cluster --module github.com/acme/mygame mygame
cd mygame && go mod tidy && nano dev
```

모든 명령어(`init`, `add`, `dev`, `stats`, `proto`, `template`, `doctor`)는 [Nano CLI 가이드](./cli.md)를 참고하십시오.

## 빠른 시작

```go
package main

import (
	"net/http"
	"strings"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/serialize/json"
	"github.com/nano-ecosystem/nano/session"
)

type (
	Room struct {
		component.Base
		group *nano.Group
	}

	UserMessage struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	}

	JoinResponse struct {
		Code   int    `json:"code"`
		Result string `json:"result"`
	}
)

func NewRoom() *Room {
	return &Room{group: nano.NewGroup("room")}
}

func (r *Room) AfterInit() {
	session.Lifetime.OnClosed(func(s *session.Session) {
		_ = r.group.Leave(s)
	})
}

func (r *Room) Join(s *session.Session, _ []byte) error {
	if err := s.Bind(s.ID()); err != nil {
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
		nano.WithWebSocket(true),
		nano.WithWSPath("/nano"),
		nano.WithCheckOriginFunc(func(_ *http.Request) bool { return true }),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithComponents(components),
	)
}
```

### 비동기 작업 처리

데이터베이스 쿼리나 외부 HTTP 호출 같은 블로킹 I/O는 메인 로직 고루틴에서 직접 실행하지 마십시오. 시간이 오래 걸리는 작업은 별도의 고루틴에서 수행하고, 상태 변경 작업은 `scheduler.PushTask`를 통해 스케줄러로 다시 전달합니다.

```go
func (m *PlayerManager) Login(s *session.Session, req *LoginRequest) error {
	go func() {
		player, err := db.QueryPlayer(req.PlayerID)
		scheduler.PushTask(func() {
			if err != nil {
				_ = s.Response(&LoginResponse{Error: err.Error()})
				return
			}
			m.players[player.ID] = player
			_ = s.Push("Player.LoginSuccess", &LoginResponse{Player: player})
		})
	}()
	return nil
}
```

### 분산 클러스터링

Nano는 **Unified Node Architecture**(`Unified`, `Seed`, `Edge`, `Domain`)를 구현합니다. 단일 Unified 프로세스로 시작한 뒤 컴포넌트 핸들러를 다시 작성하지 않고도 상태 저장 **Edge** 인그레스 노드와 **Domain** 서비스 노드를 gRPC 기반으로 분리하여 수평 확장할 수 있습니다.

실행 가능한 전체 구성은 [분산 채팅 클러스터 예제](../../examples/cluster) 및 [사용자 정의 원격 라우팅 예제](../../examples/customerroute)를 참고하십시오.

## 패키지 구조

| 패키지 | 역할 |
| --- | --- |
| `nano` | 서버 진입점(`Listen`, `Shutdown`), 함수형 `Option`, 세션 `Group` |
| `cluster` | 클러스터 `Node` 라이프사이클, TCP/WebSocket 핸들러, gRPC 멤버십 및 연결 풀 |
| `component` | 컴포넌트 라이프사이클 인터페이스 및 리플렉션 기반 핸들러 탐색 |
| `session` | 클라이언트 세션 상태, UID 바인딩, 고정 서비스 라우터 및 종료 훅 |
| `scheduler` | 단일 고루틴 작업 큐, 타이머 및 `LocalScheduler` 확장 지점 |
| `pipeline` | 조합 가능한 인바운드 및 아웃바운드 메시지 인터셉터 |
| `serialize` | `protobuf` 및 `json` 구현체를 포함하는 확장 가능한 `Serializer` 인터페이스 |
| `service` | 연결 수 집계 및 분산 Snowflake 세션 ID 생성 |
| `mock` | 핸들러 단위 테스트를 위한 인메모리 `NetworkEntity` 테스트 더블 |
| `cmd/nano` | Cobra 기반 공식 `nano` CLI (`init`, `add`, `dev`, `stats`, `proto`, `template`, `doctor`, `completion`) |

## 문서

대화형 문서 사이트 **[nanogg.dev](https://nanogg.dev)**에서 열람하거나 저장소 내 문서를 직접 읽어보실 수 있습니다.

| 가이드 | 주제 |
| --- | --- |
| [시작하기](./get_started.md) | 핵심 개념, 컴포넌트, 핸들러, 세션, 그룹 및 채팅 서버 구축 실습 |
| [Nano CLI](./cli.md) | 프로젝트 스캐폴딩(`init`), 코드 생성기(`add`), 로컬 클러스터 오케스트레이터(`dev`), `stats` 및 `doctor` |
| [설계 패턴](./design_patterns.md) | 단일 고루틴 스케줄링, 비동기 I/O, `LocalScheduler`, `KeyedQueue`, 미들웨어 및 파이프라인 |
| [통신 프로토콜](./communication_protocol.md) | 패킷 프레이밍, 핸드셰이크 협상(`user`, `500`/`501`, `dictVersion`), 하트비트 및 `Kick` |
| [라우트 압축](./route_compression.md) | 2바이트 사전 라우트 코드 및 SHA-256 `dictVersion` 재연결 캐싱 |
| [분산 클러스터링](./clustering.md) | Unified Node Architecture(`Unified`/`Seed`/`Edge`/`Domain`), `Session.Sync`, `Session.Call`, 사용자 정의 샤딩, 일괄 푸시 및 `Discovery` |
| [전송 계층 및 보안](./transports_and_security.md) | TCP, 네이티브 TCP TLS 1.2+, WS/WSS, 하이브리드 TCP+WS, 사용자 정의 `Transport`, 거버넌스 및 `SingleSession` |
| [관측 가능성 및 운영](./observability_and_operations.md) | `MetricsHooks`, `/healthz`/`/readyz`/`/stats`, Kubernetes 배포, 우아한 종료 및 E2E 테스트 |
| [설정 레퍼런스](./configuration_reference.md) | 모든 `nano.Option`, `component.Option`, `session`, `scheduler` API 전체 레퍼런스 |
| [API 레퍼런스 (pkg.go.dev)](https://pkg.go.dev/github.com/nano-ecosystem/nano) | 자동 생성된 Go 패키지 문서 |

## 클라이언트 SDK 및 예제

### 클라이언트 SDK

- **JavaScript**: [nano-websocket-client](https://github.com/nano-ecosystem/nano-websocket-client), [nano-egret-client](https://github.com/nano-ecosystem/nano-egret-client)
- **TypeScript / Cocos Creator**: [nano-client-ts](https://github.com/adoontheway/nano-client-ts)

### 에코시스템 및 서드파티 플러그인

공식 서드파티 플러그인과 외부 연동(etcd / Consul / NATS / Kubernetes용 `cluster.Discovery` 백엔드, KCP / QUIC 등 커스텀 `cluster.Transport` 어댑터, Prometheus / OpenTelemetry `cluster.Metrics` 익스포터, 커스텀 직렬화기) 및 클라이언트 SDK는 **[Nano Ecosystem](https://github.com/nano-ecosystem)** 조직에서 관리됩니다. 이를 통해 코어 라이브러리 `github.com/nano-ecosystem/nano`는 가볍고 최소한의 의존성을 유지합니다.

### 예제

- [WebSocket 채팅방](../../examples/demo/chat) — 약 100줄의 Go 코드로 구현한 완전한 채팅 서버
- [Tadpole 데모](../../examples/demo/tadpole) — 실시간 멀티플레이어 브라우저 데모
- [분산 클러스터 채팅](../../examples/cluster) — 멀티 노드 Seed, Edge, Chat Domain 서비스 구성
- [사용자 정의 원격 서비스 라우팅](../../examples/customerroute) — 사용자 정의 Domain 샤드 선택 예제
- [Nano 마작 서버](https://github.com/nano-ecosystem/nanoserver) — 실무 수준의 멀티플레이어 게임 서버 구현체

## 개발

### 테스트 실행

```bash
make test
# 또는 직접 실행:
go test -v -race -count=1 ./...
```

### 컨테이너 기반 E2E 테스트

Nano는 [`tests/e2e`](../../tests/e2e/README.md) 아래에 멀티 토폴로지 컨테이너 E2E 테스트 스위트를 제공합니다. Unified TCP/TLS/하이브리드 전송 계층, 멀티 노드 샤딩 클러스터, `examples/cluster`, 컨테이너 장애 주입 카오스 테스트, 동시성 스트레스 테스트를 포괄합니다.

```bash
make e2e-unified-tcp-tls
make e2e-cluster-sharded
make e2e-chaos
# 또는 모든 토폴로지를 순차 실행:
make e2e
```

### 린트 및 포맷팅

```bash
make vet
make lint
```

### Protocol Buffers 코드 재생성

Protocol Buffers 컴파일러와 Go 플러그인을 설치합니다.

```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
```

이후 다음 명령어로 클러스터 gRPC 정의를 재생성합니다.

```bash
make proto
```

### 벤치마크

```bash
make bench
# 또는 직접 실행:
go test -v -tags benchmark ./benchmark/io
```

## AI 및 에이전트 지원

Nano는 프레임워크로 서비스를 개발하는 사용자와 저장소에 기여하는 개발자 모두를 위해 AI 에이전트 친화적인 구성을 제공합니다:

- **저장소 지침**: [AGENTS.md](../../AGENTS.md) ([CLAUDE.md](../../CLAUDE.md)에서 자동 로드되며 [.github/copilot-instructions.md](../../.github/copilot-instructions.md)와 동기화됨)
- **Agent Skills (`skills/`)**: [스킬 카탈로그](../../skills/README.md)를 확인하거나 `npx skills add nano-ecosystem/nano`로 설치할 수 있습니다 (Nano 앱/클러스터 개발은 물론 PR, Issue, E2E 테스트, 6개 언어 문서 동기화까지 지원)
- **기계 판독용 웹 엔드포인트**: [nanogg.dev/llms.txt](https://nanogg.dev/llms.txt), [nanogg.dev/agents.md](https://nanogg.dev/agents.md), [nanogg.dev/skills.json](https://nanogg.dev/skills.json)

## 기여하기

기여는 언제나 환영합니다. Pull Request를 생성하기 전에 [CONTRIBUTING.md](../../CONTRIBUTING.md)를 먼저 읽어 주시기 바랍니다.

## 라이선스

Nano는 [MIT 라이선스](../../LICENSE)로 배포됩니다.
