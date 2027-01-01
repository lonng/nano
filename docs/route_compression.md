---
title: Route Compression
description: "Reduce wire overhead using 2-byte route dictionary codes and SHA-256 dictVersion reconnect caching."
group: protocol
order: 20
---

# Route Compression

## Motivation

Every routable Nano message (`Request`, `Notify`, and `Push`) includes a route name such as `room.broadcast` or `onPlayerState`. In real-time multiplayer and mobile games where payloads are small and frequent, repeating full UTF-8 route strings on every packet wastes significant bandwidth.

Route compression lets you keep descriptive route names in Go code while transmitting only **2 bytes** per compressed route on the wire.

![Route Compression](images/route-compre.svg)

## How It Works

1. At server startup, you register a static `map[string]uint16` mapping route names to numeric codes using `nano.WithDictionary`.
2. Nano deterministically computes a 16-character SHA-256 hex digest (`dictVersion`) from the sorted `route=code;` pairs.
3. On a client's first handshake, the server returns both `sys.dictVersion` and `sys.dict` inside the `200` handshake response.
4. For any route in the dictionary, both client and server set bit 0 of the message flag byte to `1` and encode the 2-byte big-endian `uint16` code instead of the length-prefixed UTF-8 string.
5. Routes not present in the dictionary continue to work transparently in uncompressed form (`bit 0 == 0`).

## Reconnect Caching with `dictVersion`

Mobile and unstable wireless clients reconnect frequently. To avoid re-sending a large route dictionary on every reconnect:

1. The client persists `(dictVersion, dict)` locally after its first handshake.
2. On subsequent handshakes, the client sends `sys.dictVersion` in its handshake request:

```json
{
  "sys": {
    "version": "1.2.0",
    "dictVersion": "9a4f3c1e7b2048d1"
  }
}
```

3. When the client's `sys.dictVersion` matches the server's current digest, Nano still returns `sys.dictVersion` for confirmation and **omits `sys.dict`** from the response payload.
4. Whenever the server deploys an updated dictionary, its `dictVersion` changes automatically and clients receive the fresh `sys.dict` on their next handshake.

## Server Configuration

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

## Best Practices

- **Configure once at startup**: `nano.WithDictionary` populates Nano's package-level route table before traffic is served. Never mutate the map after calling `nano.Listen`.
- **Keep codes unique and stable**: Every route string should map to a unique `uint16` code (`1..65535`). Append new routes with unused IDs rather than renumbering existing ones during rolling upgrades.
- **Combine with Protocol Buffers and write coalescing**: Pair `WithDictionary` with Nano's default Protocol Buffers codec (`codec.Protobuf()`) and `nano.WithWriteFlushInterval` for maximum throughput on high-frequency state sync.
