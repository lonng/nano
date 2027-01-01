---
title: "通信协议"
description: "Nano 双层二进制通信协议完整规范：报文分帧、握手协商、dictVersion、心跳保活、Kick 踢出与消息编码。"
group: protocol
order: 10
---

# 通信协议

Nano 实现了一套紧凑的双层二进制通信协议，兼容现有 Pomelo 生态客户端：

1. **Packet 封包层**：在面向流的传输层（TCP、TCP+TLS、WebSocket、WSS 或自定义 `cluster.Transport`）之上划分独立的数据包边界，并负责握手协商、心跳保活与服务端主动断开连接。
2. **Message 消息层**：编码消息类型、请求/响应关联 ID、可选的字典压缩路由以及经编解码器编码的业务载荷（通过 `codec.Protobuf()` 使用 Protocol Buffers 或通过 `codec.JSON()` 使用 JSON）。

![Nano 协议分层](../images/data-trans.svg)

## Packet 封包层

数据包分为两大类：**控制包**（`Handshake`、`HandshakeAck`、`Heartbeat`、`Kick`）与**数据包**（`Data`），其中 `Data` 包用于承载消息层编码后的业务帧。

### 报文格式

每个数据包均由固定的 4 字节包头与变长包体组成：

![报文格式](../images/packet-format.svg)

| 字段 | 大小 | 编码与约束 |
| --- | --- | --- |
| `type` | 1 字节 | 无符号包类型（`0x01`–`0x05`）。任何超出该范围的值都会触发解码器返回 `packet.ErrWrongPacketType` 并断开连接。 |
| `length` | 3 字节 | 无符号 24 位大端序包体字节长度（`0 <= length <= 65536`）。超过 `framing.MaxPacketSize`（64 KiB，`internal/framing`）将返回 `framing.ErrPacketSizeExceeded` 并断开连接。 |
| `body` | `length` 字节 | 二进制载荷（当 `length == 0` 时为空）。 |

包类型定义如下：

| 编码 | 名称 | 包体格式 | 说明 |
| --- | --- | --- | --- |
| `0x01` | **Handshake** | UTF-8 JSON | 客户端握手请求及服务端握手响应（接受或拒绝）。 |
| `0x02` | **HandshakeAck** | 空（`len = 0`） | 客户端握手确认包，收到后会话正式进入工作状态。 |
| `0x03` | **Heartbeat** | 空（`len = 0`） | 周期性保活探测包。 |
| `0x04` | **Data** | 编码后的 Message | 承载消息层应用帧。 |
| `0x05` | **Kick** | 可选 UTF-8 JSON | 服务端在关闭底层连接前下发的主动踢出通知。 |

### 握手协商

传输层连接建立后，客户端与服务端会立即通过 `Handshake`（`0x01`）包交换 JSON 元数据。如果配置了 `nano.WithHandshakeTimeout`，服务端会对连接设置读超时截止时间，直至收到 `HandshakeAck` 为止。

![握手流程](../images/handshake.svg)

#### 客户端握手请求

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

- `sys.version`：客户端 SDK 或应用版本号字符串。
- `sys.type`：客户端平台或 SDK 标识（如 `js-websocket`、`ios`、`android`、`go-client`）。
- `sys.dictVersion`：可选的 16 位十六进制摘要，来自客户端上次握手缓存。若与服务端当前路由字典版本一致，服务端将在响应中省略 `sys.dict`。
- `user`：可选的应用自定义元数据，可由 `nano.WithHandshakeValidator` 或 `nano.WithHandshakeHandler` 校验解析。

#### 服务端握手响应（成功 — `200`）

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

- `code`：成功时为 `200`（`cluster.HandshakeCodeOK`）。
- `sys.heartbeat`：协商后的心跳间隔（单位：秒，float64，来源于 `nano.WithHeartbeatInterval`）。
- `sys.servertime`：服务端当前 UTC Unix 时间戳（秒）。
- `sys.dictVersion`：当配置了 `nano.WithDictionary` 时存在；为按字典序排序后的 `route=code;` 拼接串的 SHA-256 哈希前 16 个十六进制字符。
- `sys.dict`：当配置了路由字典**且**客户端未提供匹配的 `sys.dictVersion` 时下发。
- `user`：当 `nano.WithHandshakeHandler` 返回非 nil 值时附带。

