---
title: "路由压缩"
description: "通过 2 字节路由字典编码与基于 SHA-256 dictVersion 的重连缓存显著降低协议带宽开销。"
group: protocol
order: 20
---

# 路由压缩

## 设计动机

每条需要路由分发的消息（`Request`、`Notify` 和 `Push`）都会携带路由名（例如 `room.broadcast` 或 `onPlayerState`）。在实时多人在线游戏与手游场景中，数据包载荷通常很小但发送极为频繁，如果在每个包中都重复传输完整的 UTF-8 路由字符串，会造成显著的带宽浪费。

路由压缩让你在 Go 业务代码中继续使用语义清晰的路由名称，而在网络传输层每条压缩路由仅占用 **2 字节**。

![路由压缩示意图](../images/route-compre.svg)

## 工作原理

1. 服务器启动时，通过 `nano.WithDictionary` 注册一份静态路由映射表 `map[string]uint16`，将路由名映射为数字编码。
2. Nano 会按排序后的 `route=code;` 键值对确定性地计算出 16 位十六进制 SHA-256 摘要（`dictVersion`）。
3. 客户端首次握手时，服务端在 `200` 握手响应中同时下发 `sys.dictVersion` 和完整的 `sys.dict`。
4. 对于存在于字典中的路由，客户端与服务端均会将消息 Flag 字节的第 0 位置为 `1`，并使用 2 字节大端序 `uint16` 编码替代带长度前缀的 UTF-8 字符串。
5. 未收录在字典中的路由仍会自动以非压缩模式（`bit 0 == 0`）透明工作。

## 基于 `dictVersion` 的重连缓存

移动端及弱网环境下的客户端往往频繁重连。为了避免每次重连都重复下发庞大的路由字典，协议内置了版本协商机制：

1. 客户端首次握手成功后，在本地持久化保存 `(dictVersion, dict)`。
2. 后续重连握手时，客户端在握手请求中携带 `sys.dictVersion`：

```json
{
  "sys": {
    "version": "1.2.0",
    "dictVersion": "9a4f3c1e7b2048d1"
  }
}
```

3. 当客户端上报的 `sys.dictVersion` 与服务端当前摘要一致时，Nano 仍会在响应中返回 `sys.dictVersion` 以作确认，但会**省略 `sys.dict`** 字段，显著减小握手响应包体积。
4. 一旦服务端发布了更新后的路由字典，`dictVersion` 会自动变化，客户端在下一次握手时即可自动拉取最新的 `sys.dict`。

## 服务端配置示例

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

## 最佳实践

- **启动时一次性配置**：`nano.WithDictionary` 会在开始接收流量前初始化包级路由表，调用 `nano.Listen` 之后切勿再修改该 map。
- **保持编码唯一且稳定**：每条路由应对应唯一的 `uint16` 编码（`1..65535`）。滚动升级新增路由时，请分配尚未使用的编号，避免重排已有路由的编码。
- **配合 Protocol Buffers 与写合并使用**：在高频状态同步场景下，建议将 `WithDictionary` 与 Nano 默认的 Protocol Buffers 编解码器（`codec.Protobuf()`）及 `nano.WithWriteFlushInterval` 搭配使用，以获得极致的网络吞吐量。
