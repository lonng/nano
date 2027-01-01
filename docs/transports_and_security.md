---
title: Transports & Security
description: "Configure TCP, native TCP TLS 1.2+, WebSocket/WSS, single-port Hybrid multiplexing, custom KCP/QUIC transports, and connection governance."
group: production
order: 20
---

# Transports & Security

Nano decouples client transport listeners from its binary packet codec and component runtime, allowing you to serve native mobile/desktop TCP clients, browser WebSocket clients, and custom stream transports from the same Go handlers.

## Supported Client Transports

| Mode | Configuration | Use Case |
| --- | --- | --- |
| **Raw TCP** (default) | `nano.WithIsWebsocket(false)` | Native mobile, desktop, and Unity/Unreal game clients. |
| **Native TCP + TLS 1.2+** | `nano.WithTLSConfig(cert, key)` | Encrypted TCP connections enforcing TLS 1.2 minimum without a sidecar proxy. |
| **WebSocket (WS / WSS)** | `nano.WithIsWebsocket(true)` + `nano.WithWSPath("/nano")` (+ `WithTLSConfig` for WSS) | Browser, HTML5, Cocos Creator, and mini-program clients. |
| **Hybrid Single-Port TCP + WS** | `nano.WithHybridTransport(true)` + `nano.WithWSPath("/nano")` | Serve both raw TCP and WebSocket clients simultaneously on a single listen port. |
| **Pluggable `cluster.Transport`** | `nano.WithTransport(t)` | Custom stream transports such as KCP, QUIC, or Unix domain sockets. |

### Single-Port Hybrid TCP + WebSocket

When `nano.WithHybridTransport(true)` is enabled, Nano peeks the initial bytes of each incoming connection:

- Connections beginning with an HTTP upgrade request (`GET `) are routed automatically to the WebSocket upgrader at `WithWSPath`.
- All other connections are handled directly by the raw TCP packet decoder.

```go
nano.Listen(":24590",
	nano.WithHybridTransport(true),
	nano.WithWSPath("/nano"),
	nano.WithCheckOriginFunc(func(r *http.Request) bool {
		return r.Header.Get("Origin") == "https://game.example.com"
	}),
	nano.WithComponents(components),
)
```

### Native TCP TLS & WSS

Pass `nano.WithTLSConfig(certFile, keyFile)` to enable TLS 1.2+ on both raw TCP listeners and WebSocket (`wss://`) listeners:

```go
nano.Listen(":3251",
	nano.WithTLSConfig("/etc/certs/server.crt", "/etc/certs/server.key"),
	nano.WithComponents(components),
)
```

### Pluggable Custom Transports (KCP / QUIC / Unix Sockets)

Implement the `cluster.Transport` interface (or wrap a function with `cluster.TransportFunc`) to inject any `net.Listener`-compatible transport:

```go
nano.Listen(":3250",
	nano.WithTransport(cluster.TransportFunc(func(addr string) (net.Listener, error) {
		return kcp.ListenWithOptions(addr, nil, 10, 3)
	})),
	nano.WithComponents(components),
)
```

Third-party transport adapters (such as KCP or QUIC) are maintained outside the core module under the [Nano Ecosystem](https://github.com/nano-ecosystem) organization.

## Connection Governance & Abuse Protection

Public-facing Gate and Standalone nodes should enable Nano's built-in transport guards:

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
	nano.WithComponents(components),
)
```

### Guard Behavior Summary

- **`WithMaxConnections(n)`**: Tracks live connections via `service.Connections`. Connections exceeding `n` are closed immediately before session allocation, and the counter decrements accurately on disconnect.
- **`WithHandshakeTimeout(d)`**: Applies a read deadline to newly accepted connections until `HandshakeAck` arrives, preventing slowloris / idle-socket exhaustion.
- **`WithIPFilter(fn)`**: Runs immediately upon `Accept()`; returning `false` closes the socket before incrementing connection metrics or allocating a session.
- **Frame Validation**: Incoming packets with invalid types (`< 0x01` or `> 0x05`) or declaring lengths larger than `codec.MaxPacketSize` (64 KiB) immediately disconnect the offending client.
- **`WithWriteBacklog(n)`**: Bounds each session's outbound send queue (default `16`). Slow consumers fail fast with `cluster.ErrBufferExceed` rather than growing unbounded memory.
- **`WithWriteFlushInterval(d)`**: Coalesces outbound TCP writes per session and flushes every `d` (or immediately when buffered bytes reach 64 KiB), cutting syscall overhead under high broadcast fan-out.

## Handshake Authentication & Version Enforcement

Use `nano.WithHandshakeHandler` to inspect the client's handshake JSON, enforce minimum client versions, and return server metadata under the `"user"` field:

```go
nano.WithHandshakeHandler(func(s *session.Session, raw []byte) (any, error) {
	var req struct {
		Sys struct {
			Version string `json:"version"`
		} `json:"sys"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, err // sends HTTP-like code 500
	}
	if req.Sys.Version < "1.2.0" {
		return nil, &cluster.HandshakeError{
			Code:    cluster.HandshakeCodeOldClient, // sends code 501
			Message: "please update your client to 1.2.0+",
		}
	}
	return map[string]any{"serverVersion": "0.9.0"}, nil
})
```

## Single-Session Enforcement & Server-Initiated Kick

- **Automatic duplicate-login eviction**: Enable `nano.WithSingleSession("duplicate login")` so binding a UID that is already online on the node automatically kicks older sessions with a protocol-level `packet.Kick` frame (`{"reason":"duplicate login"}`).
- **Manual eviction**: Call `s.Kick("maintenance")` on a specific session, or use `node.SessionsByUID(uid)` and `node.KickByUID(uid, "account suspended")` on a Gate/Standalone node.
- **Inter-node gRPC TLS**: By default, inter-node gRPC uses insecure credentials for trusted private VPCs/Docker networks. In zero-trust environments, pass mTLS credentials via `nano.WithGrpcOptions(grpc.WithTransportCredentials(creds))`.
