---
title: Communication Protocol
description: "Complete specification of Nano's two-layer binary wire protocol: packet framing, handshake negotiation, dictVersion, heartbeats, Kick, and message encoding."
group: protocol
order: 10
---

# Communication Protocol

Nano implements a compact, two-layer binary wire protocol compatible with existing Pomelo-family clients:

1. **Packet layer**: Frames discrete packets over stream-oriented transports (TCP, TCP+TLS, WebSocket, WSS, or custom `cluster.Transport`), managing handshake negotiation, heartbeats, and server-initiated disconnects.
2. **Message layer**: Encodes message types, request/response correlation IDs, optional dictionary-compressed route identifiers, and codec-encoded application payloads (Protocol Buffers via `codec.Protobuf()` or JSON via `codec.JSON()`).

![Nano Protocol Layers](images/data-trans.svg)

## Packet Layer

Packets fall into two categories: **control packets** (`Handshake`, `HandshakeAck`, `Heartbeat`, `Kick`) and **data packets** (`Data`), which carry encoded frames from the message layer.

### Packet Format

Every packet begins with a fixed 4-byte header followed by a variable-length payload body:

![Packet Format](images/packet-format.svg)

| Field | Size | Encoding & Constraints |
| --- | --- | --- |
| `type` | 1 byte | Unsigned packet type (`0x01`–`0x05`). Any value outside this range causes the decoder to return `packet.ErrWrongPacketType` and close the connection. |
| `length` | 3 bytes | Unsigned 24-bit big-endian payload length in bytes (`0 <= length <= 65536`). Exceeding `framing.MaxPacketSize` (64 KiB, `internal/framing`) closes the connection with `framing.ErrPacketSizeExceeded`. |
| `body` | `length` bytes | Binary payload (empty when `length == 0`). |

Packet types:

| Code | Name | Body | Description |
| --- | --- | --- | --- |
| `0x01` | **Handshake** | UTF-8 JSON | Client handshake request and server handshake response (accept or reject). |
| `0x02` | **HandshakeAck** | Empty (`len = 0`) | Client acknowledgment transitioning the session to working state. |
| `0x03` | **Heartbeat** | Empty (`len = 0`) | Periodic keepalive ping/pong probe. |
| `0x04` | **Data** | Encoded Message | Application message framed by the message layer. |
| `0x05` | **Kick** | Optional UTF-8 JSON | Server-initiated disconnect notice before closing the socket. |

### Handshake Negotiation

Immediately after establishing a transport connection, the client and server exchange JSON metadata inside `Handshake` (`0x01`) packets. If `nano.WithHandshakeTimeout` is configured, the server enforces a read deadline until `HandshakeAck` arrives.

![Handshake Flow](images/handshake.svg)

#### Client Handshake Request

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

- `sys.version`: Client SDK or application version string.
- `sys.type`: Client platform or SDK identifier (for example, `js-websocket`, `ios`, `android`, `go-client`).
- `sys.dictVersion`: Optional 16-character hex digest cached from a prior handshake. When it matches the server's current dictionary version, the server omits `sys.dict` from the response.
- `user`: Optional application-defined metadata inspected by `nano.WithHandshakeValidator` or `nano.WithHandshakeHandler`.

#### Server Handshake Response (Success — `200`)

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

- `code`: `200` (`cluster.HandshakeCodeOK`) on success.
- `sys.heartbeat`: Negotiated heartbeat interval in seconds (float64 derived from `nano.WithHeartbeatInterval`).
- `sys.servertime`: Current server UTC Unix timestamp in seconds.
- `sys.dictVersion`: Present when `nano.WithDictionary` is configured; the first 16 hex characters of the SHA-256 hash of sorted `route=code;` pairs.
- `sys.dict`: Present when a route dictionary is configured **and** the client did not supply a matching `sys.dictVersion`.
- `user`: Present when `nano.WithHandshakeHandler` returns a non-nil value.

#### Server Handshake Response (Rejection — `500` / `501`)

When `WithHandshakeValidator` or `WithHandshakeHandler` returns an error, Nano writes a rejection `Handshake` packet before closing the socket:

```json
{
  "code": 501,
  "message": "client version too old"
}
```

- Returning `*cluster.HandshakeError{Code: cluster.HandshakeCodeOldClient, Message: "..."}` sends code `501` (`HandshakeCodeOldClient`) with the custom message.
- Returning any other non-nil error sends code `500` (`cluster.HandshakeCodeError`).

#### Handshake Completion

After receiving a `200` response, the client sends an empty `HandshakeAck` (`0x02`) packet. Any `Data` (`0x04`) packet sent prior to `HandshakeAck` is rejected and closes the connection.

### Heartbeat

A `Heartbeat` (`0x03`) packet has an empty body (`length = 0`).

![Heartbeat Flow](images/heartbeat.svg)

- The server sends a `Heartbeat` packet every `Heartbeat` interval (`nano.WithHeartbeatInterval`, default `30s`).
- Clients reply with `Heartbeat` (any incoming valid packet also refreshes the session's `lastAt` timestamp).
- If no packet arrives for more than `2 * Heartbeat`, the server closes the connection and triggers `component.SessionCloser` (on each component's scheduler lane) and `session.Lifetime.OnClosed`.

### Kick Packet

Calling `s.Kick(reason)` (or triggering `nano.WithSingleSession` on duplicate UID bind) writes a best-effort `Kick` (`0x05`) packet before closing the connection.

- When `reason` is non-empty, the packet body is UTF-8 JSON:

```json
{"reason":"duplicate login"}
```

- When `reason` is empty, the packet body has `length = 0`.
- In clustered mode, calling `s.Kick(reason)` from a Domain node forwards a `CloseSession` RPC with `Kick: true` and `Reason` to the originating Edge node, which delivers the `Kick` frame to the client.

## Message Layer

Every `Data` (`0x04`) packet carries one message encoded as a variable-length header followed by the serialized application payload.

![Message Header](images/message-header.svg)

Header fields:

- **Flag** (1 byte, required): Encodes message type and route compression bit.
- **Message ID** (0–10 bytes, optional): Present for `Request` and `Response` only; unsigned 64-bit integer encoded as a little-endian base-128 varint (7 payload bits per byte, MSB `1` indicates continuation).
- **Route** (optional): Present for `Request`, `Notify`, and `Push`; omitted for `Response`.

### Flag Byte

![Flag Field](images/message-flag.svg)

- **Bits 7–4** (4 bits): Reserved (`0000`).
- **Bits 3–1** (3 bits): Message type (`0x00`–`0x03`).
- **Bit 0** (1 bit): Route compression flag (`1` = 2-byte big-endian dictionary code, `0` = length-prefixed UTF-8 route string).

### Message Types

![Message Types](images/message-type.svg)

| Type | Bits 3–1 | Wire Header Fields |
| --- | --- | --- |
| `Request` (`0x00`) | `000` | `<flag>` `<message id>` `<route>` |
| `Notify` (`0x01`) | `001` | `<flag>` `<route>` |
| `Response` (`0x02`) | `010` | `<flag>` `<message id>` |
| `Push` (`0x03`) | `011` | `<flag>` `<route>` |

### Route Encoding

![Route Compression](images/route-compre.svg)

- **Compressed (`bit 0 == 1`)**: 2-byte big-endian unsigned integer (`uint16`) resolved via the handshake dictionary.
- **Uncompressed (`bit 0 == 0`)**: 1-byte unsigned length prefix (`uint8`, maximum 255 bytes) followed by the UTF-8 route bytes.
