---
title: "통신 프로토콜"
description: "패킷 프레이밍, 핸드셰이크 협상, dictVersion, 하트비트, Kick 및 메시지 인코딩을 포함한 Nano의 2계층 바이너리 와이어 프로토콜 전체 명세입니다."
group: protocol
order: 10
---

# 통신 프로토콜

Nano는 기존 Pomelo 계열 클라이언트와 호환되는 간결한 2계층 바이너리 와이어 프로토콜을 구현합니다.

1. **패킷 계층 (Packet Layer)**: 스트림 지향 전송 계층(TCP, TCP+TLS, WebSocket, WSS 또는 사용자 정의 `cluster.Transport`) 위에서 개별 패킷을 프레이밍하고, 핸드셰이크 협상, 하트비트, 서버 주도 연결 종료를 관리합니다.
2. **메시지 계층 (Message Layer)**: 메시지 유형, 요청/응답 상관관계 ID, 선택적 사전 압축 라우트 식별자, 그리고 코덱으로 인코딩된 애플리케이션 페이로드(`codec.Protobuf()` 기반 Protocol Buffers 또는 `codec.JSON()` 기반 JSON)를 인코딩합니다.

![Nano 프로토콜 계층](../images/data-trans.svg)

## 패킷 계층

패킷은 크게 **제어 패킷**(`Handshake`, `HandshakeAck`, `Heartbeat`, `Kick`)과 메시지 계층에서 인코딩된 프레임을 운반하는 **데이터 패킷**(`Data`)으로 나뉩니다.

### 패킷 형식

모든 패킷은 고정 4바이트 헤더와 가변 길이 페이로드 본문으로 구성됩니다.

![패킷 형식](../images/packet-format.svg)

| 필드 | 크기 | 인코딩 및 제약 조건 |
| --- | --- | --- |
| `type` | 1바이트 | 부호 없는 패킷 유형(`0x01`–`0x05`). 이 범위를 벗어나는 값이 수신되면 디코더가 `packet.ErrWrongPacketType`을 반환하고 연결을 종료합니다. |
| `length` | 3바이트 | 부호 없는 24비트 빅 엔디언(big-endian) 페이로드 바이트 길이(`0 <= length <= 65536`). `framing.MaxPacketSize`(64 KiB, `internal/framing`)를 초과하면 `framing.ErrPacketSizeExceeded` 오류와 함께 연결을 종료합니다. |
| `body` | `length` 바이트 | 바이너리 페이로드(`length == 0`인 경우 비어 있음). |

패킷 유형:

| 코드 | 이름 | 본문 | 설명 |
| --- | --- | --- | --- |
| `0x01` | **Handshake** | UTF-8 JSON | 클라이언트 핸드셰이크 요청 및 서버 핸드셰이크 응답(수락 또는 거부). |
| `0x02` | **HandshakeAck** | 비어 있음 (`len = 0`) | 세션을 정상 동작 상태로 전환하는 클라이언트 확인 응답. |
| `0x03` | **Heartbeat** | 비어 있음 (`len = 0`) | 주기적 연결 유지(keepalive) 핑/퐁 프로브. |
| `0x04` | **Data** | 인코딩된 메시지 | 메시지 계층에서 프레이밍된 애플리케이션 메시지. |
| `0x05` | **Kick** | 선택적 UTF-8 JSON | 소켓을 닫기 전에 전송하는 서버 주도 연결 종료 통지. |

### 핸드셰이크 협상

전송 계층 연결이 수립되면 즉시 클라이언트와 서버가 `Handshake`(`0x01`) 패킷 내부에 JSON 메타데이터를 담아 교환합니다. `nano.WithHandshakeTimeout`이 설정된 경우, 서버는 `HandshakeAck`가 도착할 때까지 읽기 데드라인을 적용합니다.

![핸드셰이크 흐름](../images/handshake.svg)

#### 클라이언트 핸드셰이크 요청

```json
{
  "sys": {
    "version": "1.2.0",
    "type": "go-client",
    "dictVersion": "9a4f3c1e7b2048d1"
  },
  "user": {
    "token": "eyJhbGciOi..."
  }
}
```

- `sys.version`: 클라이언트 SDK 또는 애플리케이션 버전 문자열입니다.
- `sys.type`: 클라이언트 플랫폼 또는 SDK 식별자입니다(예: `js-websocket`, `ios`, `android`, `go-client`).
- `sys.dictVersion`: 이전 핸드셰이크에서 캐싱한 선택적 16자리 16진수 다이제스트입니다. 서버의 현재 사전 버전과 일치하면 서버는 응답에서 `sys.dict`를 생략합니다.
- `user`: `nano.WithHandshakeValidator` 또는 `nano.WithHandshakeHandler`에서 검사하는 선택적 애플리케이션 정의 메타데이터입니다.

#### 서버 핸드셰이크 응답 (성공 — `200`)

```json
{
  "code": 200,
  "sys": {
    "heartbeat": 30,
    "servertime": 1700000000,
    "dictVersion": "9a4f3c1e7b2048d1",
    "dict": {
      "room.join": 1,
      "room.message": 2,
      "onMessage": 3
    }
  },
  "user": {
    "region": "ap-east-1"
  }
}
```

