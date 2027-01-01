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
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/tests/e2e/client"
)

func TestClusterMinimal(t *testing.T) {
	gateTCP := envOr("E2E_GATE_TCP", "127.0.0.1:24590")
	gateWS := envOr("E2E_GATE_WS", "ws://127.0.0.1:24590/nano")
	masterHealth := envOr("E2E_MASTER_HEALTH", "http://127.0.0.1:18080")
	gateHealth := envOr("E2E_GATE_HEALTH", "http://127.0.0.1:18081")
	roomHealth := envOr("E2E_ROOM_HEALTH", "http://127.0.0.1:18082")

	assertHealthy(t, masterHealth)
	assertHealthy(t, gateHealth)
	assertHealthy(t, roomHealth)

	waitStats(t, masterHealth, 15*time.Second, "master clusterMembers>=3", func(s cluster.StatsSnapshot) bool {
		return s.ClusterMembers >= 3
	})
	waitStats(t, gateHealth, 15*time.Second, "gate discovers remote room service", func(s cluster.StatsSnapshot) bool {
		return hasService(s.RemoteServices, "room")
	})

	t.Run("SessionSyncAndAuthenticMirroring", func(t *testing.T) {
		ctx := testCtx(t, 15*time.Second)
		c, err := client.DialTCP(ctx, gateTCP)
		if err != nil {
			t.Fatalf("DialTCP gate failed: %v", err)
		}
		defer func() { _ = c.Close() }()

		// room.Join binds UID, sets tag, calls s.Sync() back to gate, and returns mirrored SID/UID/RemoteAddr.
		var joined joinResp
		if err := c.Request(ctx, "room.Join", &joinReq{
			Room: "alpha",
			UID:  3001,
			Tag:  "synced-from-room",
		}, &joined); err != nil {
			t.Fatalf("room.Join failed: %v", err)
		}
		if joined.Node != "room-1" || joined.SID == 0 || joined.UID != 3001 {
			t.Fatalf("unexpected room.Join response: %+v", joined)
		}
		if joined.RemoteAddr == "" || strings.HasPrefix(joined.RemoteAddr, "0.0.0.0") {
			t.Fatalf("expected authentic client RemoteAddr on backend, got %q", joined.RemoteAddr)
		}

		// Gate must now reflect the synced UID and KV tag and share the exact same SID & RemoteAddr.
		var who identityResp
		if err := c.Request(ctx, "gate.WhoAmI", &echoReq{}, &who); err != nil {
			t.Fatalf("gate.WhoAmI failed: %v", err)
		}
		if who.Node != "gate-1" || who.SID != joined.SID || who.UID != 3001 || who.Tag != "synced-from-room" {
			t.Fatalf("gate session did not mirror synced state: gate=%+v room=%+v", who, joined)
		}
		if who.RemoteAddr != joined.RemoteAddr {
			t.Fatalf("expected backend RemoteAddr %q to match gate RemoteAddr %q", joined.RemoteAddr, who.RemoteAddr)
		}

		// Synchronous Session.Call from gate -> room with typed response.
		var computed computeResp
		if err := c.Request(ctx, "gate.CallRoom", &echoReq{Text: "ping"}, &computed); err != nil {
			t.Fatalf("gate.CallRoom failed: %v", err)
		}
		if computed.Reply != "computed:ping" || computed.Node != "room-1" || computed.SID != who.SID || computed.UID != 3001 {
			t.Fatalf("unexpected gate.CallRoom response: %+v", computed)
		}

		// Remote error propagation via Session.Call.
		var callErr errorResp
		if err := c.Request(ctx, "gate.CallRoomFail", &echoReq{}, &callErr); err != nil {
			t.Fatalf("gate.CallRoomFail failed: %v", err)
		}
		if !strings.Contains(callErr.Error, "room business failure") {
			t.Fatalf("expected remote error propagation, got %+v", callErr)
		}

		// Session.RPC error surfacing on nonexistent remote service.
		var rpcErr errorResp
		if err := c.Request(ctx, "gate.RPCSurfaceErr", &echoReq{}, &rpcErr); err != nil {
			t.Fatalf("gate.RPCSurfaceErr failed: %v", err)
		}
		if rpcErr.Error == "" {
			t.Fatalf("expected Session.RPC to surface routing error")
		}
	})

	t.Run("BackendToGateKickOverWebSocket", func(t *testing.T) {
		ctx := testCtx(t, 15*time.Second)
		c, err := client.DialWS(ctx, gateWS)
		if err != nil {
			t.Fatalf("DialWS gate failed: %v", err)
		}
		defer func() { _ = c.Close() }()

		var joined joinResp
		if err := c.Request(ctx, "room.Join", &joinReq{Room: "kick-room", UID: 3002}, &joined); err != nil {
			t.Fatalf("room.Join failed: %v", err)
		}

		if err := c.Notify("room.KickFromBackend", &kickReq{Reason: "kicked-by-backend"}); err != nil {
			t.Fatalf("room.KickFromBackend failed: %v", err)
		}
		reason, err := c.WaitKick(ctx)
		if err != nil {
			t.Fatalf("WaitKick failed: %v", err)
		}
		if reason != "kicked-by-backend" {
			t.Fatalf("expected kick reason 'kicked-by-backend', got %q", reason)
		}
		if err := c.WaitClosed(ctx); err != nil {
			t.Fatalf("expected WS connection to close after backend kick: %v", err)
		}
	})

	waitStats(t, gateHealth, 10*time.Second, "gate zero leaks", func(s cluster.StatsSnapshot) bool {
		return s.Connections == 0 && s.ActiveSessions == 0
	})
	waitStats(t, roomHealth, 10*time.Second, "room zero active sessions", func(s cluster.StatsSnapshot) bool {
		return s.ActiveSessions == 0
	})
}

