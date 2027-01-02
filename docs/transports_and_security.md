---
title: Transports & Security
description: "Configure TCP, native TCP TLS 1.2+, WebSocket/WSS, single-port Hybrid multiplexing, custom KCP/QUIC transports, and connection governance."
group: production
order: 20
---

# Transports & Security

Nano decouples client transport listeners from its binary packet framing and component runtime, allowing you to serve native mobile/desktop TCP clients, browser WebSocket clients, and custom stream transports from the same Go handlers.

## Supported Client Transports

| Mode | Configuration | Use Case |
| --- | --- | --- |
| **Raw TCP** (default) | Default (omit `WithWebSocket` / `WithHybridTransport`) | Native mobile, desktop, and Unity/Unreal game clients. |
| **Native TCP + TLS 1.2+** | `nano.WithTLS(cert, key)` | Encrypted TCP connections enforcing TLS 1.2 minimum without a sidecar proxy. |
| **WebSocket (WS / WSS)** | `nano.WithWebSocket()` + `nano.WithWSPath("/nano")` (+ `nano.WithTLS` for WSS) | Browser, HTML5, Cocos Creator, and mini-program clients. |
| **Hybrid Single-Port TCP + WS** | `nano.WithHybridTransport()` + `nano.WithWSPath("/nano")` | Serve both raw TCP and WebSocket clients simultaneously on a single listen port. |
| **Pluggable `cluster.Transport`** | `nano.WithTransport(t)` | Custom stream transports such as KCP, QUIC, or Unix domain sockets. |

### Single-Port Hybrid TCP + WebSocket

When `nano.WithHybridTransport()` is enabled, Nano peeks the initial bytes of each incoming connection:

- Connections beginning with an HTTP upgrade request (`GET `) are routed automatically to the WebSocket upgrader at `WithWSPath`.
- All other connections are handled directly by the raw TCP packet decoder.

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

### Native TCP TLS & WSS

Pass `nano.WithTLS(certFile, keyFile)` to enable TLS 1.2+ on both raw TCP listeners and WebSocket (`wss://`) listeners:

```go
nano.Listen(":3251",
	nano.WithTLS("/etc/certs/server.crt", "/etc/certs/server.key"),
	nano.WithRegistry(registry),
)
```

### Pluggable Custom Transports (KCP / QUIC / Unix Sockets)

Implement the `cluster.Transport` interface (or wrap a function with `cluster.TransportFunc`) to inject any `net.Listener`-compatible transport:

```go
nano.Listen(":3250",
	nano.WithTransport(cluster.TransportFunc(func(addr string) (net.Listener, error) {
		return kcp.ListenWithOptions(addr, nil, 10, 3)
	})),
	nano.WithRegistry(registry),
)
```

KCP and QUIC require custom adapters today. [Official profiles](https://github.com/nano-ecosystem/nano/issues/280) are planned, not bundled transports.

## Connection Governance & Abuse Protection

Public-facing Edge and Unified nodes should enable Nano's built-in transport guards:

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

### Guard Behavior Summary

- **`WithMaxConnections(n)`**: Tracks live connections via `session.Connections`. Connections exceeding `n` are closed immediately before session allocation, and the counter decrements accurately on disconnect.
- **`WithHandshakeTimeout(d)`**: Applies a read deadline to newly accepted connections until `HandshakeAck` arrives, preventing slowloris / idle-socket exhaustion.
- **`WithIPFilter(fn)`**: Runs immediately upon `Accept()`; returning `false` closes the socket before incrementing connection metrics or allocating a session.
- **`nano.WithTrustedWebSocketProxies(netip.MustParsePrefix("192.0.2.10/32"))`**: For WS, WSS and hybrid WebSockets, list only proxies that append the actual peer IP or replace untrusted headers. Only a trusted socket peer enables `X-Forwarded-For`. Nano scans right to left (up to 32 hops); `WithIPFilter` and `Session.RemoteAddr()` see the first untrusted IP with port 0. By default, on a malformed hop or without a usable client, they see the socket peer. Raw TCP never uses headers.
- **Frame Validation**: Incoming packets with invalid types (`< 0x01` or `> 0x05`) or declaring lengths larger than `framing.MaxPacketSize` (64 KiB, `internal/framing`) immediately disconnect the offending client.
- **`WithWriteBacklog(n)`**: Bounds each session's outbound send queue (default `16`). Slow consumers fail fast with `cluster.ErrSendBufferFull` rather than growing unbounded memory.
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
	return map[string]any{"serverVersion": "0.12.0"}, nil
})
```

## Single-Session Enforcement & Server-Initiated Kick

- **Automatic duplicate-login eviction**: Enable `nano.WithSingleSession("duplicate login")` so binding a UID that is already online on the node automatically kicks older sessions with a protocol-level `packet.Kick` frame (`{"reason":"duplicate login"}`).
- **Manual eviction**: Call `s.Kick("maintenance")` on a specific session, or use `node.SessionsByUID(uid)` and `node.KickByUID(uid, "account suspended")` on an Edge/Unified node.
- Inter-node gRPC is plaintext by default. Set `WithClusterMTLS` on **every** Seed, Edge and Domain for mutual TLS 1.3, including discovery peers, reverse pushes and calls. `WithTLS` protects only client ingress. Do not combine cluster mTLS with `WithGRPCOptions`.

### gRPC mTLS (v0.13+)

Use a dedicated cluster CA and a separate key and PEM chain per node (leaf first, client and server authentication). Use a concrete local `host:port` and a matching DNS or IP SAN for every advertised target. Registration verifies the host, not a role or port; assign distinct production DNS identities. Never use a wildcard bind as an identity. Protect discovery and HTTP diagnostics separately.

```go
nano.Listen("seed-1.internal:24560",
    nano.WithSeed(),
    nano.WithClusterMTLS("/run/nano/ca.pem", "/run/nano/node.pem", "/run/nano/node.key"),
)
```

Check `clusterMTLS: true` in `/stats` and verify a real request and push. Mixed-mode peers cannot join. Migrate via a separate secured pool, validate it, drain the old pool and switch ingress; switch back for rollback. To rotate, distribute both roots, replace leaves, then remove the old root. Restart each node at every stage to reload files and reconnect.
