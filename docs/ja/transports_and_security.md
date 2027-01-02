---
title: トランスポートとセキュリティ
description: "TCP、ネイティブ TCP TLS 1.2+、WebSocket/WSS、単一ポート Hybrid 多重化、カスタム KCP/QUIC トランスポート、接続ガバナンスの設定方法。"
group: production
order: 20
---

# トランスポートとセキュリティ

Nano はクライアント向けトランスポートリスナーをバイナリパケットフレーミングおよびコンポーネントランタイムから分離しています。これにより、ネイティブモバイル／デスクトップの TCP クライアント、ブラウザの WebSocket クライアント、カスタムストリームトランスポートのすべてを同一の Go ハンドラーで処理できます。

## サポートされているクライアントトランスポート

| モード | 設定 | ユースケース |
| --- | --- | --- |
| **生 TCP**（デフォルト） | デフォルト（`WithWebSocket` / `WithHybridTransport` を省略） | ネイティブモバイル、デスクトップ、Unity/Unreal ゲームクライアント。 |
| **ネイティブ TCP + TLS 1.2+** | `nano.WithTLS(cert, key)` | サイドカープロキシなしで最小 TLS 1.2 を強制する暗号化 TCP 接続。 |
| **WebSocket（WS / WSS）** | `nano.WithWebSocket()` + `nano.WithWSPath("/nano")`（WSS は `nano.WithTLS` を併用） | ブラウザ、HTML5、Cocos Creator、ミニプログラムクライアント。 |
| **Hybrid 単一ポート TCP + WS** | `nano.WithHybridTransport()` + `nano.WithWSPath("/nano")` | 単一のリッスンポートで生 TCP と WebSocket の両クライアントを同時収容。 |
| **プラガブル `cluster.Transport`** | `nano.WithTransport(t)` | KCP、QUIC、Unix ドメインソケットなどのカスタムストリームトランスポート。 |

### 単一ポート Hybrid TCP + WebSocket

`nano.WithHybridTransport()` を有効にすると、Nano は着信接続の先頭バイトを先読み（peek）して自動振り分けします。

- HTTP アップグレードリクエスト（`GET `）で始まる接続は、`WithWSPath` で指定された WebSocket アップグレーダーへ自動的にルーティングされます。
- それ以外の接続は、生 TCP パケットデコーダーで直接処理されます。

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

### ネイティブ TCP TLS と WSS

`nano.WithTLS(certFile, keyFile)` を指定すると、生 TCP リスナーおよび WebSocket（`wss://`）リスナーの両方で TLS 1.2+ が有効になります。

```go
nano.Listen(":3251",
	nano.WithTLS("/etc/certs/server.crt", "/etc/certs/server.key"),
	nano.WithRegistry(registry),
)
```

### プラガブルなカスタムトランスポート（KCP / QUIC / Unix ソケット）

`cluster.Transport` インターフェースを実装（または `cluster.TransportFunc` で関数をラップ）することで、任意の `net.Listener` 互換トランスポートを注入できます。

```go
nano.Listen(":3250",
	nano.WithTransport(cluster.TransportFunc(func(addr string) (net.Listener, error) {
		return kcp.ListenWithOptions(addr, nil, 10, 3)
	})),
	nano.WithRegistry(registry),
)
```

