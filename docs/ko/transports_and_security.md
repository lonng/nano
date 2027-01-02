---
title: "전송 계층 및 보안"
description: "TCP, 네이티브 TCP TLS 1.2+, WebSocket/WSS, 단일 포트 하이브리드 멀티플렉싱, 사용자 정의 KCP/QUIC 전송 계층 및 연결 거버넌스 설정 방법을 안내합니다."
group: production
order: 20
---

# 전송 계층 및 보안

Nano는 클라이언트 전송 계층 리스너를 바이너리 패킷 프레이밍 및 컴포넌트 런타임과 분리합니다. 덕분에 동일한 Go 핸들러 코드로 네이티브 모바일/데스크톱 TCP 클라이언트, 브라우저 WebSocket 클라이언트, 그리고 사용자 정의 스트림 전송 계층 클라이언트를 모두 서비스할 수 있습니다.

## 지원되는 클라이언트 전송 계층

| 모드 | 설정 | 사용 사례 |
| --- | --- | --- |
| **순수 TCP** (기본값) | 기본값 (`WithWebSocket` / `WithHybridTransport` 생략) | 네이티브 모바일, 데스크톱, Unity/Unreal 게임 클라이언트 |
| **네이티브 TCP + TLS 1.2+** | `nano.WithTLS(cert, key)` | 사이드카 프록시 없이 TLS 1.2 이상을 강제하는 암호화된 TCP 연결 |
| **WebSocket (WS / WSS)** | `nano.WithWebSocket()` + `nano.WithWSPath("/nano")` (WSS의 경우 `+ nano.WithTLS`) | 브라우저, HTML5, Cocos Creator 및 미니프로그램 클라이언트 |
| **단일 포트 하이브리드 TCP + WS** | `nano.WithHybridTransport()` + `nano.WithWSPath("/nano")` | 단일 리슨 포트에서 순수 TCP와 WebSocket 클라이언트를 동시에 서비스 |
| **확장 가능한 `cluster.Transport`** | `nano.WithTransport(t)` | KCP, QUIC, Unix 도메인 소켓 등의 사용자 정의 스트림 전송 계층 |

### 단일 포트 하이브리드 TCP + WebSocket

`nano.WithHybridTransport()`를 활성화하면 Nano가 들어오는 모든 연결의 첫 바이트들을 미리 확인(peek)합니다.

- HTTP 업그레이드 요청(`GET `)으로 시작하는 연결은 `WithWSPath`에 등록된 WebSocket 업그레이더로 자동 라우팅됩니다.
- 그 외의 모든 연결은 순수 TCP 패킷 디코더에서 직접 처리됩니다.

```go
nano.Listen(":24590",
	nano.WithHybridTransport(),
	nano.WithWSPath("/nano"),
	nano.WithCheckOrigin(func(r *http.Request) bool {
		return r.Header.Get("Origin") == "https://game.example.com"
	}),
	nano.WithRegistry(registry),
)
```

### 네이티브 TCP TLS 및 WSS

`nano.WithTLS(certFile, keyFile)`를 전달하면 순수 TCP 리스너와 WebSocket(`wss://`) 리스너 모두에서 TLS 1.2+ 암호화를 활성화할 수 있습니다.

```go
nano.Listen(":3251",
	nano.WithTLS("/etc/certs/server.crt", "/etc/certs/server.key"),
	nano.WithRegistry(registry),
)
```

### 확장 가능한 사용자 정의 전송 계층 (KCP / QUIC / Unix 소켓)

`cluster.Transport` 인터페이스를 구현하거나 `cluster.TransportFunc`로 함수를 감싸면 `net.Listener`와 호환되는 어떤 전송 계층이든 주입할 수 있습니다.

```go
nano.Listen(":3250",
	nano.WithTransport(cluster.TransportFunc(func(addr string) (net.Listener, error) {
		return kcp.ListenWithOptions(addr, nil, 10, 3)
	})),
	nano.WithRegistry(registry),
)
```

