# Nano

[![Release][release-badge]][release-url]
[![Go Version][goversion-badge]][goversion-url]
[![Go Reference][pkg-badge]][pkg-url]
[![Website][site-badge]][site-url]
[![Agent Skills][skills-badge]][skills-url]
[![License: MIT][license-badge]][license-url]

[![Go CI][ci-badge]][ci-url]
[![E2E Unified][e2e-unified-badge]][e2e-unified-url]
[![E2E Cluster][e2e-cluster-badge]][e2e-cluster-url]
[![E2E Resilience][e2e-resilience-badge]][e2e-resilience-url]
[![Coverage][coverage-badge]][coverage-url]
[![OpenSSF Scorecard][scorecard-badge]][scorecard-url]
[![Discord][discord-badge]][discord-url]

[English](../../README.md) | [简体中文](../zh-CN/README.md) | [繁體中文](../zh-TW/README.md) | [日本語](../ja/README.md) | **한국어** | [Español](../es/README.md)

[release-badge]: https://img.shields.io/github/v/release/nano-ecosystem/nano?sort=semver
[release-url]: https://github.com/nano-ecosystem/nano/releases/latest
[goversion-badge]: https://img.shields.io/github/go-mod/go-version/nano-ecosystem/nano
[goversion-url]: ../../go.mod
[pkg-badge]: https://pkg.go.dev/badge/github.com/nano-ecosystem/nano.svg
[pkg-url]: https://pkg.go.dev/github.com/nano-ecosystem/nano
[site-badge]: https://img.shields.io/badge/docs-nanogg.dev-0d9488.svg
[site-url]: https://nanogg.dev
[skills-badge]: https://img.shields.io/badge/AI-Agent_Skills-0d9488.svg
[skills-url]: https://nanogg.dev/skills.json
[license-badge]: https://img.shields.io/badge/license-MIT-blue.svg
[license-url]: ../../LICENSE
[ci-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml/badge.svg?branch=main
[ci-url]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml
[e2e-unified-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-unified.yml/badge.svg?branch=main
[e2e-unified-url]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-unified.yml
[e2e-cluster-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-cluster.yml/badge.svg?branch=main
[e2e-cluster-url]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-cluster.yml
[e2e-resilience-badge]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-resilience.yml/badge.svg?branch=main
[e2e-resilience-url]: https://github.com/nano-ecosystem/nano/actions/workflows/e2e-resilience.yml
[coverage-badge]: https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/nano-ecosystem/nano/badges/coverage.json
[coverage-url]: https://github.com/nano-ecosystem/nano/actions/workflows/go.yml
[scorecard-badge]: https://api.scorecard.dev/projects/github.com/nano-ecosystem/nano/badge
[scorecard-url]: https://scorecard.dev/viewer/?uri=github.com/nano-ecosystem/nano
[discord-badge]: https://img.shields.io/badge/Discord-community-5865F2.svg?logo=discord&logoColor=white
[discord-url]: https://discord.gg/eHEDrBH5PV

Nano는 Go 언어로 작성된 경량 고성능 게임 서버 네트워킹 프레임워크입니다. 공식 개발자 CLI(`nano`), 깔끔한 컴포넌트 모델, 간결한 바이너리 와이어 프레이밍, 자연스럽게 안전한 코드를 작성하도록 이끄는(pit-of-success) 컴포넌트 바인딩 동시성, 그리고 내장 gRPC 클러스터링을 결합하여 단 몇 초 만에 단일 프로세스 또는 멀티 노드 게임 서버를 구축하고 실행할 수 있습니다.

전체 문서는 **[nanogg.dev](https://nanogg.dev)** 온라인 사이트 및 저장소의 [`docs/ko/`](./get_started.md)에서 6개 언어로 확인할 수 있습니다.

[Discord](https://discord.gg/eHEDrBH5PV) 또는 [Reddit](https://www.reddit.com/r/nanolabs/) 커뮤니티에 참여해 보세요.

## 요구 사항

- Go 1.26 이상

## `nano` CLI로 빠르게 시작하기

### 1. `nano` CLI 설치

Go로 설치합니다.

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
```

또는 [GitHub Releases](https://github.com/nano-ecosystem/nano/releases)에서 macOS, Linux, Windows용 사전 빌드 바이너리를 다운로드할 수 있습니다. 다음 명령어로 개발 환경을 점검하세요.

```bash
nano doctor
```

### 2. 템플릿으로 프로젝트 초기화

`nano.yaml`, 시작용 컴포넌트, 단위 테스트가 포함된 실행 가능한 프로젝트를 스캐폴딩합니다.

```bash
# 단일 프로세스 Unified 서버(기본값 — 단일 포트에서 TCP + WebSocket 지원)
nano init mygame

# 분산 Seed + Edge + Domain 클러스터 토폴로지
nano init mygame -t cluster -m github.com/acme/mygame

# 브라우저 UI가 포함된 대화형 WebSocket 채팅 서버
nano init mygame -t ws-chat
```

### 3. `nano dev`로 개발 시작

```bash
cd mygame
go mod tidy
nano dev
```

`nano dev`는 `nano.yaml`을 읽어 의존성 순서(`seed` → `domain` → `edge` / `unified`)대로 모든 노드를 실행하고, `NANO_SEED_ADDR`을 주입하며, `/readyz` 상태 점검이 통과할 때까지 대기합니다. `.go` 파일을 수정하면 해당 노드를 자동으로 다시 빌드하고 재시작합니다.

### 4. 토폴로지 확장 및 상태 점검

```bash
# 새 컴포넌트와 nanotest 단위 테스트 생성
nano add component Match

# 새 Domain 노드 추가 및 nano.yaml에 등록
nano add node match -r domain

# 모든 노드의 /healthz, /readyz, 역할, /stats 실시간 확인
nano stats --watch
```

모든 명령어(`init`, `add`, `dev`, `stats`, `proto`, `template`, `doctor`, `completion`)는 [Nano CLI 가이드](./cli.md)를 참고하십시오.

> **Nano를 Go 라이브러리로 직접 사용하시나요?** 기존 모듈에 `go get github.com/nano-ecosystem/nano`로 추가하세요.

## 컴포넌트 작성하기

`nano init`으로 서버 뼈대를 생성하면 컴포넌트 로직에만 집중할 수 있습니다. 핸들러는 표준 3인자 Go 시그니처를 사용하며, `(*Resp, error)`를 반환하면 `ctx`에 담긴 불변 요청 메시지 ID를 이용해 자동으로 응답합니다. 또한 `OnSessionClosed`는 별도의 락 없이 컴포넌트 자신의 스케줄러 레인에서 실행됩니다.

```go
type Room struct {
	component.Base
	group *nano.Group
}

func (r *Room) OnSessionClosed(s *session.Session) {
	_ = r.group.Leave(s)
}

func (r *Room) Join(_ context.Context, s *session.Session, _ []byte) (*JoinResp, error) {
	if err := s.Bind(s.ID()); err != nil {
		return nil, err
	}
	if err := r.group.Add(s); err != nil {
		return nil, err
	}
	return &JoinResp{Members: r.group.Count()}, nil
}
```

### 비동기 I/O 및 위치 투명한 호출

DB 쿼리나 외부 HTTP 같은 블로킹 I/O는 `scheduler.Async`를 사용해 순차 레인 밖으로 분리합니다. `.Then(...)`은 수동 뮤텍스나 MID 추적 없이 **정확히 원래의 스케줄러 레인**에서 실행을 이어갑니다. 다른 컴포넌트는 `s.Call(ctx, "Service.Method", req, &resp)`로 호출하며, Unified 모드에서는 로컬 레인으로 직접 디스패치되고 분산 클러스터에서는 gRPC를 통해 투명하게 전달됩니다.

```go
func (m *PlayerManager) Login(ctx context.Context, s *session.Session, req *LoginReq) error {
	scheduler.Async(ctx, func(ctx context.Context) (*Player, error) {
		return db.QueryPlayer(ctx, req.PlayerID)
	}).Then(func(player *Player, err error) error {
		if err != nil {
			return err // 이 레인의 nano.WithErrorHandler로 자동 라우팅됩니다
		}
		m.players[player.ID] = player
		return s.Respond(ctx, &LoginResp{Player: player})
	})
	return nil
}
```

## 주요 기능

- **CLI 우선 개발 워크플로 (`nano`)**: Cobra(`spf13/cobra`) 기반으로 셸 자동 완성을 지원하며, Unified 또는 클러스터 프로젝트를 스캐폴딩하고(`nano init`), 컴포넌트와 노드를 생성하며(`nano add`), `/readyz` 준비 상태 확인과 핫 리로드로 로컬 멀티 노드 토폴로지를 실행하고(`nano dev`), 실시간 `/stats`를 점검합니다(`nano stats`).
- **컴포넌트 기반 아키텍처**: 라이프사이클 훅(`Init`, `AfterInit`, `BeforeShutdown`, `Shutdown`), 동일 레인 연결 종료 정리(`component.SessionCloser`), 컨텍스트 인지 래핑 방식 미들웨어(`WithMiddleware`), 통합 오류 처리(`WithErrorHandler`), 표준 3인자 리플렉션 기반 라우트 탐색 기능을 갖춘 재사용 가능한 컴포넌트로 핸들러를 구성합니다.
- **Pit-of-success 동시성 및 4계층 스케줄링**: 기본적으로 재시작 가능한 단일 메인 로직 고루틴(`scheduler.Global()`)에서 핸들러를 순차적으로 실행해 게임 로직의 락 경합을 제거하며, 필요에 따라 전용 레인(`component.WithDedicatedScheduler()`), 키별 순차 레인(`component.WithKeyedScheduler`, `WithUIDScheduler`, `WithSessionScheduler`), 또는 무상태 동시 실행(`component.WithConcurrent()`)으로 확장할 수 있고, `scheduler.Async`/`Result`, `scheduler.KeyedQueue[K]`, `scheduler.Actor[K, S]`가 이를 뒷받침합니다.
- **유연한 전송 계층 및 연결 거버넌스**: 순수 TCP(일반 및 `WithTLS` 기반 TLS), WebSocket(`WithWebSocket`), 단일 포트 TCP+WebSocket 멀티플렉싱(`WithHybridTransport`), 확장 가능한 `cluster.Transport`(KCP/QUIC 지원), 최대 연결 수 제한(`WithMaxConnections`), 핸드셰이크 타임아웃, IP 필터링을 기본 제공합니다.
- **Unified Node Architecture 및 내장 클러스터링**: 단일 무-RPC **Unified** 프로세스 안에서 모든 역할을 실행하거나, gRPC를 통해 **Seed**(또는 확장 가능한 `cluster.Discovery`), **Edge**, **Domain** 노드로 수평 확장할 수 있습니다. 위치 투명한 `s.Call`, 단방향 `s.Notify`, 자동 더티 세션 동기화(`s.SyncIfDirty` / `s.Sync`), 고정 세션 라우팅(Sticky Session Routing), Edge 간 일괄 푸시, 서버 주도 연결 종료(`s.Kick`)를 지원합니다.
- **확장 가능한 코덱, 파이프라인 및 관측 가능성**: `nano.WithCodec`을 통한 Protocol Buffers(`codec.Protobuf()`, 기본값) 및 JSON(`codec.JSON()`), 버전 관리 기반 라우트 사전 압축, 병합 멀티캐스트/브로드캐스트를 위한 세션 그룹, 컨텍스트 인지 인바운드/아웃바운드 파이프라인, 메트릭 훅(`WithMetrics`), `/healthz` · `/readyz` · `/stats` 상태 점검 프로브(`WithHealthAddr`)를 내장하고 있습니다.

## 아키텍처 개요

Nano는 전송 계층 프레이밍, 메시지 파이프라인, 컴포넌트 바인딩 스케줄링, 그리고 선택적 gRPC 클러스터 라우팅을 명확하게 분리합니다.

![Nano 아키텍처](../../media/architecture.svg)

Nano 서버는 하나 이상의 [컴포넌트](./get_started.md#컴포넌트)로 구성됩니다. 각 컴포넌트는 `<Component>.<Handler>` 형식의 라우트로 호출할 수 있는 핸들러 메서드를 노출합니다. 클라이언트가 요청(Request)이나 알림(Notify)을 전송하면 Nano는 패킷을 디코딩하고 인바운드 파이프라인 훅을 실행한 뒤, 설정된 `codec.Codec`으로 페이로드를 언마샬링하여 대상 컴포넌트의 스케줄러 레인으로 디스패치하거나 gRPC를 통해 원격 Domain 노드로 포워딩합니다.

실행 가능한 전체 클러스터 구성은 [분산 채팅 클러스터 예제](../../examples/cluster) 및 [사용자 정의 원격 라우팅 예제](../../examples/customroute)를 참고하십시오.

## 패키지 구조

| 패키지 | 역할 |
| --- | --- |
| `nano` | 서버 진입점(`Listen`, `Shutdown`), 함수형 `Option`, `Logger` 및 세션 `Group` |
| `cluster` | 클러스터 `Node` 라이프사이클, TCP/WebSocket/하이브리드 핸들러, gRPC 멤버십 및 연결 풀 |
| `component` | 컴포넌트 라이프사이클(`Base`, `SessionCloser`), `Registry`, 4계층 스케줄러 옵션 및 핸들러 탐색 |
| `session` | 클라이언트 세션 상태, UID 바인딩, 불변 요청 컨텍스트, 자동 더티 동기화, Snowflake `Connections`, 고정 라우터 및 종료 훅 |
| `scheduler` | 재시작 가능한 전역 스케줄러(`Run`, `Post`), 타이머(`Every`, `After`, `Repeat`, `ScheduleCondition`), `Lane`, `KeyedQueue[K]`, `Actor[K, S]` 및 `Async`/`Result` |
| `pipeline` | 조합 가능한 컨텍스트 인지 인바운드/아웃바운드 인터셉터(`HandlerFunc`) 및 래핑 방식 `Middleware` |
| `codec` | 내장 `Protobuf()`(기본값) 및 `JSON()` 구현체를 포함한 확장 가능한 `Codec` 인터페이스 |
| `nanotest` | 핸들러 단위 테스트를 위한 동시성 안전한 인메모리 `NetworkEntity`, `NewSession`, `NewRequestContext` |
| `cmd/nano` | Cobra 기반 공식 `nano` CLI (`init`, `add`, `dev`, `stats`, `proto`, `template`, `doctor`, `completion`) |

## 문서

대화형 문서 사이트 **[nanogg.dev](https://nanogg.dev)**에서 열람하거나 저장소 내 문서를 직접 읽어보실 수 있습니다.

| 가이드 | 주제 |
| --- | --- |
| [시작하기](./get_started.md) | 핵심 개념, 3인자 핸들러, 컴포넌트, 세션, 그룹 및 채팅 서버 구축 실습 |
| [Nano CLI](./cli.md) | 프로젝트 스캐폴딩(`init`), 코드 생성기(`add`), 로컬 클러스터 오케스트레이터(`dev`), `stats` 및 `doctor` |
| [설계 패턴](./design_patterns.md) | Pit-of-success 동시성, 4계층 스케줄링, `Async`/`Result`, `Actor`, `SessionCloser` 및 위치 투명한 `s.Call` |
| [통신 프로토콜](./communication_protocol.md) | 패킷 프레이밍, 핸드셰이크 협상(`user`, `500`/`501`, `dictVersion`), 하트비트 및 `Kick` |
| [라우트 압축](./route_compression.md) | 2바이트 사전 라우트 코드 및 SHA-256 `dictVersion` 재연결 캐싱 |
| [분산 클러스터링](./clustering.md) | Unified Node Architecture(`Unified`/`Seed`/`Edge`/`Domain`), 자동 더티 동기화, `Session.Call`, 사용자 정의 샤딩, 일괄 푸시 및 `Discovery` |
| [전송 계층 및 보안](./transports_and_security.md) | TCP, 네이티브 TCP TLS 1.2+, WS/WSS, 하이브리드 TCP+WS, 사용자 정의 `Transport`, 거버넌스 및 `SingleSession` |
| [관측 가능성 및 운영](./observability_and_operations.md) | `MetricsHooks`, `/healthz`/`/readyz`/`/stats`, Kubernetes 배포, 우아한 종료 및 E2E 테스트 |
| [설정 레퍼런스](./configuration_reference.md) | 모든 `nano.Option`, `component.Option`, `session`, `scheduler`, `codec`, `pipeline`, `nanotest` API 전체 레퍼런스 |
| [API 레퍼런스 (pkg.go.dev)](https://pkg.go.dev/github.com/nano-ecosystem/nano) | 자동 생성된 Go 패키지 문서 |

## 클라이언트 SDK 및 예제

### 클라이언트 SDK

| 언어 / 런타임 | 저장소 | 전송 프로토콜 | 상태 |
| --- | --- | --- | --- |
| **Go** | [nano-client-go](https://github.com/nano-ecosystem/nano-client-go) | TCP, TLS 1.2+, WS/WSS | [![CI](https://github.com/nano-ecosystem/nano-client-go/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-go/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-go?sort=semver)](https://github.com/nano-ecosystem/nano-client-go/releases/latest) |
| **TypeScript / JavaScript** (브라우저, Node.js, Bun, Cocos, WeChat) | [nano-client-ts](https://github.com/nano-ecosystem/nano-client-ts) | WebSocket / WSS | [![CI](https://github.com/nano-ecosystem/nano-client-ts/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-ts/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-ts?sort=semver)](https://github.com/nano-ecosystem/nano-client-ts/releases/latest) |
| **Python** (`asyncio`, 3.10+, 외부 의존성 없음) | [nano-client-python](https://github.com/nano-ecosystem/nano-client-python) | TCP, TLS, WebSocket | [![CI](https://github.com/nano-ecosystem/nano-client-python/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-python/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-python?sort=semver)](https://github.com/nano-ecosystem/nano-client-python/releases/latest) |
| **C# / .NET 및 Unity** (UPM) | [nano-client-csharp](https://github.com/nano-ecosystem/nano-client-csharp) | TCP, TLS, WebSocket | [![CI](https://github.com/nano-ecosystem/nano-client-csharp/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-csharp/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-csharp?sort=semver)](https://github.com/nano-ecosystem/nano-client-csharp/releases/latest) |
| **Rust** (`tokio` 비동기) | [nano-client-rust](https://github.com/nano-ecosystem/nano-client-rust) | TCP | [![CI](https://github.com/nano-ecosystem/nano-client-rust/actions/workflows/ci.yml/badge.svg)](https://github.com/nano-ecosystem/nano-client-rust/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/nano-ecosystem/nano-client-rust?sort=semver)](https://github.com/nano-ecosystem/nano-client-rust/releases/latest) |

레거시 JavaScript SDK: [nano-websocket-client](https://github.com/nano-ecosystem/nano-websocket-client), [nano-egret-client](https://github.com/nano-ecosystem/nano-egret-client).

### 에코시스템 및 서드파티 플러그인

공식 서드파티 플러그인과 외부 연동(etcd / Consul / NATS / Kubernetes용 `cluster.Discovery` 백엔드, KCP / QUIC 등 커스텀 `cluster.Transport` 어댑터, Prometheus / OpenTelemetry `cluster.Metrics` 익스포터, 커스텀 코덱) 및 클라이언트 SDK는 **[Nano Ecosystem](https://github.com/nano-ecosystem)** 조직에서 관리됩니다. 이를 통해 코어 라이브러리 `github.com/nano-ecosystem/nano`는 가볍고 최소한의 의존성을 유지합니다.

### 예제

- [WebSocket 채팅방](../../examples/demo/chat) — 약 100줄의 Go 코드로 구현한 완전한 채팅 서버
- [Tadpole 데모](../../examples/demo/tadpole) — 실시간 멀티플레이어 브라우저 데모
- [분산 클러스터 채팅](../../examples/cluster) — 멀티 노드 Seed, Edge, Chat Domain 서비스 구성
- [사용자 정의 원격 서비스 라우팅](../../examples/customroute) — 사용자 정의 Domain 샤드 선택 예제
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
# 또는 레거시 네트워크 I/O 벤치마크:
make bench-io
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
