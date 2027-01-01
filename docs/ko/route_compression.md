---
title: "라우트 압축"
description: "2바이트 라우트 사전 코드와 SHA-256 dictVersion 재연결 캐싱을 통해 와이어 오버헤드를 줄입니다."
group: protocol
order: 20
---

# 라우트 압축

## 도입 배경

라우팅 가능한 모든 Nano 메시지(`Request`, `Notify`, `Push`)에는 `room.broadcast`나 `onPlayerState`와 같은 라우트 이름이 포함됩니다. 페이로드가 작고 전송 빈도가 매우 높은 실시간 멀티플레이어 및 모바일 게임에서는 매 패킷마다 전체 UTF-8 라우트 문자열을 반복 전송하면 상당한 대역폭이 낭비됩니다.

라우트 압축을 사용하면 Go 코드에서는 읽기 쉬운 서술형 라우트 이름을 그대로 유지하면서도, 실제 네트워크 전송 시에는 압축된 라우트당 **2바이트**만 전송할 수 있습니다.

![라우트 압축](../images/route-compre.svg)

## 동작 방식

1. 서버 시작 시 `nano.WithDictionary`를 사용해 라우트 이름과 숫자 코드를 매핑하는 정적 `map[string]uint16`을 등록합니다.
2. Nano는 정렬된 `route=code;` 쌍으로부터 결정론적으로 16자리 SHA-256 16진수 다이제스트(`dictVersion`)를 계산합니다.
3. 클라이언트의 첫 번째 핸드셰이크 시, 서버는 `200` 핸드셰이크 응답에 `sys.dictVersion`과 `sys.dict`를 모두 담아 반환합니다.
4. 사전에 등록된 라우트의 경우 클라이언트와 서버 모두 메시지 플래그 바이트의 0번 비트를 `1`로 설정하고, 길이 접두사가 붙은 UTF-8 문자열 대신 2바이트 빅 엔디언 `uint16` 코드로 인코딩합니다.
5. 사전에 등록되지 않은 라우트는 비압축 형식(`bit 0 == 0`)으로 투명하게 계속 동작합니다.

## `dictVersion`을 활용한 재연결 캐싱

모바일 및 불안정한 무선 환경의 클라이언트는 재연결이 빈번하게 발생합니다. 재연결할 때마다 크기가 큰 라우트 사전을 다시 전송하지 않도록 다음 절차를 지원합니다.

1. 클라이언트는 첫 번째 핸드셰이크 이후 `(dictVersion, dict)`를 로컬에 저장합니다.
2. 이후 핸드셰이크 요청 시 `sys.dictVersion`을 함께 전송합니다.

```json
{
  "sys": {
    "version": "1.2.0",
    "dictVersion": "9a4f3c1e7b2048d1"
  }
}
```

3. 클라이언트의 `sys.dictVersion`이 서버의 현재 다이제스트와 일치하면, Nano는 확인용 `sys.dictVersion`은 그대로 반환하되 응답 페이로드에서 **`sys.dict`를 생략**합니다.
4. 서버에 업데이트된 사전이 배포되면 `dictVersion`이 자동으로 변경되므로, 클라이언트는 다음 핸드셰이크에서 최신 `sys.dict`를 수신하게 됩니다.

## 서버 설정

```go
dict := map[string]uint16{
	"edge.Login":     1,
	"room.Join":      2,
	"room.Broadcast": 3,
	"onMembers":      4,
	"onRoomMsg":      5,
}

nano.Listen(":3250",
	nano.WithDictionary(dict),
	nano.WithRegistry(registry),
)
```

## 모범 사례

- **시작 시 한 번만 설정하십시오**: `nano.WithDictionary`는 트래픽이 처리되기 전에 Nano의 패키지 수준 라우트 테이블을 초기화합니다. `nano.Listen` 호출 이후에는 맵을 절대 변경하지 마십시오.
- **코드를 고유하고 일관되게 유지하십시오**: 모든 라우트 문자열은 고유한 `uint16` 코드(`1..65535`)에 매핑되어야 합니다. 무중단 롤링 배포 시 기존 라우트의 번호를 바꾸지 말고 사용하지 않는 새 ID를 추가하십시오.
- **Protocol Buffers 및 쓰기 병합과 함께 사용하십시오**: 고빈도 상태 동기화 환경에서 최대 처리량을 얻으려면 `WithDictionary`를 Nano 기본 Protocol Buffers 코덱(`codec.Protobuf()`) 및 `nano.WithWriteFlushInterval`과 조합해 사용하는 것을 권장합니다.