- `code`: 성공 시 `200`(`cluster.HandshakeCodeOK`)을 반환합니다.
- `sys.heartbeat`: 협상된 하트비트 간격(초 단위, `nano.WithHeartbeatInterval`에서 파생된 float64 값)입니다.
- `sys.servertime`: 현재 서버의 UTC Unix 타임스탬프(초 단위)입니다.
- `sys.dictVersion`: `nano.WithDictionary`가 설정된 경우 포함되며, 정렬된 `route=code;` 쌍의 SHA-256 해시 앞 16자리 16진수 문자열입니다.
- `sys.dict`: 라우트 사전이 설정되어 있고 클라이언트가 일치하는 `sys.dictVersion`을 제공하지 않은 경우 포함됩니다.
- `user`: `nano.WithHandshakeHandler`가 non-nil 값을 반환한 경우 포함됩니다.

#### 서버 핸드셰이크 응답 (거부 — `500` / `501`)

`WithHandshakeValidator` 또는 `WithHandshakeHandler`가 오류를 반환하면 Nano는 소켓을 닫기 전에 거부 `Handshake` 패킷을 전송합니다.

```json
{
  "code": 501,
  "message": "client version too old"
}
```

- `*cluster.HandshakeError{Code: cluster.HandshakeCodeOldClient, Message: "..."}`를 반환하면 사용자 정의 메시지와 함께 코드 `501`(`HandshakeCodeOldClient`)을 전송합니다.
- 그 외의 non-nil 오류를 반환하면 코드 `500`(`cluster.HandshakeCodeError`)을 전송합니다.

#### 핸드셰이크 완료

`200` 응답을 수신한 클라이언트는 본문이 비어 있는 `HandshakeAck`(`0x02`) 패킷을 전송합니다. `HandshakeAck` 이전에 도착하는 모든 `Data`(`0x04`) 패킷은 거부되며 연결이 즉시 종료됩니다.

### 하트비트

`Heartbeat`(`0x03`) 패킷은 본문이 비어 있습니다(`length = 0`).

![하트비트 흐름](../images/heartbeat.svg)

- 서버는 `Heartbeat` 간격(`nano.WithHeartbeatInterval`, 기본값 `30s`)마다 `Heartbeat` 패킷을 전송합니다.
- 클라이언트는 `Heartbeat`로 응답합니다(유효한 패킷이 수신되면 세션의 `lastAt` 타임스탬프도 함께 갱신됩니다).
- `2 * Heartbeat` 시간을 초과하여 아무 패킷도 도착하지 않으면 서버가 연결을 닫고 (각 컴포넌트의 스케줄러 레인에서) `component.SessionCloser`와 `session.Lifetime.OnClosed`를 호출합니다.

### Kick 패킷

`s.Kick(reason)`을 호출하거나 중복 UID 바인딩으로 인해 `nano.WithSingleSession`이 동작하면, 연결을 닫기 전에 최선형(best-effort)으로 `Kick`(`0x05`) 패킷을 전송합니다.

- `reason`이 비어 있지 않으면 패킷 본문은 UTF-8 JSON 형식입니다.

```json
{"reason":"duplicate login"}
```

- `reason`이 비어 있으면 패킷 본문 길이는 `length = 0`입니다.
- 클러스터 모드에서 Domain 노드가 `s.Kick(reason)`을 호출하면 `Kick: true`와 `Reason`이 담긴 `CloseSession` RPC를 원본 Edge 노드로 전달하며, Edge 노드가 클라이언트에게 `Kick` 프레임을 전송합니다.

## 메시지 계층

모든 `Data`(`0x04`) 패킷은 가변 길이 헤더와 직렬화된 애플리케이션 페이로드로 인코딩된 메시지 하나를 운반합니다.

![메시지 헤더](../images/message-header.svg)

헤더 필드:

- **Flag** (1바이트, 필수): 메시지 유형과 라우트 압축 비트를 인코딩합니다.
- **Message ID** (0–10바이트, 선택): `Request`와 `Response`에만 포함됩니다. 리틀 엔디언 base-128 varint로 인코딩된 부호 없는 64비트 정수입니다(바이트당 7비트 페이로드, MSB가 `1`이면 후속 바이트가 있음을 나타냄).
- **Route** (선택): `Request`, `Notify`, `Push`에 포함되며 `Response`에서는 생략됩니다.

### Flag 바이트

![Flag 필드](../images/message-flag.svg)

- **비트 7–4** (4비트): 예약 영역(`0000`).
- **비트 3–1** (3비트): 메시지 유형(`0x00`–`0x03`).
- **비트 0** (1비트): 라우트 압축 플래그(`1` = 2바이트 빅 엔디언 사전 코드, `0` = 길이 접두사가 붙은 UTF-8 라우트 문자열).

### 메시지 유형

![메시지 유형](../images/message-type.svg)

| 유형 | 비트 3–1 | 와이어 헤더 필드 |
| --- | --- | --- |
| `Request` (`0x00`) | `000` | `<flag>` `<message id>` `<route>` |
| `Notify` (`0x01`) | `001` | `<flag>` `<route>` |
| `Response` (`0x02`) | `010` | `<flag>` `<message id>` |
| `Push` (`0x03`) | `011` | `<flag>` `<route>` |

### 라우트 인코딩

![라우트 압축](../images/route-compre.svg)

- **압축 (`bit 0 == 1`)**: 핸드셰이크 사전으로 해석되는 2바이트 빅 엔디언 부호 없는 정수(`uint16`)입니다.
- **비압축 (`bit 0 == 0`)**: 1바이트 부호 없는 길이 접두사(`uint8`, 최대 255바이트) 뒤에 UTF-8 라우트 바이트가 이어집니다.
