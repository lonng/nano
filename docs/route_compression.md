# Route Compression

## Motivation

Every routable Nano message (`Request`, `Notify`, and `Push`) carries a route string such as `Room.Join` or `onPlayerMoved`. When payloads are small—common in real-time action games and mobile networks—repeating full UTF-8 route names in every packet wastes significant bandwidth and lowers the effective payload ratio.

Shortening route names directly in application code hurts readability and maintainability. Dictionary-based route compression gives you descriptive route names in code while sending only 2 bytes on the wire.

## How It Works

1. You define a static mapping from route names to 16-bit unsigned integer codes (`map[string]uint16`) on the server during startup.
2. When a client connects, Nano automatically includes the dictionary under `sys.dict` in the JSON handshake response.
3. For any route present in the dictionary, both client and server set the route compression flag (bit 0 of the message flag byte) to `1` and transmit the 2-byte big-endian code instead of the length-prefixed route string.
4. Routes not listed in the dictionary continue to work transparently in uncompressed form.

## Configuring Route Compression

Pass your route dictionary to `nano.Listen` with `nano.WithDictionary`:

```go
dict := map[string]uint16{
	"room.join":      1,
	"room.message":   2,
	"onMembers":      3,
	"onNewUser":      4,
	"onMessage":      5,
}

nano.Listen(":3250",
	nano.WithDictionary(dict),
	nano.WithComponents(components),
)
```

## Notes and Best Practices

- **Initialize at startup only**: `nano.WithDictionary` populates Nano's package-level route table once before traffic is served. Do not mutate the dictionary concurrently at runtime.
- **Keep route codes unique**: Every route string should map to a unique `uint16` code. Duplicate routes or codes log a warning and overwrite previous entries.
- **Pair with Protocol Buffers**: For maximum wire efficiency on mobile or high-frequency games, combine route compression with Nano's default Protocol Buffers serializer (`serialize/protobuf`).

---

*Portions of this design are inspired by [Pomelo Route Compression](https://github.com/NetEase/pomelo/wiki/Route-compression).*