현재 KCP와 QUIC는 별도 어댑터가 필요합니다. [공식 지원](https://github.com/nano-ecosystem/nano/issues/280)은 계획 단계이며 기본 제공되지 않습니다.

## 연결 거버넌스 및 악용 방지

외부에 노출되는 Edge 및 Unified 노드에서는 Nano가 내장한 전송 계층 보호 기능을 활성화하는 것이 좋습니다.

```go
nano.Listen(":3250",
	nano.WithMaxConnections(20000),
	nano.WithHandshakeTimeout(5*time.Second),
	nano.WithHeartbeatInterval(15*time.Second),
	nano.WithIPFilter(func(addr net.Addr) bool {
		return !blocklist.Contains(addr)
	}),
	nano.WithSingleSession("duplicate login"),
	nano.WithWriteBacklog(128),
	nano.WithWriteFlushInterval(10*time.Millisecond),
	nano.WithRegistry(registry),
)
```

### 보호 기능 동작 요약

- **`WithMaxConnections(n)`**: `session.Connections`로 활성 연결 수를 추적합니다. `n`을 초과하는 연결은 세션 할당 이전에 즉시 종료되며, 연결 종료 시 카운터가 정확하게 감소합니다.
- **`WithHandshakeTimeout(d)`**: 새로 수락된 연결에 `HandshakeAck`가 도착할 때까지 읽기 데드라인을 적용하여 Slowloris 및 유휴 소켓 고갈 공격을 방지합니다.
- **`WithIPFilter(fn)`**: `Accept()` 직후 즉시 실행됩니다. `false`를 반환하면 연결 메트릭을 증가시키거나 세션을 할당하기 전에 소켓을 닫습니다.
- **`nano.WithTrustedWebSocketProxies(netip.MustParsePrefix("192.0.2.10/32"))`**: WS, WSS 및 하이브리드 WebSocket에서는 실제 피어 IP를 추가하거나 신뢰할 수 없는 헤더를 덮어쓰는 프록시만 지정하세요. 직접 연결된 피어를 신뢰할 때만 `X-Forwarded-For`를 오른쪽부터 최대 32홉 확인합니다. `WithIPFilter`와 `Session.RemoteAddr()`는 신뢰 범위 밖의 첫 IP와 포트 0을 받습니다. 기본값이거나 주소가 잘못되었거나 클라이언트를 찾지 못하면 직접 연결된 피어 주소를 사용합니다. 일반 TCP는 헤더를 사용하지 않습니다.
- **프레임 검증**: 잘못된 유형(`< 0x01` 또는 `> 0x05`)이거나 `framing.MaxPacketSize`(64 KiB, `internal/framing`)보다 큰 길이를 선언한 패킷이 들어오면 해당 클라이언트의 연결을 즉시 끊습니다.
- **`WithWriteBacklog(n)`**: 각 세션의 아웃바운드 전송 큐 크기를 제한합니다(기본값 `16`). 수신이 느린 클라이언트가 메모리를 무한정 점유하지 않고 `cluster.ErrSendBufferFull` 오류로 빠르게 실패(fail-fast)하도록 합니다.
- **`WithWriteFlushInterval(d)`**: 세션별로 아웃바운드 TCP 쓰기를 병합(coalescing)하여 `d` 주기마다(또는 버퍼링된 바이트가 64 KiB에 도달하는 즉시) 플러시함으로써 대규모 브로드캐스트 팬아웃 시 시스템 콜 오버헤드를 크게 줄입니다.

## 핸드셰이크 인증 및 버전 강제

`nano.WithHandshakeHandler`를 사용해 클라이언트의 핸드셰이크 JSON을 검사하고, 최소 클라이언트 버전을 강제하며, `"user"` 필드에 서버 메타데이터를 담아 반환할 수 있습니다.

```go
nano.WithHandshakeHandler(func(s *session.Session, raw []byte) (any, error) {
	var req struct {
		Sys struct {
			Version string `json:"version"`
		} `json:"sys"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, err // 코드 500 전송
	}
	if req.Sys.Version < "1.2.0" {
		return nil, &cluster.HandshakeError{
			Code:    cluster.HandshakeCodeOldClient, // 코드 501 전송
			Message: "please update your client to 1.2.0+",
		}
	}
	return map[string]any{"serverVersion": "0.12.0"}, nil
})
```

## 단일 세션 강제 및 서버 주도 연결 종료 (Kick)

- **자동 중복 로그인 차단**: `nano.WithSingleSession("duplicate login")`을 활성화하면 해당 노드에 이미 접속 중인 UID가 새로 바인딩될 때 기존 세션에 프로토콜 수준의 `packet.Kick` 프레임(`{"reason":"duplicate login"}`)을 전송하고 자동으로 연결을 종료합니다.
- **수동 강제 종료**: 특정 세션에서 `s.Kick("maintenance")`를 호출하거나, Edge/Unified 노드에서 `node.SessionsByUID(uid)` 및 `node.KickByUID(uid, "account suspended")`를 사용할 수 있습니다.
- 노드 간 gRPC는 기본적으로 평문입니다. **모든** Seed, Edge, Domain에서 `WithClusterMTLS`를 설정하면 서비스 검색으로 찾은 노드, 역방향 푸시와 노드 간 호출에 TLS 1.3 상호 인증을 적용합니다. `WithTLS`는 클라이언트 진입점만 보호합니다. `WithGRPCOptions`와 함께 사용할 수 없습니다.

### gRPC mTLS (v0.13+)

전용 CA와 노드별 개인 키 및 클라이언트와 서버 인증이 모두 가능한 PEM 인증서 체인(리프 우선)을 사용하세요. 구체적인 로컬 `host:port`를 알리고 DNS 이름 또는 IP를 SAN에 넣으세요. 등록 시 호스트만 확인하며 역할이나 포트는 검사하지 않습니다. 운영 환경에서는 서로 다른 DNS 이름을 사용하고 와일드카드 주소를 피하세요. 서비스 검색 백엔드와 HTTP 진단은 별도로 보호하세요.

```go
nano.Listen("seed-1.internal:24560",
    nano.WithSeed(),
    nano.WithClusterMTLS("/run/nano/ca.pem", "/run/nano/node.pem", "/run/nano/node.key"),
)
```

`/stats`에서 `clusterMTLS: true`와 실제 요청 및 푸시를 확인하세요. 평문과 혼용할 수 없습니다. 별도 보안 클러스터를 검증한 후 기존 연결을 정리하고 트래픽을 전환하세요. 롤백하려면 기존 클러스터로 되돌리세요. 교체 시 두 루트를 함께 배포하고 리프를 바꾼 후 기존 루트를 제거하세요. 단계마다 노드를 다시 시작해 재연결하세요.
