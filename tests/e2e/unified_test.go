// Copyright (c) nano Authors. All Rights Reserved.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in all
// copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
// SOFTWARE.

//go:build e2e

package e2e

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/tests/e2e/client"
)

func TestUnifiedTCPAndTLS(t *testing.T) {
	tcpAddr := envOr("E2E_TCP_ADDR", "127.0.0.1:3250")
	tcpHealth := envOr("E2E_TCP_HEALTH", "http://127.0.0.1:18080")
	tlsAddr := envOr("E2E_TLS_ADDR", "127.0.0.1:3251")
	tlsHealth := envOr("E2E_TLS_HEALTH", "http://127.0.0.1:18081")
	ipFilterAddr := envOr("E2E_IPFILTER_ADDR", "127.0.0.1:3252")
	ipFilterHealth := envOr("E2E_IPFILTER_HEALTH", "http://127.0.0.1:18083")

	assertHealthy(t, tcpHealth)
	assertHealthy(t, tlsHealth)
	assertHealthy(t, ipFilterHealth)

	waitStats(t, tcpHealth, 5*time.Second, "role==unified", func(s cluster.StatsSnapshot) bool {
		return s.Role == cluster.RoleUnified
	})

	waitZeroConns := func(t *testing.T, healthURL string) {
		t.Helper()
		waitStats(t, healthURL, 5*time.Second, "connections==0 and activeSessions==0", func(s cluster.StatsSnapshot) bool {
			return s.Connections == 0 && s.ActiveSessions == 0
		})
	}

	t.Run("RawTCPHandshakeEchoMiddlewareAndIdentity", func(t *testing.T) {
		ctx := testCtx(t, 10*time.Second)
		c, err := client.DialTCP(ctx, tcpAddr)
		if err != nil {
			t.Fatalf("DialTCP failed: %v", err)
		}
		defer func() { _ = c.Close() }()

		var id identityResp
		if err := c.Request(ctx, "gate.Login", &loginReq{UID: 1001, Tag: "alpha"}, &id); err != nil {
			t.Fatalf("gate.Login failed: %v", err)
		}
		if id.UID != 1001 || id.SID == 0 || id.Node != "unified-tcp" || id.Tag != "alpha" {
			t.Fatalf("unexpected login identity: %+v", id)
		}

		var echo echoResp
		if err := c.Request(ctx, "gate.Echo", &echoReq{Text: "hello"}, &echo); err != nil {
			t.Fatalf("gate.Echo failed: %v", err)
		}
		if echo.Reply != "echo:hello" || echo.Node != "unified-tcp" || echo.MiddlewareTag != "tagged:unified-tcp" {
			t.Fatalf("unexpected echo response: %+v", echo)
		}
	})

	t.Run("ErrorHandlerAndPanicRecovery", func(t *testing.T) {
		ctx := testCtx(t, 10*time.Second)
		c, err := client.DialTCP(ctx, tcpAddr)
		if err != nil {
			t.Fatalf("DialTCP failed: %v", err)
		}
		defer func() { _ = c.Close() }()

		var errResp errorResp
		if err := c.Request(ctx, "gate.Fail", &echoReq{}, &errResp); err != nil {
			t.Fatalf("gate.Fail request failed: %v", err)
		}
		if errResp.Error != "simulated handler failure" {
			t.Fatalf("expected error handler payload, got %+v", errResp)
		}

		// Trigger a handler panic via Notify and verify the session survives and keeps serving requests.
		if err := c.Notify("gate.Panic", &echoReq{}); err != nil {
			t.Fatalf("gate.Panic notify failed: %v", err)
		}
		var echo echoResp
		if err := c.Request(ctx, "gate.Echo", &echoReq{Text: "after-panic"}, &echo); err != nil {
			t.Fatalf("gate.Echo after panic failed: %v", err)
		}
		if echo.Reply != "echo:after-panic" {
			t.Fatalf("unexpected echo after panic: %+v", echo)
		}
	})

	t.Run("SessionKick", func(t *testing.T) {
		ctx := testCtx(t, 10*time.Second)
		c, err := client.DialTCP(ctx, tcpAddr)
		if err != nil {
			t.Fatalf("DialTCP failed: %v", err)
		}
		defer func() { _ = c.Close() }()

		if err := c.Notify("gate.KickSelf", &kickReq{Reason: "maintenance"}); err != nil {
			t.Fatalf("gate.KickSelf failed: %v", err)
		}
		reason, err := c.WaitKick(ctx)
		if err != nil {
			t.Fatalf("WaitKick failed: %v", err)
		}
		if reason != "maintenance" {
			t.Fatalf("expected kick reason 'maintenance', got %q", reason)
		}
		if err := c.WaitClosed(ctx); err != nil {
			t.Fatalf("expected connection to close after kick: %v", err)
		}
	})

	t.Run("SingleSessionDuplicateUIDEviction", func(t *testing.T) {
		ctx := testCtx(t, 10*time.Second)
		c1, err := client.DialTCP(ctx, tcpAddr)
		if err != nil {
			t.Fatalf("DialTCP c1 failed: %v", err)
		}
		defer func() { _ = c1.Close() }()

		var id1 identityResp
		if err := c1.Request(ctx, "gate.Login", &loginReq{UID: 5001}, &id1); err != nil {
			t.Fatalf("c1 Login failed: %v", err)
		}

		c2, err := client.DialTCP(ctx, tcpAddr)
		if err != nil {
			t.Fatalf("DialTCP c2 failed: %v", err)
		}
		defer func() { _ = c2.Close() }()

		var id2 identityResp
		if err := c2.Request(ctx, "gate.Login", &loginReq{UID: 5001}, &id2); err != nil {
			t.Fatalf("c2 Login failed: %v", err)
		}

		reason, err := c1.WaitKick(ctx)
		if err != nil {
			t.Fatalf("c1 WaitKick failed: %v", err)
		}
		if reason != "duplicate login" {
			t.Fatalf("expected kick reason 'duplicate login', got %q", reason)
		}
		if err := c1.WaitClosed(ctx); err != nil {
			t.Fatalf("expected c1 to close: %v", err)
		}

		var echo echoResp
		if err := c2.Request(ctx, "gate.Echo", &echoReq{Text: "survivor"}, &echo); err != nil {
			t.Fatalf("c2 Echo failed: %v", err)
		}
		if echo.Reply != "echo:survivor" {
			t.Fatalf("unexpected c2 echo: %+v", echo)
		}
	})

	t.Run("MaxConnectionsEnforcementAndRecovery", func(t *testing.T) {
		waitZeroConns(t, tcpHealth)
		ctx := testCtx(t, 15*time.Second)

		const maxConns = 6
		clients := make([]*client.Client, 0, maxConns)
		for i := 0; i < maxConns; i++ {
			c, err := client.DialTCP(ctx, tcpAddr)
			if err != nil {
				t.Fatalf("DialTCP #%d failed: %v", i, err)
			}
			clients = append(clients, c)
		}
		t.Cleanup(func() {
			for _, c := range clients {
				_ = c.Close()
			}
		})

		waitStats(t, tcpHealth, 5*time.Second, "connections==6", func(s cluster.StatsSnapshot) bool {
			return s.Connections == maxConns
		})

		// The 7th connection must be rejected by MaxConnections.
		dialCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		extra, err := client.DialTCP(dialCtx, tcpAddr)
		if err == nil {
			_ = extra.Close()
			t.Fatalf("expected 7th connection to be rejected when max-connections=%d", maxConns)
		}

		for _, c := range clients {
			_ = c.Close()
		}
		waitZeroConns(t, tcpHealth)
	})

	t.Run("HandshakeTimeoutOnIdleConnection", func(t *testing.T) {
		waitZeroConns(t, tcpHealth)
		ctx := testCtx(t, 6*time.Second)

		idle, err := client.DialTCP(ctx, tcpAddr, client.WithSkipHandshake())
		if err != nil {
			t.Fatalf("DialTCP idle failed: %v", err)
		}
		defer func() { _ = idle.Close() }()

		// Server handshake-timeout is 1s; idle socket must be closed well within 4s.
		waitCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		if err := idle.WaitClosed(waitCtx); err != nil {
			t.Fatalf("expected idle connection to be closed by HandshakeTimeout: %v", err)
		}
	})

	t.Run("MalformedAndOversizedPacketDisconnect", func(t *testing.T) {
		waitZeroConns(t, tcpHealth)
		ctx := testCtx(t, 10*time.Second)

		// Invalid packet type 0xFF.
		c1, err := client.DialTCP(ctx, tcpAddr)
		if err != nil {
			t.Fatalf("DialTCP c1 failed: %v", err)
		}
		defer func() { _ = c1.Close() }()
		if err := c1.SendRaw([]byte{0xFF, 0x00, 0x00, 0x01, 0x00}); err != nil {
			t.Fatalf("SendRaw invalid type failed: %v", err)
		}
		if err := c1.WaitClosed(ctx); err != nil {
			t.Fatalf("expected server to close connection on invalid packet type: %v", err)
		}

		// Oversized packet header declaring > 64KB payload (packet.Data = 0x04, len = 0x020000 = 131072).
		c2, err := client.DialTCP(ctx, tcpAddr)
		if err != nil {
			t.Fatalf("DialTCP c2 failed: %v", err)
		}
		defer func() { _ = c2.Close() }()
		if err := c2.SendRaw([]byte{0x04, 0x02, 0x00, 0x00}); err != nil {
			t.Fatalf("SendRaw oversized header failed: %v", err)
		}
		if err := c2.WaitClosed(ctx); err != nil {
			t.Fatalf("expected server to close connection on oversized packet: %v", err)
		}
	})

	t.Run("HeartbeatTimeoutEviction", func(t *testing.T) {
		waitZeroConns(t, tcpHealth)
		ctx := testCtx(t, 10*time.Second)

		silent, err := client.DialTCP(ctx, tcpAddr, client.WithHeartbeat(false))
		if err != nil {
			t.Fatalf("DialTCP silent failed: %v", err)
		}
		defer func() { _ = silent.Close() }()

		// Server heartbeat is 1s, timeout is 2*heartbeat (~2-3s).
		waitCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
		defer cancel()
		if err := silent.WaitClosed(waitCtx); err != nil {
			t.Fatalf("expected silent client to be evicted by heartbeat timeout: %v", err)
		}
	})

	t.Run("NativeTCPTLS", func(t *testing.T) {
		ctx := testCtx(t, 10*time.Second)
		c, err := client.DialTCPTLS(ctx, tlsAddr, client.WithTLSConfig(&tls.Config{
			InsecureSkipVerify: true, //nolint:gosec // self-signed ephemeral E2E test certificate
		}))
		if err != nil {
			t.Fatalf("DialTCPTLS failed: %v", err)
		}
		defer func() { _ = c.Close() }()

		var echo echoResp
		if err := c.Request(ctx, "gate.Echo", &echoReq{Text: "tls-ok"}, &echo); err != nil {
			t.Fatalf("TLS gate.Echo failed: %v", err)
		}
		if echo.Reply != "echo:tls-ok" || echo.Node != "unified-tls" {
			t.Fatalf("unexpected TLS echo: %+v", echo)
		}
	})

	t.Run("IPFilterBlocking", func(t *testing.T) {
		ctx := testCtx(t, 5*time.Second)
		c, err := client.DialTCP(ctx, ipFilterAddr)
		if err == nil {
			_ = c.Close()
			t.Fatalf("expected DialTCP to %s to be rejected by IPFilter", ipFilterAddr)
		}
		waitZeroConns(t, ipFilterHealth)
	})

	waitZeroConns(t, tcpHealth)
	waitZeroConns(t, tlsHealth)
	waitZeroConns(t, ipFilterHealth)
}