#### 服务端握手响应（拒绝 — `500` / `501`）

当 `WithHandshakeValidator` 或 `WithHandshakeHandler` 返回错误时，Nano 会在关闭连接前向客户端写入拒绝状态的 `Handshake` 响应包：

```json
{
  "code": 501,
  "message": "client version too old"
}
```

- 返回 `*cluster.HandshakeError{Code: cluster.HandshakeCodeOldClient, Message: "..."}` 时，下发状态码 `501`（`HandshakeCodeOldClient`）与自定义提示消息。
- 返回其他任意非 nil 错误时，下发状态码 `500`（`cluster.HandshakeCodeError`）。

#### 握手完成

客户端收到 `200` 响应后，需发送一个空的 `HandshakeAck`（`0x02`）包。在收到 `HandshakeAck` 之前发送的任何 `Data`（`0x04`）包都会被服务端拒绝并直接关闭连接。

### 心跳机制

`Heartbeat`（`0x03`）数据包包体为空（`length = 0`）。

![心跳流程](../images/heartbeat.svg)

- 服务端每隔一个 `Heartbeat` 周期（由 `nano.WithHeartbeatInterval` 配置，默认 `30s`）下发一次 `Heartbeat` 包。
- 客户端回复 `Heartbeat`（此外，任何合法的上行包都会刷新会话的 `lastAt` 活跃时间）。
- 若超过 `2 * Heartbeat` 未收到任何数据包，服务端将判定连接超时并关闭会话，同时触发 `component.SessionCloser`（在各组件自身的调度车道上）与 `session.Lifetime.OnClosed`。

### Kick 踢出包

调用 `s.Kick(reason)`（或因重复绑定 UID 触发 `nano.WithSingleSession`）时，Nano 会在关闭连接前尽最大努力向客户端发送一个 `Kick`（`0x05`）包。

- 当 `reason` 非空时，包体为 UTF-8 JSON：

```json
{"reason":"duplicate login"}
```

- 当 `reason` 为空时，包体长度为 `0`。
- 在分布式集群模式下，从 Domain 节点调用 `s.Kick(reason)` 会向源 Edge 节点转发带有 `Kick: true` 和 `Reason` 的 `CloseSession` RPC，由 Edge 节点将 `Kick` 帧下发给客户端。

## Message 消息层

每个 `Data`（`0x04`）包承载一条应用消息，由变长消息头和序列化后的业务载荷组成。

![消息头结构](../images/message-header.svg)

消息头字段说明：

- **Flag**（1 字节，必选）：编码消息类型及路由压缩标志位。
- **Message ID**（0–10 字节，可选）：仅在 `Request` 与 `Response` 中存在；采用小端序 base-128 varint 编码的无符号 64 位整数（每字节低 7 位存放有效载荷，最高位 `1` 表示后续仍有字节）。
- **Route**（可选）：存在于 `Request`、`Notify` 和 `Push` 中；`Response` 不包含路由字段。

### Flag 标志字节

![Flag 标志位](../images/message-flag.svg)

- **Bits 7–4**（4 位）：保留位（`0000`）。
- **Bits 3–1**（3 位）：消息类型（`0x00`–`0x03`）。
- **Bit 0**（1 位）：路由压缩标志位（`1` = 2 字节大端序字典编码，`0` = 长度前缀 + UTF-8 路由字符串）。

### 消息类型

![消息类型](../images/message-type.svg)

| 类型 | Bits 3–1 | 传输层消息头字段 |
| --- | --- | --- |
| `Request`（`0x00`） | `000` | `<flag>` `<message id>` `<route>` |
| `Notify`（`0x01`） | `001` | `<flag>` `<route>` |
| `Response`（`0x02`） | `010` | `<flag>` `<message id>` |
| `Push`（`0x03`） | `011` | `<flag>` `<route>` |

### 路由编码

![路由压缩](../images/route-compre.svg)

- **压缩模式（`bit 0 == 1`）**：2 字节大端序无符号整数（`uint16`），通过握手阶段协商的路由字典还原。
- **非压缩模式（`bit 0 == 0`）**：1 字节无符号长度前缀（`uint8`，最大 255 字节），紧跟 UTF-8 编码的路由字符串字节。
