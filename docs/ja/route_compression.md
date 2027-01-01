---
title: ルート圧縮
description: "2 バイトのルート辞書コードと SHA-256 dictVersion による再接続キャッシュで通信オーバーヘッドを削減します。"
group: protocol
order: 20
---

# ルート圧縮

## 目的

ルーティング可能なすべての Nano メッセージ（`Request`、`Notify`、`Push`）には、`room.broadcast` や `onPlayerState` といったルート名が含まれます。ペイロードが小さく高頻度で送受信されるリアルタイムマルチプレイヤーゲームやモバイルゲームでは、パケットごとに完全な UTF-8 ルート文字列を繰り返し送信すると大きな帯域の無駄になります。

ルート圧縮を使うと、Go コード上では分かりやすいルート名を保ったまま、ワイヤ上では圧縮されたルート 1 つあたり **2 バイト** のみで送信できます。

![ルート圧縮](../images/route-compre.svg)

## 仕組み

1. サーバー起動時に、`nano.WithDictionary` を使ってルート名と数値コードを対応付ける静的な `map[string]uint16` を登録します。
2. Nano はソート済みの `route=code;` ペアから、16 文字の SHA-256 16 進ダイジェスト（`dictVersion`）を決定論的に計算します。
3. クライアントの初回ハンドシェイク時、サーバーは `200` ハンドシェイクレスポンス内に `sys.dictVersion` と `sys.dict` の両方を返します。
4. 辞書に登録されているルートについては、クライアント・サーバー双方がメッセージの Flag バイトの bit 0 を `1` に設定し、長さプレフィックス付き UTF-8 文字列の代わりに 2 バイト・ビッグエンディアンの `uint16` コードをエンコードします。
5. 辞書に含まれていないルートも、非圧縮形式（`bit 0 == 0`）のまま透過的に動作し続けます。

## `dictVersion` による再接続キャッシュ

モバイル環境や不安定な無線回線ではクライアントの再接続が頻繁に発生します。再接続のたびに大きなルート辞書を再送せずに済むよう、以下の仕組みが用意されています。

1. クライアントは初回ハンドシェイク後に `(dictVersion, dict)` をローカルに永続化します。
2. 以降のハンドシェイクでは、リクエストに `sys.dictVersion` を含めて送信します。

```json
{
  "sys": {
    "version": "1.2.0",
    "dictVersion": "9a4f3c1e7b2048d1"
  }
}
```

3. クライアントの `sys.dictVersion` がサーバーの現在のダイジェストと一致する場合、Nano は確認用の `sys.dictVersion` のみを返し、レスポンスペイロードから **`sys.dict` を省略** します。
4. サーバー側で更新された辞書をデプロイすると `dictVersion` が自動的に変化するため、クライアントは次回のハンドシェイクで最新の `sys.dict` を自動的に受け取ります。

## サーバー設定例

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

## ベストプラクティス

- **起動時に 1 度だけ設定する**: `nano.WithDictionary` はトラフィック受付前に Nano のパッケージレベルルートテーブルを構築します。`nano.Listen` を呼び出した後にマップを変更しないでください。
- **コードの一意性と安定性を保つ**: 各ルート文字列には一意な `uint16` コード（`1..65535`）を割り当てます。ローリングアップデート中に既存コードの番号を振り直すのではなく、新しいルートには未使用の ID を追加してください。
- **Protocol Buffers および書き込み結合と併用する**: 高頻度の状態同期で最大スループットを得るには、`WithDictionary` を Nano デフォルトの Protocol Buffers コーデック（`codec.Protobuf()`）および `nano.WithWriteFlushInterval` と組み合わせて使用してください。