func TestUnifiedHybrid(t *testing.T) {
	hybridTCP := envOr("E2E_HYBRID_TCP", "127.0.0.1:3260")
	hybridWS := envOr("E2E_HYBRID_WS", "ws://127.0.0.1:3260/nano")
	hybridHealth := envOr("E2E_HYBRID_HEALTH", "http://127.0.0.1:18082")

	assertHealthy(t, hybridHealth)
	waitStats(t, hybridHealth, 5*time.Second, "role==unified", func(s cluster.StatsSnapshot) bool {
		return s.Role == cluster.RoleUnified
	})

	validHS := []byte(`{"sys":{"version":"1.2.0"}}`)

	t.Run("HandshakeVersionRejection501", func(t *testing.T) {
		ctx := testCtx(t, 10*time.Second)
		oldHS := []byte(`{"sys":{"version":"0.5.0"}}`)

		c, err := client.DialTCP(ctx, hybridTCP, client.WithHandshakePayload(oldHS))
		if err == nil {
			_ = c.Close()
			t.Fatalf("expected 501 handshake rejection for old client version")
		}
		var rej *client.HandshakeRejectedError
		if !errors.As(err, &rej) {
			t.Fatalf("expected HandshakeRejectedError, got %T: %v", err, err)
		}
		if rej.Result.Code != cluster.HandshakeCodeOldClient {
			t.Fatalf("expected code %d, got %+v", cluster.HandshakeCodeOldClient, rej.Result)
		}
	})

	t.Run("SimultaneousTCPAndWSOnSinglePortWithDictAndUserPayload", func(t *testing.T) {
		ctx := testCtx(t, 15*time.Second)

		tcpClient, err := client.DialTCP(ctx, hybridTCP, client.WithHandshakePayload(validHS))
		if err != nil {
			t.Fatalf("DialTCP hybrid failed: %v", err)
		}
		defer func() { _ = tcpClient.Close() }()

		wsClient, err := client.DialWS(ctx, hybridWS, client.WithHandshakePayload(validHS))
		if err != nil {
			t.Fatalf("DialWS hybrid failed: %v", err)
		}
		defer func() { _ = wsClient.Close() }()

		// Validate custom "user" handshake payload and route dictionary delivery.
		for name, c := range map[string]*client.Client{"tcp": tcpClient, "ws": wsClient} {
			hs := c.Handshake()
			if hs == nil || hs.Code != 200 {
				t.Fatalf("%s unexpected handshake: %+v", name, hs)
			}
			if hs.DictVersion == "" || len(hs.Dict) == 0 {
				t.Fatalf("%s expected dictVersion and non-empty dict, got %+v", name, hs)
			}
			var user map[string]string
			if err := json.Unmarshal(hs.User, &user); err != nil {
				t.Fatalf("%s unmarshal handshake user: %v (raw=%s)", name, err, string(hs.User))
			}
			if user["node"] != "unified-hybrid" || user["role"] != "unified" {
				t.Fatalf("%s unexpected handshake user payload: %+v", name, user)
			}
		}

		// Both transports join the same room and exchange cross-transport broadcast pushes.
		var jTCP, jWS joinResp
		if err := tcpClient.Request(ctx, "room.Join", &joinReq{Room: "hybrid-room", UID: 2001}, &jTCP); err != nil {
			t.Fatalf("tcp room.Join failed: %v", err)
		}
		if err := wsClient.Request(ctx, "room.Join", &joinReq{Room: "hybrid-room", UID: 2002}, &jWS); err != nil {
			t.Fatalf("ws room.Join failed: %v", err)
		}

		var bResp broadcastResp
		if err := wsClient.Request(ctx, "room.Broadcast", &broadcastReq{Room: "hybrid-room", Text: "cross-transport"}, &bResp); err != nil {
			t.Fatalf("ws room.Broadcast failed: %v", err)
		}
		if bResp.Count != 2 {
			t.Fatalf("expected 2 members in broadcast, got %+v", bResp)
		}

		for name, c := range map[string]*client.Client{"tcp": tcpClient, "ws": wsClient} {
			raw, err := c.WaitPush(ctx, "onRoomMsg")
			if err != nil {
				t.Fatalf("%s WaitPush onRoomMsg failed: %v", name, err)
			}
			var push broadcastPush
			if err := json.Unmarshal(raw, &push); err != nil {
				t.Fatalf("%s unmarshal push failed: %v", name, err)
			}
			if push.Text != "cross-transport" || push.From != 2002 {
				t.Fatalf("%s unexpected push: %+v", name, push)
			}
		}

		// Verify dictVersion caching on reconnect: server omits sys.dict, client reuses cached dict.
		firstHS := tcpClient.Handshake()
		cachedHS := []byte(fmt.Sprintf(`{"sys":{"version":"1.2.0","dictVersion":%q}}`, firstHS.DictVersion))
		cachedClient, err := client.DialTCP(ctx, hybridTCP,
			client.WithHandshakePayload(cachedHS),
			client.WithDict(firstHS.Dict),
		)
		if err != nil {
			t.Fatalf("DialTCP with cached dictVersion failed: %v", err)
		}
		defer func() { _ = cachedClient.Close() }()

		hs2 := cachedClient.Handshake()
		if hs2.DictVersion != firstHS.DictVersion {
			t.Fatalf("expected matching dictVersion %q, got %q", firstHS.DictVersion, hs2.DictVersion)
		}
		if len(hs2.Dict) != 0 {
			t.Fatalf("expected server to omit sys.dict on dictVersion match, got %d entries", len(hs2.Dict))
		}

		var echo echoResp
		if err := cachedClient.Request(ctx, "gate.Echo", &echoReq{Text: "dict-cached"}, &echo); err != nil {
			t.Fatalf("gate.Echo with cached dict failed: %v", err)
		}
		if echo.Reply != "echo:dict-cached" || echo.MiddlewareTag != "tagged:unified-hybrid" {
			t.Fatalf("unexpected cached-dict echo: %+v", echo)
		}
	})

	t.Run("TCPWriteCoalescingBurst", func(t *testing.T) {
		ctx := testCtx(t, 15*time.Second)

		c, err := client.DialTCP(ctx, hybridTCP, client.WithHandshakePayload(validHS))
		if err != nil {
			t.Fatalf("DialTCP failed: %v", err)
		}
		defer func() { _ = c.Close() }()

		var joined joinResp
		if err := c.Request(ctx, "room.Join", &joinReq{Room: "coalesce-room", UID: 2010}, &joined); err != nil {
			t.Fatalf("room.Join failed: %v", err)
		}

		const burst = 20
		for i := 0; i < burst; i++ {
			if err := c.Notify("room.Broadcast", &broadcastReq{
				Room: "coalesce-room",
				Text: fmt.Sprintf("msg-%02d", i),
			}); err != nil {
				t.Fatalf("Notify #%d failed: %v", i, err)
			}
		}

		seen := make(map[string]bool, burst)
		for i := 0; i < burst; i++ {
			raw, err := c.WaitPush(ctx, "onRoomMsg")
			if err != nil {
				t.Fatalf("WaitPush #%d failed: %v", i, err)
			}
			var push broadcastPush
			if err := json.Unmarshal(raw, &push); err != nil {
				t.Fatalf("unmarshal coalesced push #%d failed: %v", i, err)
			}
			seen[push.Text] = true
		}
		if len(seen) != burst {
			t.Fatalf("expected %d distinct coalesced pushes, got %d", burst, len(seen))
		}
	})

	waitStats(t, hybridHealth, 5*time.Second, "connections==0 and activeSessions==0", func(s cluster.StatsSnapshot) bool {
		return s.Connections == 0 && s.ActiveSessions == 0
	})
}
