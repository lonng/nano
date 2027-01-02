---
title: "Nano CLI"
description: "Cobra 기반 공식 nano CLI로 Unified 또는 멀티 노드 Nano 프로젝트를 스캐폴딩하고, 컴포넌트와 클러스터 노드를 생성하며, 핫 리로드로 로컬 토폴로지를 오케스트레이션하고 실시간 /stats를 점검합니다."
group: start
order: 15
---

# Nano CLI (`nano`)

공식 **`nano`** 커맨드라인 도구는 `github.com/nano-ecosystem/nano`(`cmd/nano`) 내부에 포함되어 있으며 **[Cobra](https://github.com/spf13/cobra)**(`spf13/cobra`)를 기반으로 구축되었습니다. 새 프로젝트 스캐폴딩, 컴포넌트 및 클러스터 노드(`unified`, `seed`, `edge`, `domain`) 추가, `.proto` 파일 컴파일, 핫 리로드를 지원하는 로컬 멀티 노드 토폴로지 실행, 실시간 `/healthz`, `/readyz`, `/stats` 엔드포인트 점검 및 셸 자동 완성 생성을 간소화합니다.

## 설치

### `go install` 사용 (권장)

Go 1.26 이상이 필요합니다.

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano version
```

### 사전 빌드된 바이너리

모든 태그 릴리스(`v0.11.0` 이상)에는 `darwin`, `linux`, `windows`(`amd64` 및 `arm64`)용 사전 빌드 아카이브와 SHA-256 `checksums.txt`가 [GitHub Releases](https://github.com/nano-ecosystem/nano/releases)에 게시됩니다.

`provenance.sigstore.json`이 제공되는 릴리스는 다운로드한 파일을 **압축 해제 전에** 검증하세요. 예시의 태그와 플랫폼을 실제 값으로 바꾸고 검증에 실패하면 설치를 중단하세요. 0.11과 0.12는 체크섬만 제공하므로 무결성을 확인할 수 있지만 빌드 출처는 검증할 수 없습니다.

```bash
tag=vX.Y.Z
gh attestation verify "nano_${tag}_linux_amd64.tar.gz" \
  -R nano-ecosystem/nano --bundle provenance.sigstore.json \
  --signer-workflow nano-ecosystem/nano/.github/workflows/release.yml \
  --source-ref "refs/tags/$tag"
```

### 소스에서 빌드

```bash
git clone https://github.com/nano-ecosystem/nano.git
cd nano
make cli          # ./bin/nano 빌드
make cli-install  # $GOBIN / $GOPATH/bin에 설치
```

## 생성한 프로젝트 확인

Go 1.26 이상과 CLI를 설치한 후 새 디렉터리에서 다음 명령을 실행하세요. 입장 핸들러를 수정할 때는 [nano-app-dev](https://nanogg.dev/skills/nano-app-dev.md)를 직접 읽거나 AI 도우미에게 전달하세요. `TestRoomJoinAndMessage`에 검증 항목을 추가하고 다시 테스트하세요. [가이드 색인](https://nanogg.dev/llms.txt)은 개발용이며 Nano는 모델을 호스팅하거나 게임 AI를 구현하지 않습니다.

```bash
nano init arena --template unified -m example.com/arena
cd arena
go mod tidy
go test ./...
```

## 빠른 워크플로

```bash
# 1. 로컬 Go, protoc 및 Docker 도구 확인
nano doctor

# 2. 멀티 노드 클러스터 프로젝트 스캐폴딩 (Seed + Edge + Room Domain)
nano init --template cluster --module github.com/acme/mygame mygame
cd mygame
go mod tidy

# 3. 새 컴포넌트 생성 및 추가 Domain 또는 Edge 노드 추가
nano add component inventory
nano add node --role domain chat
nano add node --role edge edge-2

# 4. 준비 상태 게이팅 및 핫 리로드로 전체 로컬 토폴로지 실행
nano dev

# 5. 다른 터미널에서 실시간 상태, 역할, 세션 수, 큐 깊이 점검
nano stats --watch 2s
```

> [!TIP]
> Cobra(`spf13/cobra`) 기반의 `nano`는 POSIX 스타일 단축 플래그(`-t`, `-m`, `-r`, `-f`, `-w`), 위치 인자 앞뒤 어디서나 자유로운 플래그 배치(예: `nano init mygame -t cluster -m github.com/acme/mygame`), 하위 명령별 `--help`, 그리고 `nano completion bash|zsh|fish|powershell` 셸 자동 완성을 지원합니다.

## 명령어 레퍼런스

| 명령어 | 용도 |
| --- | --- |
| `nano init [flags] <dir>` | 내장 또는 사용자 정의 템플릿으로 새 Nano 프로젝트를 스캐폴딩합니다 |
| `nano template list` / `export` | 내장 템플릿 목록을 조회하거나 로컬 커스터마이징을 위해 내보냅니다 |
| `nano add component [flags] <Name>` | Nano 컴포넌트(`component.Base` + 3인자 핸들러 + `nanotest` 단위 테스트)를 생성합니다 |
| `nano add node [flags] <name>` | `seed`, `edge` 또는 `domain` 진입점을 추가하고 `nano.yaml`을 업데이트합니다 |
| `nano dev [flags]` | `/readyz` 준비 상태 확인 및 핫 리로드와 함께 `nano.yaml` 토폴로지를 로컬에서 빌드·실행합니다 |
| `nano stats [flags] [addr...]` | `nano.yaml` 노드 또는 명시적 주소 전반의 `/healthz`, `/readyz`, `/stats`를 조회합니다 |
| `nano proto [flags]` | `protoc`로 `.proto` 정의를 컴파일합니다(`protoc-gen-go` + 선택적 `protoc-gen-go-grpc`) |
| `nano doctor [--json]` | Go 버전, `protoc` 플러그인, Docker Compose 및 `nano.yaml` 유효성을 점검합니다 |
| `nano version [--json]` | CLI 버전, Go 런타임, 플랫폼, 커밋 및 빌드 타임스탬프를 출력합니다 |
| `nano completion <shell>` | `bash`, `zsh`, `fish` 또는 `powershell`용 셸 자동 완성 스크립트를 생성합니다 |

---

## 프로젝트 스캐폴딩 (`nano init` & `nano template`)

Nano에는 CI 검증을 거친 3개의 내장 템플릿이 포함되어 있습니다.

| 템플릿 | 모드 | 포함 구성 |
| --- | --- | --- |
| `unified` (기본값) | `unified` | 단일 프로세스 **Unified** 하이브리드 TCP + WebSocket 노드, `nano.WithCodec`, `component.SessionCloser`, 로깅 미들웨어, 통합 오류 핸들러, `/healthz`/`/readyz`/`/stats`, `nano.yaml`, `AGENTS.md`, `nanotest` 기반 단위 테스트 |
| `cluster` | `cluster` | 고유 Edge `node_id`, 자동 더티 세션 동기화, `component.SessionCloser`, `nano.yaml`, `Dockerfile`, `docker-compose.yml`, `nanotest` 기반 단위 테스트를 갖춘 멀티 노드 **Seed + Edge + Room Domain** 토폴로지 |
| `ws-chat` | `unified` | 내장 브라우저 디버그 클라이언트와 `nanotest` 테스트가 포함된 최소 WebSocket 채팅 Unified 노드(`nano.WithComponent` + `codec.JSON()`) |

### 주요 플래그

```bash
nano init --template unified --module github.com/acme/chat ./chat
nano init --template cluster --serializer protobuf ./rpg-cluster
nano init --template ws-chat --no-ai ./quick-demo
```

- `--template <name>`: 내장 템플릿 이름(`unified`, `cluster`, `ws-chat`).
- `--module <path>`: `go.mod`와 `nano.yaml`에 기록할 Go 모듈 경로(기본값은 디렉터리 이름).
- `--serializer <json|protobuf>`: `nano.WithCodec(codec.JSON())` 또는 `nano.WithCodec(codec.Protobuf())`로 연결되는 기본 페이로드 코덱(스캐폴딩된 프로젝트의 기본값은 `json`).
- `--no-ai`: 프로젝트 수준의 `AGENTS.md` 생성을 건너뜁니다.
- `--template-dir <path>`: 내장 템플릿 대신 사용자 정의 로컬 템플릿 디렉터리에서 렌더링합니다.
- `--force`: 비어 있지 않은 디렉터리에도 스캐폴딩을 허용합니다.

### 템플릿 커스터마이징

내장 템플릿을 내보내어 스튜디오나 팀 표준에 맞게 수정할 수 있습니다.

```bash
nano template list
nano template export cluster ./my-studio-template
# ./my-studio-template 내부 파일을 수정한 뒤 해당 템플릿으로 스캐폴딩:
nano init --template-dir ./my-studio-template --module github.com/acme/arena ./arena
```

---

## 선언적 토폴로지 매니페스트 (`nano.yaml`)

`nano init`으로 생성된 모든 프로젝트에는 실행 가능한 노드, 역할, 의존성, 포트, Snowflake Edge ID를 정의하는 `nano.yaml` 파일이 포함됩니다.

```yaml
name: mygame
module: github.com/acme/mygame
mode: cluster
serializer: json

nodes:
  - name: seed
    role: seed
    cmd: ./cmd/seed
    service_addr: 127.0.0.1:24560
    health_addr: 127.0.0.1:28080
  - name: room-1
    role: domain
    cmd: ./cmd/room
    depends_on: [seed]
    service_addr: 127.0.0.1:24562
    health_addr: 127.0.0.1:28082
  - name: edge-1
    role: edge
    cmd: ./cmd/edge
    depends_on: [seed, room-1]
    node_id: 1
    service_addr: 127.0.0.1:24561
    client_addr: 127.0.0.1:24590
    health_addr: 127.0.0.1:28081
```

`nano`는 토폴로지를 시작하거나 변경하기 전에 `nano.yaml`을 자동으로 검증합니다.
- 중복된 노드 이름, 중복된 Edge `node_id` 값, 충돌하는 리슨 주소(`service_addr`, `client_addr`, `health_addr`)를 거부합니다.
- `depends_on`의 순환 참조나 존재하지 않는 노드 참조를 탐지합니다.
- 결정론적인 위상 시작 순서(`seed` -> `domain` -> `edge`)와 우아한 종료 순서(`edge`/`unified` -> `domain` -> `seed`)를 계산합니다.

---

## 컴포넌트, 노드 및 Protobuf 생성

### `nano add component`

`component.Base`를 임베딩하고 표준 3인자 핸들러를 갖춘 즉시 등록 가능한 컴포넌트와 `nanotest`(`nanotest.NewSession` 및 `nanotest.NewRequestContext`) 기반 단위 테스트를 함께 생성합니다.

```bash
nano add component MatchMaker
# 생성되는 파일:
#   internal/service/match_maker.go
#   internal/service/match_maker_test.go
```

선택 플래그: `--dir <path>`(기본값 `internal/service`), `--pkg <name>`, `--force`.

### `nano add node`

`cmd/<name>/main.go`(`nano.WithCodec`, `nano.WithRegistry`, Edge용 `nano.WithNodeID` 포함)를 생성하고, 충돌하지 않는 포트, 적절한 `depends_on`, 그리고 Edge 노드의 경우 자동으로 증가된 Snowflake `node_id`를 포함하여 `nano.yaml`에 노드를 추가합니다.

```bash
nano add node --role domain chat
nano add node --role edge edge-2
```

유효한 역할(role)은 `seed`, `edge`, `domain`(기본값 `domain`)입니다.

### `nano proto`

`--dir`(기본값 `proto`) 아래의 `.proto` 파일을 탐색하여 `protoc`로 컴파일합니다.

```bash
nano proto --dir proto --out . --grpc
```

`PATH`에 `protoc`, `protoc-gen-go`, `protoc-gen-go-grpc`가 누락된 경우 먼저 `nano doctor`를 실행하여 확인하십시오.

---

## 로컬 멀티 노드 오케스트레이션 (`nano dev`)

`nano dev`는 `nano.yaml`의 모든 노드를 위상 순서대로 컴파일하고 실행합니다.

```bash
nano dev
```

`nano dev`가 자동으로 수행하는 작업은 다음과 같습니다.
1. 각 노드 바이너리를 `.nano/bin/<node-name>`으로 빌드합니다.
2. `depends_on` 순서에 따라 각 노드를 시작하고 환경 변수(`NANO_NODE_NAME`, `NANO_NODE_ROLE`, `NANO_LABEL`, `NANO_SERVICE_ADDR`, `NANO_CLIENT_ADDR`, `NANO_HEALTH_ADDR`, `NANO_SEED_ADDR`, `NANO_NODE_ID` 및 `nano.yaml`의 명시적 `env:` 재정의 값)를 주입합니다.
3. 각 노드의 `http://<health_addr>/readyz` 엔드포인트가 HTTP `200`을 반환할 때까지 폴링한 후 의존 노드를 시작합니다.
4. 모든 stdout/stderr 스트림을 색상으로 구분된 `[node-name]` 접두사와 함께 멀티플렉싱하여 출력합니다(`--no-color` 또는 `NO_COLOR=1`로 비활성화 가능).
5. `.go`, `go.mod`, `go.sum`, `nano.yaml`의 변경을 감시하고, 연속 저장을 디바운싱한 뒤 다시 빌드하여 토폴로지를 깔끔하게 재시작합니다(일시적인 컴파일 오류가 발생해도 파일 감시자는 계속 유지됩니다).
6. `Ctrl+C`(`SIGINT`/`SIGTERM`) 수신 시 우아한 종료 순서(`edge`/`unified` -> `domain` -> `seed`)로 노드를 드레이닝하고 중지합니다.

유용한 플래그:
- `--no-watch`: 파일 감시 및 핫 리로드를 비활성화합니다.
- `--only seed,edge-1`: `nano.yaml`의 노드 중 일부만 선택하여 실행합니다. 옵션을 생략하면 모든 노드를 실행합니다. 빈 목록(예: `--only ", ,"`)을 명시하면 빌드 전에 오류가 발생하며 어떤 노드도 실행되지 않습니다.
- `--poll 500ms`: 파일 감시자의 폴링 간격을 조정합니다.
- `--ready-timeout 30s`: 노드별 `/readyz` 준비 대기 타임아웃을 조정합니다.
- `--docker`: 토폴로지 실행을 `docker compose up --build`로 위임합니다.

### `nano dev --mtls` (v0.13+)

Linux 또는 macOS에서 v0.13 클러스터 템플릿과 호환 런타임을 사용하세요. 기존 프로젝트는 진입점과 제외 파일을 먼저 갱신하세요. 단일 Seed와 루프백 주소만 지원합니다. `--docker`, `--only`, 노드 인수 또는 `NANO_*` 재정의는 허용되지 않습니다.

```bash
nano init arena --template cluster -m example.com/arena
cd arena
go mod tidy
nano dev --mtls
```

CLI는 `.nano/mtls/`에 프로젝트 CA(30일)와 노드별 키(인증서 24시간)를 저장합니다. 만료 전 한 시간 이내에 재시작하면 갱신되며 `nano add node` 후 재시작하면 새 인증서가 발급됩니다. CA를 교체하려면 모든 노드를 중지하고 `nano dev --mtls --mtls-reset`을 실행하세요. 기존 키는 덮어쓰지 않습니다. Git과 Docker에서 `.nano/`를 제외하고 배포하거나 시스템에 CA를 등록하지 마세요. 동일한 계정의 프로세스 간에는 격리가 없습니다.

`-nano-mtls` → `NANO_CLUSTER_CA_FILE`, `NANO_CLUSTER_CERT_FILE`, `NANO_CLUSTER_KEY_FILE` · [gRPC mTLS](./transports_and_security.md)

---

## 실시간 토폴로지 진단 (`nano stats`)

`nano.yaml`에 정의된 모든 노드(또는 직접 지정한 주소)의 `/healthz`, `/readyz`, `/stats`를 동시에 조회합니다.

```bash
# nano.yaml에서 모든 health_addr 엔드포인트를 자동 탐색
nano stats

# 2초마다 지속적으로 폴링
nano stats --watch 2s

# 구조화된 JSON 출력 (--watch와 함께 사용하면 NDJSON 출력)
nano stats --json
nano stats --watch 2s --json

# nano.yaml 없이 원격 또는 임의의 노드 조회(/stats에서 실시간 역할 정보 조회)
nano stats 127.0.0.1:28080 127.0.0.1:28081 127.0.0.1:28082
```

테이블 출력 예시:

```text
NODE    ROLE    ADDR             STATUS  CONNS  SESSIONS  QUEUE  MEMBERS  SERVICES
seed    seed    127.0.0.1:28080  ready   0      0         0      3        -
room-1  domain  127.0.0.1:28082  ready   2      42        0      3        room
edge-1  edge    127.0.0.1:28081  ready   42     42        0      3        -
```

단발성 모드(`--watch` 미지정)에서 `nano stats`는 모든 대상 노드가 연결 가능하고 정상(healthy)이며 준비 완료(ready) 상태일 때만 종료 코드 `0`을 반환하므로 배포 검증 및 CI 스모크 테스트에 손쉽게 통합할 수 있습니다.

## 다음 단계

- [시작하기](./get_started.md)에서 컴포넌트, 3인자 핸들러, 세션, 그룹을 더 깊이 살펴보십시오.
- [설계 패턴](./design_patterns.md)에서 4계층 스케줄링, `scheduler.Async`/`Result`, `scheduler.Actor`, 위치 투명한 `Session.Call`을 학습하십시오.
- [분산 클러스터링](./clustering.md)에서 샤딩, `Session.Call`, 자동 더티 동기화(`Session.SyncIfDirty` / `Session.Sync`), 확장 가능한 `cluster.Discovery` 구성 방법을 확인하십시오.
- [관측 가능성 및 운영](./observability_and_operations.md)에서 Kubernetes 프로브 및 컨테이너 기반 E2E 테스트를 살펴보십시오.
