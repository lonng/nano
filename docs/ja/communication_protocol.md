---
title: 通信プロトコル
description: "Nano の 2 層バイナリワイヤプロトコル完全仕様：パケットフレーミング、ハンドシェイクネゴシエーション、dictVersion、ハートビート、Kick、メッセージエンコーディング。"
group: protocol
order: 10
---

# 通信プロトコル

Nano は、既存の Pomelo 系クライアントと互換性のあるコンパクトな 2 層バイナリワイヤプロトコルを実装しています。

1. **パケット層（Packet Layer）**: ストリーム指向のトランスポート（TCP、TCP+TLS、WebSocket、WSS、またはカスタム `cluster.Transport`）上で離散パケットをフレーミングし、ハンドシェイクネゴシエーション、ハートビート、サーバー主導の切断を管理します。
2. **メッセージ層（Message Layer）**: メッセージ種別、リクエスト／レスポンスの相関 ID、任意の辞書圧縮ルート識別子、コーデックでエンコードされたアプリケーションペイロード（`codec.Protobuf()` による Protocol Buffers または `codec.JSON()` による JSON）をエンコードします。

![Nano プロトコル層](../images/data-trans.svg)

## パケット層

パケットは 2 つのカテゴリに分かれます。**制御パケット**（`Handshake`、`HandshakeAck`、`Heartbeat`、`Kick`）と、メッセージ層でエンコードされたフレームを運ぶ**データパケット**（`Data`）です。

### パケットフォーマット

すべてのパケットは固定 4 バイトのヘッダーと、それに続く可変長のペイロードボディで構成されます。

![パケットフォーマット](../images/packet-format.svg)

| フィールド | サイズ | エンコーディングと制約 |
| --- | --- | --- |
| `type` | 1 バイト | 符号なしパケット種別（`0x01`–`0x05`）。この範囲外の値を受信するとデコーダーは `packet.ErrWrongPacketType` を返して接続を閉じます。 |
| `length` | 3 バイト | 符号なし 24 ビット・ビッグエンディアンのペイロード長（バイト単位、`0 <= length <= 65536`）。`framing.MaxPacketSize`（64 KiB、`internal/framing`）を超えると `framing.ErrPacketSizeExceeded` で接続を閉じます。 |
| `body` | `length` バイト | バイナリペイロード（`length == 0` の場合は空）。 |

パケット種別一覧：

| コード | 名称 | ボディ | 説明 |
| --- | --- | --- | --- |
| `0x01` | **Handshake** | UTF-8 JSON | クライアントのハンドシェイクリクエストおよびサーバーのハンドシェイクレスポンス（受理または拒否）。 |
| `0x02` | **HandshakeAck** | 空（`len = 0`） | セッションを稼働状態へ遷移させるクライアントからの確認応答。 |
| `0x03` | **Heartbeat** | 空（`len = 0`） | 定期的なキープアライブ ping/pong プローブ。 |
| `0x04` | **Data** | エンコード済み Message | メッセージ層によってフレーミングされたアプリケーションメッセージ。 |
| `0x05` | **Kick** | 任意の UTF-8 JSON | ソケットを閉じる直前にサーバーが送信する切断通知。 |

### ハンドシェイクネゴシエーション

トランスポート接続の確立直後に、クライアントとサーバーは `Handshake`（`0x01`）パケット内で JSON メタデータを交換します。`nano.WithHandshakeTimeout` が設定されている場合、サーバーは `HandshakeAck` が届くまで読み取りデッドラインを適用します。

![ハンドシェイクフロー](../images/handshake.svg)

#### クライアントハンドシェイクリクエスト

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

- `sys.version`: クライアント SDK またはアプリケーションのバージョン文字列。
- `sys.type`: クライアントのプラットフォームまたは SDK 識別子（例: `js-websocket`、`ios`、`android`、`go-client`）。
- `sys.dictVersion`: 以前のハンドシェイクでキャッシュした任意の 16 文字の 16 進ダイジェスト。サーバーの現在の辞書バージョンと一致する場合、サーバーはレスポンスから `sys.dict` を省略します。
- `user`: `nano.WithHandshakeValidator` または `nano.WithHandshakeHandler` で検証する任意のアプリケーション定義メタデータ。

#### サーバーハンドシェイクレスポンス（成功 — `200`）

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

- `code`: 成功時は `200`（`cluster.HandshakeCodeOK`）。
- `sys.heartbeat`: ネゴシエートされたハートビート間隔（秒単位、`nano.WithHeartbeatInterval` から導出される `float64`）。
- `sys.servertime`: サーバーの現在 UTC Unix タイムスタンプ（秒）。
- `sys.dictVersion`: `nano.WithDictionary` が設定されている場合に付与されます。ソートされた `route=code;` ペアの SHA-256 ハッシュの先頭 16 文字（16 進表記）です。
- `sys.dict`: ルート辞書が設定されており、**かつ**クライアントが一致する `sys.dictVersion` を送信しなかった場合に付与されます。
- `user`: `nano.WithHandshakeHandler` が非 nil の値を返した場合に付与されます。

