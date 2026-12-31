# Communication Protocol

Nano uses a compact, two-layer binary wire protocol compatible with the Pomelo protocol:

1. **Packet layer**: Handles framing over a byte stream (TCP or WebSocket), handshake negotiation, heartbeats, and server-initiated disconnects.
2. **Message layer**: Encodes message types, request/response correlation IDs, route names (optionally compressed via a dictionary), and serialized application payloads (Protocol Buffers or JSON).

Because the two layers are decoupled, either layer can be understood, tested, or replaced independently.

![Nano Protocol Layers](images/data-trans.svg)

## Packet Layer

The packet layer frames data over connection-oriented transports. Packets fall into two categories: **control packets** (handshake, handshake ACK, heartbeat, kick) and **data packets** (carrying encoded messages from the message layer).

### Packet Format

Every packet consists of a fixed 4-byte header followed by a variable-length body:

![Packet Format](images/packet-format.svg)

| Field | Size | Description |
| --- | --- | --- |
| `type` | 1 byte | Packet type identifier (`0x01`–`0x05`). |
| `length` | 3 bytes | Body length in bytes, encoded as an unsigned 24-bit big-endian integer (max 64 KiB by default in Nano's decoder). |
| `body` | `length` bytes | Binary payload (empty when `length == 0`). |

Packet type values:

- `0x01` — **Handshake**: Client handshake request and server handshake response.
- `0x02` — **HandshakeAck**: Client acknowledgment completing the handshake.
- `0x03` — **Heartbeat**: Keepalive probe (empty body, `length == 0`).
- `0x04` — **Data**: Application message encoded by the message layer.
- `0x05` — **Kick**: Server-initiated disconnect notice.

### Handshake

Immediately after opening a transport connection, the client and server exchange initialization metadata encoded as uncompressed UTF-8 JSON inside `Handshake` packets.

**Client handshake request:**

```json
{
  "sys": {
    "version": "1.1.1",
    "type": "js-websocket"
  },
  "user": {}
}
```

- `sys.version`: Client SDK version string.
- `sys.type`: Client platform or SDK identifier (for example, `js-websocket`, `ios`, `android`).
- `user`: Optional application-specific handshake data, validated on the server when `nano.WithHandshakeValidator` is configured.

**Server handshake response:**

```json
{
  "code": 200,
  "sys": {
    "heartbeat": 30,
    "servertime": 1700000000,
    "dict": {}
  }
}
```

- `code`: Status code (`200` OK, `500` error, `501` incompatible client version).
- `sys.heartbeat`: Heartbeat interval in seconds.
- `sys.servertime`: Current server UTC Unix timestamp in seconds.
- `sys.dict`: Optional route compression dictionary (`map[string]uint16`), included when configured via `nano.WithDictionary`.

**Handshake flow:**

![Handshake Flow](images/handshake.svg)

1. The client connects and sends a `Handshake` packet.
2. The server validates the payload and replies with a `Handshake` response packet.
3. The client sends a `HandshakeAck` packet. Only after the server receives `HandshakeAck` does the session transition to the working state and accept `Data` packets.

### Heartbeat

A `Heartbeat` packet carries an empty body (`length = 0`).

![Heartbeat Flow](images/heartbeat.svg)

Both sides exchange heartbeats at the negotiated heartbeat interval (`nano.WithHeartbeatInterval`, default `30s`). If the server receives no packet from a client for more than twice the heartbeat interval (`2 * Heartbeat`), it closes the connection.

### Data Packet

A `Data` packet transports an opaque binary payload produced by the message layer. The packet layer does not inspect or modify the payload.

### Kick Packet

A `Kick` packet signals that the server is intentionally disconnecting the client before closing the underlying socket.

## Message Layer

The message layer encodes an application message inside a `Data` packet. Each message has a variable-length header followed by the serialized payload.

![Message Header](images/message-header.svg)

The header consists of:

- **Flag** (1 byte, required): Encodes the message type and route compression bit.
- **Message ID** (0–10 bytes, optional): Present only for `Request` and `Response` messages; encoded as a little-endian [base-128 varint](https://protobuf.dev/programming-guides/encoding/#varints) (`uint64`).
- **Route** (optional): Present for `Request`, `Notify`, and `Push` messages; omitted for `Response` messages.

### Flag Byte

![Flag Field](images/message-flag.svg)

Only the lower 4 bits are currently used; the upper 4 bits are reserved:

- **Bits 1–3** (3 bits): Message type (`0`–`3` in use; `4`–`7` reserved).
- **Bit 0** (1 bit): Route compression flag (`1` = dictionary-compressed 16-bit code, `0` = raw UTF-8 route string).

### Message Types

Bits 1–3 of the flag byte determine which optional header fields follow:

![Message Types](images/message-type.svg)

| Type | Bits 1–3 | Header Fields |
| --- | --- | --- |
| `Request` (`0x00`) | `000` | `<flag>` `<message id>` `<route>` |
| `Notify` (`0x01`) | `001` | `<flag>` `<route>` |
| `Response` (`0x02`) | `010` | `<flag>` `<message id>` |
| `Push` (`0x03`) | `011` | `<flag>` `<route>` |

### Route Encoding

Bit 0 of the flag byte determines how the route field is encoded:

![Route Compression](images/route-compre.svg)

- **Compressed (`bit 0 == 1`)**: A 2-byte big-endian unsigned integer (`uint16`) that maps to the full route string via the handshake dictionary.
- **Uncompressed (`bit 0 == 0`)**: A 1-byte length prefix (`uint8`, max 255 bytes) followed by the UTF-8 route string bytes.

---

*Portions of this specification and diagrams are adapted from the [Pomelo Communication Protocol](https://github.com/NetEase/pomelo/wiki/Communication-Protocol).*
