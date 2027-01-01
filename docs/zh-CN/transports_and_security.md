---
title: "传输层与安全"
description: "配置裸 TCP、原生 TCP TLS 1.2+、WebSocket/WSS、单端口混合复用、自定义 KCP/QUIC 传输以及连接治理策略。"
group: production
order: 20
---

# 传输层与安全

Nano 将客户端传输监听器与底层二进制编解码器、组件运行时完全解耦，让你使用同一套 Go 业务处理器同时服务原生移动端/桌面端 TCP 客户端、浏览器 WebSocket 客户端以及自定义流式传输协议。

## 支持的客户端传输模式

| 模式 | 配置方式 | 适用场景 |
| --- | --- | --- |
| **裸 TCP**（默认） | `nano.WithWebSocket(false)` | 原生移动端、桌面端及 Unity/Unreal 游戏客户端。 |
| **原生 TCP + TLS 1.2+** | `nano.WithTLSConfig(cert, key)` | 无需 Sidecar 代理即可强制启用 TLS 1.2+ 加密的 TCP 连接。 |
| **WebSocket（WS / WSS）** | `nano.WithWebSocket(true)` + `nano.WithWSPath("/nano")`（WSS 额外配置 `WithTLSConfig`） | 浏览器、HTML5、Cocos Creator 与小游戏/小程序客户端。 |
| **单端口 TCP + WS 混合复用** | `nano.WithHybridTransport(true)` + `nano.WithWSPath("/nano")` | 在同一个监听端口同时承接裸 TCP 与 WebSocket 客户端。 |
| **可插拔 `cluster.Transport`** | `nano.WithTransport(t)` | KCP、QUIC 或 Unix Domain Socket 等自定义流式传输层。 |

### 单端口混合复用（TCP + WebSocket）

开启 `nano.WithHybridTransport(true)` 后，Nano 会预读每条新连接的首部字节进行协议嗅探：

- 若以 HTTP 升级请求（`GET `）开头，自动交由 `WithWSPath` 对应的 WebSocket 升级处理器接管。
- 其余连接直接进入裸 TCP 二进制解码流程。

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

### 原生 TCP TLS 与 WSS

传入 `nano.WithTLSConfig(certFile, keyFile)` 即可为裸 TCP 与 WebSocket（`wss://`）监听器统一启用 TLS 1.2+ 加密传输：

```go
nano.Listen(":3251",
	nano.WithTLSConfig("/etc/certs/server.crt", "/etc/certs/server.key"),
	nano.WithComponents(components),
)
```

### 可插拔自定义传输层（KCP / QUIC / Unix Socket）

实现 `cluster.Transport` 接口（或使用 `cluster.TransportFunc` 包装监听函数），即可接入任意兼容 `net.Listener` 的自定义传输层：

```go
nano.Listen(":3250",
	nano.WithTransport(cluster.TransportFunc(func(addr string) (net.Listener, error) {
		return kcp.ListenWithOptions(addr, nil, 10, 3)
	})),
	nano.WithComponents(components),
)
```

第三方传输层插件（如 KCP、QUIC 等适配器）统一维护在核心仓库之外的 [Nano Ecosystem](https://github.com/nano-ecosystem) 组织中。

## 连接治理与防滥用保护

面向公网暴露的 Edge 与 Unified 节点建议开启 Nano 内置的传输层防护机制：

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

### 防护策略行为说明

- **`WithMaxConnections(n)`**：基于 `service.Connections` 精确追踪实时在线连接数。超出上限 `n` 的新连接会在分配会话前立即关闭，断开时计数器准确递减。
- **`WithHandshakeTimeout(d)`**：对刚建立的新连接施加读超时截止时间，直到收到 `HandshakeAck` 后才解除，有效抵御 Slowloris 与恶意空连接耗尽资源。
- **`WithIPFilter(fn)`**：在 `Accept()` 之后立即执行；返回 `false` 时直接关闭底层套接字，不计入连接指标也不分配会话。
- **帧合法性校验**：遇到非法包类型（`< 0x01` 或 `> 0x05`）或声明长度超过 `codec.MaxPacketSize`（64 KiB）的畸形数据包，服务端会立即断开该恶意客户端。
- **`WithWriteBacklog(n)`**：限制每个会话的下行发送缓冲区容量（默认 `16`）。慢消费客户端会快速失败并返回 `cluster.ErrBufferExceed`，防止内存无限膨胀。
- **`WithWriteFlushInterval(d)`**：开启会话级 TCP 写合并缓冲，每隔 `d`（或缓冲区累计达到 64 KiB 时立即）刷写一次，大幅降低高频广播场景下的系统调用开销。

## 握手鉴权与版本强制校验

使用 `nano.WithHandshakeHandler` 可以在握手阶段校验客户端上报的 JSON 元数据、强制执行最低客户端版本限制，并在握手响应的 `"user"` 字段中下发自定义服务端信息：

```go
nano.WithHandshakeHandler(func(s *session.Session, raw []byte) (any, error) {
	var req struct {
		Sys struct {
			Version string `json:"version"`
		} `json:"sys"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, err // 下发状态码 500
	}
	if req.Sys.Version < "1.2.0" {
		return nil, &cluster.HandshakeError{
			Code:    cluster.HandshakeCodeOldClient, // 下发状态码 501
			Message: "please update your client to 1.2.0+",
		}
	}
	return map[string]any{"serverVersion": "0.9.0"}, nil
})
```

## 单会话顶号限制与服务端主动踢出

- **重复登录自动顶号**：启用 `nano.WithSingleSession("duplicate login")` 后，当同一 UID 再次在该节点完成绑定时，旧会话会自动收到协议级 `packet.Kick` 通知帧（`{"reason":"duplicate login"}`）并断开。
- **手动踢出**：既可以对单个会话调用 `s.Kick("maintenance")`，也可以在 Edge/Unified 节点上使用 `node.SessionsByUID(uid)` 与 `node.KickByUID(uid, "account suspended")` 按用户维度精准踢出。
- **集群内网 gRPC 加密**：默认情况下，节点间 gRPC 面向可信私有 VPC 或 Docker 内网采用明文通信。在零信任网络环境中，可通过 `nano.WithGRPCOptions(grpc.WithTransportCredentials(creds))` 启用 mTLS 双向认证。