#### サーバーハンドシェイクレスポンス（拒否 — `500` / `501`）

`WithHandshakeValidator` または `WithHandshakeHandler` がエラーを返した場合、Nano はソケットを閉じる前に拒否用の `Handshake` パケットを書き込みます。

```json
{
  "code": 501,
  "message": "client version too old"
}
```

- `*cluster.HandshakeError{Code: cluster.HandshakeCodeOldClient, Message: "..."}` を返すと、カスタムメッセージ付きでコード `501`（`HandshakeCodeOldClient`）が送信されます。
- その他の非 nil エラーを返すと、コード `500`（`cluster.HandshakeCodeError`）が送信されます。

#### ハンドシェイクの完了

`200` レスポンスを受け取ったクライアントは、空の `HandshakeAck`（`0x02`）パケットを送信します。`HandshakeAck` より前に送信された `Data`（`0x04`）パケットはすべて拒否され、接続が切断されます。

### ハートビート

`Heartbeat`（`0x03`）パケットのボディは空（`length = 0`）です。

![ハートビートフロー](../images/heartbeat.svg)

- サーバーは `Heartbeat` 間隔（`nano.WithHeartbeatInterval`、デフォルト `30s`）ごとに `Heartbeat` パケットを送信します。
- クライアントは `Heartbeat` で応答します（任意の有効な受信パケットでもセッションの `lastAt` タイムスタンプが更新されます）。
- `2 * Heartbeat` を超えてパケットが 1 つも届かない場合、サーバーは接続を閉じ、（各コンポーネントのスケジューラーレーン上で）`component.SessionCloser` および `session.Lifetime.OnClosed` を発火させます。

### Kick パケット

`s.Kick(reason)` を呼び出した場合（または UID の重複バインドによって `nano.WithSingleSession` が発火した場合）、Nano は接続を閉じる前にベストエフォートで `Kick`（`0x05`）パケットを送信します。

- `reason` が空でない場合、パケットボディは UTF-8 JSON になります。

```json
{"reason":"duplicate login"}
```

- `reason` が空の場合、パケットボディは `length = 0` になります。
- クラスターモードでは、Domain ノードから `s.Kick(reason)` を呼び出すと `Kick: true` および `Reason` を設定した `CloseSession` RPC が接続元の Edge ノードへ転送され、Edge ノードがクライアントへ `Kick` フレームを送信します。

## メッセージ層

すべての `Data`（`0x04`）パケットは、可変長ヘッダーとシリアライズ済みアプリケーションペイロードで構成される 1 つのメッセージを運びます。

![メッセージヘッダー](../images/message-header.svg)

ヘッダーフィールド：

- **Flag**（1 バイト、必須）: メッセージ種別とルート圧縮ビットをエンコードします。
- **Message ID**（0–10 バイト、任意）: `Request` と `Response` のみに存在します。符号なし 64 ビット整数をリトルエンディアンの base-128 varint（1 バイトあたり 7 ペイロードビット、MSB `1` は後続バイトあり）でエンコードします。
- **Route**（任意）: `Request`、`Notify`、`Push` に存在し、`Response` では省略されます。

### Flag バイト

![Flag フィールド](../images/message-flag.svg)

- **Bits 7–4**（4 ビット）: 予約領域（`0000`）。
- **Bits 3–1**（3 ビット）: メッセージ種別（`0x00`–`0x03`）。
- **Bit 0**（1 ビット）: ルート圧縮フラグ（`1` = 2 バイト・ビッグエンディアン辞書コード、`0` = 長さプレフィックス付き UTF-8 ルート文字列）。

### メッセージ種別

![メッセージ種別](../images/message-type.svg)

| 種別 | Bits 3–1 | ワイヤヘッダーフィールド |
| --- | --- | --- |
| `Request`（`0x00`） | `000` | `<flag>` `<message id>` `<route>` |
| `Notify`（`0x01`） | `001` | `<flag>` `<route>` |
| `Response`（`0x02`） | `010` | `<flag>` `<message id>` |
| `Push`（`0x03`） | `011` | `<flag>` `<route>` |

### ルートエンコーディング

![ルート圧縮](../images/route-compre.svg)

- **圧縮あり（`bit 0 == 1`）**: ハンドシェイク辞書で解決される 2 バイト・ビッグエンディアンの符号なし整数（`uint16`）。
- **圧縮なし（`bit 0 == 0`）**: 1 バイトの符号なし長さプレフィックス（`uint8`、最大 255 バイト）と、それに続く UTF-8 ルートバイト列。