現在 KCP と QUIC には独自のアダプターが必要です。[公式対応](https://github.com/nano-ecosystem/nano/issues/280) は計画段階で、まだ同梱されていません。

## 接続ガバナンスと不正利用対策

インターネットに公開される Edge ノードおよび Unified ノードでは、Nano 組み込みのトランスポート保護機能を有効にしておくことを推奨します。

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

### 保護機能の挙動まとめ

- **`WithMaxConnections(n)`**: `session.Connections` を通じてアクティブ接続数を追跡します。`n` を超える接続はセッションを割り当てる前に即座にクローズされ、切断時にカウンターが正確にデクリメントされます。
- **`WithHandshakeTimeout(d)`**: 新規に Accept された接続に対し、`HandshakeAck` が届くまでの読み取りデッドラインを適用し、Slowloris 攻撃やアイドルソケット枯渇を防ぎます。
- **`WithIPFilter(fn)`**: `Accept()` 直後に実行されます。`false` を返した場合、接続メトリクスのインクリメントやセッション割り当てを行う前にソケットを閉じます。
- **`nano.WithTrustedWebSocketProxies(netip.MustParsePrefix("192.0.2.10/32"))`**: WS、WSS、ハイブリッドの WebSocket では、実際の接続元 IP を追記するか、不正なヘッダーを置き換えるプロキシだけを指定します。直前のプロキシが信頼できる場合のみ `X-Forwarded-For` を右から左へ最大 32 ホップ確認し、`WithIPFilter` と `Session.RemoteAddr()` に最初の信頼範囲外の IP（ポート 0）を渡します。未設定、無効な値、クライアント不明の場合は直接の接続元を使います。生 TCP ではヘッダーを使いません。
- **フレーム検証**: 無効な種別（`< 0x01` または `> 0x05`）や `framing.MaxPacketSize`（64 KiB、`internal/framing`）を超える長さを持つ受信パケットは、即座に該当クライアントを切断します。
- **`WithWriteBacklog(n)`**: 各セッションの送信キュー容量に上限を設けます（デフォルト `16`）。処理が遅いコンシューマーに対してメモリを無制限に消費するのではなく、`cluster.ErrSendBufferFull` で早期に失敗させます。
- **`WithWriteFlushInterval(d)`**: セッションごとの TCP 書き込みを結合（コアレッシング）し、`d` 間隔（またはバッファが 64 KiB に達した時点で即座）にフラッシュすることで、大規模ブロードキャスト時のシステムコール負荷を削減します。

## ハンドシェイク認証とバージョン強制

`nano.WithHandshakeHandler` を使用すると、クライアントのハンドシェイク JSON を検証して最小クライアントバージョンを強制したり、`"user"` フィールドにサーバー側メタデータを返したりできます。

```go
nano.WithHandshakeHandler(func(s *session.Session, raw []byte) (any, error) {
	var req struct {
		Sys struct {
			Version string `json:"version"`
		} `json:"sys"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, err // HTTP ライクなコード 500 を返します
	}
	if req.Sys.Version < "1.2.0" {
		return nil, &cluster.HandshakeError{
			Code:    cluster.HandshakeCodeOldClient, // コード 501 を返します
			Message: "please update your client to 1.2.0+",
		}
	}
	return map[string]any{"serverVersion": "0.12.0"}, nil
})
```

## シングルセッション強制とサーバー主導の Kick

- **重複ログインの自動追い出し**: `nano.WithSingleSession("duplicate login")` を有効にすると、そのノード上で既にオンラインの UID が新たにバインドされた際、古いセッションに対してプロトコルレベルの `packet.Kick` フレーム（`{"reason":"duplicate login"}`）を送信して自動的に切断します。
- **手動での追い出し**: 特定のセッションに対して `s.Kick("maintenance")` を呼び出すか、Edge／Unified ノード上で `node.SessionsByUID(uid)` や `node.KickByUID(uid, "account suspended")` を使用します。
- ノード間 gRPC は既定で平文です。**すべての** Seed、Edge、Domain で `WithClusterMTLS` を指定すると、サービス検出先、逆方向のプッシュ、ノード間呼び出しに TLS 1.3 の相互認証を適用します。`WithTLS` はクライアント入口専用です。`WithGRPCOptions` とは併用できません。

### gRPC mTLS (v0.13+)

専用 CA とノードごとの秘密鍵、クライアント・サーバー両用途の PEM 証明書チェーン（リーフが先頭）を用意します。具体的なローカルの `host:port` を通知し、DNS 名または IP を SAN に含めます。登録時に検証するのはホストであり、役割やポートではありません。本番では別々の DNS 名を使用し、ワイルドカードの待受アドレスは避けます。サービス検出基盤と HTTP 診断は別途保護してください。

```go
nano.Listen("seed-1.internal:24560",
    nano.WithSeed(),
    nano.WithClusterMTLS("/run/nano/ca.pem", "/run/nano/node.pem", "/run/nano/node.key"),
)
```

`/stats` の `clusterMTLS: true` と実際の要求・プッシュを確認します。平文との混在はできません。移行時は別に構築した安全なクラスタを検証し、旧クラスタを排出して切り替えます。復旧時は接続先を戻します。更新時は新旧両方のルートを配布し、リーフを交換してから旧ルートを削除します。各段階で再起動し、再接続します。