func TestClusterSharded(t *testing.T) {
	gate1TCP := envOr("E2E_GATE1_TCP", "127.0.0.1:24591")
	gate2TCP := envOr("E2E_GATE2_TCP", "127.0.0.1:24592")
	gate2WS := envOr("E2E_GATE2_WS", "ws://127.0.0.1:24592/nano")
	masterHealth := envOr("E2E_MASTER_HEALTH", "http://127.0.0.1:18080")
	gate1Health := envOr("E2E_GATE1_HEALTH", "http://127.0.0.1:18081")
	gate2Health := envOr("E2E_GATE2_HEALTH", "http://127.0.0.1:18082")
	room1Health := envOr("E2E_ROOM1_HEALTH", "http://127.0.0.1:18083")
	room2Health := envOr("E2E_ROOM2_HEALTH", "http://127.0.0.1:18084")
	chatHealth := envOr("E2E_CHAT_HEALTH", "http://127.0.0.1:18085")

	for _, url := range []string{masterHealth, gate1Health, gate2Health, room1Health, room2Health, chatHealth} {
		assertHealthy(t, url)
	}

	waitStats(t, masterHealth, 15*time.Second, "master clusterMembers>=6", func(s cluster.StatsSnapshot) bool {
		return s.ClusterMembers >= 6
	})
	for _, gURL := range []string{gate1Health, gate2Health} {
		waitStats(t, gURL, 15*time.Second, "gate discovers room and chat", func(s cluster.StatsSnapshot) bool {
			return hasService(s.RemoteServices, "room") && hasService(s.RemoteServices, "chat")
		})
	}
	waitStats(t, chatHealth, 15*time.Second, "chat discovers room", func(s cluster.StatsSnapshot) bool {
		return hasService(s.RemoteServices, "room")
	})

	t.Run("MultiGateUniqueSnowflakeSessionIDs", func(t *testing.T) {
		ctx := testCtx(t, 15*time.Second)
		const perGate = 5
		seen := make(map[int64]string, perGate*2)
		var clients []*client.Client
		t.Cleanup(func() {
			for _, c := range clients {
				_ = c.Close()
			}
		})

		for _, target := range []struct {
			name string
			addr string
		}{
			{"gate-1", gate1TCP},
			{"gate-2", gate2TCP},
		} {
			for i := 0; i < perGate; i++ {
				c, err := client.DialTCP(ctx, target.addr)
				if err != nil {
					t.Fatalf("DialTCP %s #%d failed: %v", target.name, i, err)
				}
				clients = append(clients, c)

				var who identityResp
				if err := c.Request(ctx, "gate.WhoAmI", &echoReq{}, &who); err != nil {
					t.Fatalf("%s WhoAmI #%d failed: %v", target.name, i, err)
				}
				if who.SID == 0 {
					t.Fatalf("expected non-zero Snowflake SID on %s", target.name)
				}
				if prev, dup := seen[who.SID]; dup {
					t.Fatalf("duplicate Snowflake SID %d across %s and %s", who.SID, prev, target.name)
				}
				seen[who.SID] = target.name
			}
		}
	})

	t.Run("DeterministicCustomSharding", func(t *testing.T) {
		ctx := testCtx(t, 15*time.Second)

		dialAndCompute := func(addr string, uid int64) computeResp {
			c, err := client.DialTCP(ctx, addr)
			if err != nil {
				t.Fatalf("DialTCP %s failed: %v", addr, err)
			}
			defer func() { _ = c.Close() }()

			var id identityResp
			if err := c.Request(ctx, "gate.Login", &loginReq{UID: uid}, &id); err != nil {
				t.Fatalf("gate.Login uid=%d failed: %v", uid, err)
			}
			var comp computeResp
			if err := c.Request(ctx, "room.Compute", &echoReq{Text: "shard"}, &comp); err != nil {
				t.Fatalf("room.Compute uid=%d failed: %v", uid, err)
			}
			return comp
		}

		even1 := dialAndCompute(gate1TCP, 100)
		odd1 := dialAndCompute(gate2TCP, 101)
		even2 := dialAndCompute(gate2TCP, 102)

		if even1.Node == odd1.Node {
			t.Fatalf("expected even UID (100 -> %s) and odd UID (101 -> %s) to shard to different room nodes", even1.Node, odd1.Node)
		}
		if even1.Node != even2.Node {
			t.Fatalf("expected deterministic sharding across gates: uid 100 -> %s vs uid 102 -> %s", even1.Node, even2.Node)
		}
	})

	t.Run("CrossGateBroadcastViaBatchPush", func(t *testing.T) {
		ctx := testCtx(t, 15*time.Second)

		// Both UIDs are even so custom sharding routes both clients to the same room shard from two distinct gates.
		c1, err := client.DialTCP(ctx, gate1TCP)
		if err != nil {
			t.Fatalf("DialTCP gate-1 failed: %v", err)
		}
		defer func() { _ = c1.Close() }()

		c2, err := client.DialWS(ctx, gate2WS)
		if err != nil {
			t.Fatalf("DialWS gate-2 failed: %v", err)
		}
		defer func() { _ = c2.Close() }()

		var id1, id2 identityResp
		if err := c1.Request(ctx, "gate.Login", &loginReq{UID: 200}, &id1); err != nil {
			t.Fatalf("c1 Login failed: %v", err)
		}
		if err := c2.Request(ctx, "gate.Login", &loginReq{UID: 202}, &id2); err != nil {
			t.Fatalf("c2 Login failed: %v", err)
		}

		var j1, j2 joinResp
		if err := c1.Request(ctx, "room.Join", &joinReq{Room: "cross-gate", UID: 200}, &j1); err != nil {
			t.Fatalf("c1 room.Join failed: %v", err)
		}
		if err := c2.Request(ctx, "room.Join", &joinReq{Room: "cross-gate", UID: 202}, &j2); err != nil {
			t.Fatalf("c2 room.Join failed: %v", err)
		}
		if j1.Node != j2.Node {
			t.Fatalf("expected both even UIDs to land on same room shard, got %s vs %s", j1.Node, j2.Node)
		}

		var bResp broadcastResp
		if err := c1.Request(ctx, "room.Broadcast", &broadcastReq{
			Room: "cross-gate",
			Text: "hello-across-gates",
		}, &bResp); err != nil {
			t.Fatalf("room.Broadcast failed: %v", err)
		}
		if bResp.Count != 2 {
			t.Fatalf("expected 2 members in broadcast, got %+v", bResp)
		}

		for name, c := range map[string]*client.Client{"gate-1-tcp": c1, "gate-2-ws": c2} {
			raw, err := c.WaitPush(ctx, "onRoomMsg")
			if err != nil {
				t.Fatalf("%s WaitPush failed: %v", name, err)
			}
			var push broadcastPush
			if err := json.Unmarshal(raw, &push); err != nil {
				t.Fatalf("%s unmarshal push failed: %v", name, err)
			}
			if push.Text != "hello-across-gates" || push.From != 200 || push.Node != j1.Node {
				t.Fatalf("%s unexpected broadcast push: %+v", name, push)
			}
		}
	})

	t.Run("BackendToBackendSessionCall", func(t *testing.T) {
		ctx := testCtx(t, 15*time.Second)
		c, err := client.DialTCP(ctx, gate1TCP)
		if err != nil {
			t.Fatalf("DialTCP gate-1 failed: %v", err)
		}
		defer func() { _ = c.Close() }()

		var id identityResp
		if err := c.Request(ctx, "gate.Login", &loginReq{UID: 204}, &id); err != nil {
			t.Fatalf("gate.Login failed: %v", err)
		}

		var chatInfo identityResp
		if err := c.Request(ctx, "chat.Info", &echoReq{}, &chatInfo); err != nil {
			t.Fatalf("chat.Info failed: %v", err)
		}
		if chatInfo.Node != "chat-1" || chatInfo.UID != 204 || chatInfo.SID != id.SID {
			t.Fatalf("unexpected chat.Info response: %+v (gate=%+v)", chatInfo, id)
		}

		var comp computeResp
		if err := c.Request(ctx, "chat.CallRoom", &echoReq{Text: "via-chat"}, &comp); err != nil {
			t.Fatalf("chat.CallRoom failed: %v", err)
		}
		if comp.Reply != "computed:via-chat" || comp.UID != 204 || comp.SID != id.SID {
			t.Fatalf("unexpected chat.CallRoom response: %+v", comp)
		}
	})

	t.Run("KeyedQueuePerUIDSerialization", func(t *testing.T) {
		ctx := testCtx(t, 20*time.Second)
		c, err := client.DialTCP(ctx, gate1TCP)
		if err != nil {
			t.Fatalf("DialTCP gate-1 failed: %v", err)
		}
		defer func() { _ = c.Close() }()

		var id identityResp
		if err := c.Request(ctx, "gate.Login", &loginReq{UID: 300}, &id); err != nil {
			t.Fatalf("gate.Login failed: %v", err)
		}

		const n = 12
		var (
			wg   sync.WaitGroup
			mu   sync.Mutex
			seqs = make(map[int64]bool, n)
			errs []error
		)
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				var resp serialIncResp
				err := c.Request(ctx, "room.SerialInc", &serialIncReq{
					Key:     "player-300",
					DelayMs: 5,
				}, &resp)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					errs = append(errs, err)
					return
				}
				seqs[resp.Seq] = true
			}()
		}
		wg.Wait()

		if len(errs) > 0 {
			t.Fatalf("SerialInc errors: %v", errs)
		}
		if len(seqs) != n {
			t.Fatalf("expected %d unique sequences, got %d (%v)", n, len(seqs), seqs)
		}
		for i := int64(1); i <= n; i++ {
			if !seqs[i] {
				t.Fatalf("missing sequence number %d in %v", i, seqs)
			}
		}
	})

	for _, url := range []string{gate1Health, gate2Health} {
		waitStats(t, url, 10*time.Second, "gate zero leaks", func(s cluster.StatsSnapshot) bool {
			return s.Connections == 0 && s.ActiveSessions == 0
		})
	}
	for _, url := range []string{room1Health, room2Health, chatHealth} {
		waitStats(t, url, 10*time.Second, "backend zero active sessions", func(s cluster.StatsSnapshot) bool {
			return s.ActiveSessions == 0
		})
	}
}
