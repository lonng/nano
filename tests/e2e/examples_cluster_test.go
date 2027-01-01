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
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/tests/e2e/client"
)

func TestExamplesClusterSmoke(t *testing.T) {
	edgeTCP := envOr("E2E_EXAMPLE_EDGE_TCP", "127.0.0.1:24590")
	edgeWS := envOr("E2E_EXAMPLE_EDGE_WS", "ws://127.0.0.1:24590/nano")
	webURL := envOr("E2E_EXAMPLE_WEB_URL", "http://127.0.0.1:12345/web/")
	seedHealth := envOr("E2E_EXAMPLE_SEED_HEALTH", "http://127.0.0.1:18080")
	edgeHealth := envOr("E2E_EXAMPLE_EDGE_HEALTH", "http://127.0.0.1:18081")
	chatHealth := envOr("E2E_EXAMPLE_CHAT_HEALTH", "http://127.0.0.1:18082")

	assertHealthy(t, seedHealth)
	assertHealthy(t, edgeHealth)
	assertHealthy(t, chatHealth)

	code, _, err := httpStatus(webURL)
	if err != nil || code != http.StatusOK {
		t.Fatalf("GET %s: code=%d err=%v", webURL, code, err)
	}

	waitStats(t, seedHealth, 15*time.Second, "seed role and clusterMembers>=3", func(s cluster.StatsSnapshot) bool {
		return s.Role == cluster.RoleSeed && s.ClusterMembers >= 3
	})
	waitStats(t, edgeHealth, 15*time.Second, "edge discovers TopicService and RoomService", func(s cluster.StatsSnapshot) bool {
		return s.Role == cluster.RoleEdge && hasService(s.RemoteServices, "TopicService") && hasService(s.RemoteServices, "RoomService")
	})

	ctx := testCtx(t, 20*time.Second)

	// Connect Alice over WebSocket and Bob over raw TCP on the hybrid edge node.
	alice, err := client.DialWS(ctx, edgeWS)
	if err != nil {
		t.Fatalf("DialWS alice failed: %v", err)
	}
	defer func() { _ = alice.Close() }()

	var loginResp struct {
		Code int `json:"code"`
	}
	if err := alice.Request(ctx, "BindService.Login", map[string]string{"nickname": "alice"}, &loginResp); err != nil {
		t.Fatalf("alice Login failed: %v", err)
	}
	if _, err := alice.WaitPush(ctx, "onMembers"); err != nil {
		t.Fatalf("alice WaitPush onMembers failed: %v", err)
	}
	waitStats(t, chatHealth, 5*time.Second, "alice session registered on chat", func(s cluster.StatsSnapshot) bool {
		return s.ActiveSessions >= 1
	})

	bob, err := client.DialTCP(ctx, edgeTCP)
	if err != nil {
		t.Fatalf("DialTCP bob failed: %v", err)
	}
	defer func() { _ = bob.Close() }()

	if err := bob.Request(ctx, "BindService.Login", map[string]string{"nickname": "bob"}, &loginResp); err != nil {
		t.Fatalf("bob Login failed: %v", err)
	}

	rawMembers, err := bob.WaitPush(ctx, "onMembers")
	if err != nil {
		t.Fatalf("bob WaitPush onMembers failed: %v", err)
	}
	var membersPush struct {
		Members string `json:"members"`
	}
	if err := json.Unmarshal(rawMembers, &membersPush); err != nil {
		t.Fatalf("unmarshal bob onMembers failed: %v", err)
	}
	if !strings.Contains(membersPush.Members, "alice") {
		t.Fatalf("expected bob onMembers to include alice, got %+v", membersPush)
	}

	rawNewUser, err := alice.WaitPush(ctx, "onNewUser")
	if err != nil {
		t.Fatalf("alice WaitPush onNewUser failed: %v", err)
	}
	var newUserPush struct {
		Content string `json:"content"`
	}
	if err := json.Unmarshal(rawNewUser, &newUserPush); err != nil {
		t.Fatalf("unmarshal onNewUser failed: %v", err)
	}
	if !strings.Contains(newUserPush.Content, "bob") {
		t.Fatalf("expected onNewUser to mention bob, got %+v", newUserPush)
	}

	// Alice sends a chat message; both Alice and Bob receive onMessage, and Alice receives onBalance.
	if err := alice.Notify("RoomService.SyncMessage", map[string]string{
		"name":    "alice",
		"content": "hello cluster example",
	}); err != nil {
		t.Fatalf("alice SyncMessage failed: %v", err)
	}

	for name, c := range map[string]*client.Client{"alice": alice, "bob": bob} {
		rawMsg, err := c.WaitPush(ctx, "onMessage")
		if err != nil {
			t.Fatalf("%s WaitPush onMessage failed: %v", name, err)
		}
		var msg struct {
			Name    string `json:"name"`
			Content string `json:"content"`
		}
		if err := json.Unmarshal(rawMsg, &msg); err != nil {
			t.Fatalf("%s unmarshal onMessage failed: %v", name, err)
		}
		if msg.Name != "alice" || msg.Content != "hello cluster example" {
			t.Fatalf("%s unexpected onMessage: %+v", name, msg)
		}
	}

	rawBal, err := alice.WaitPush(ctx, "onBalance")
	if err != nil {
		t.Fatalf("alice WaitPush onBalance failed: %v", err)
	}
	var bal struct {
		CurrentBalance int64 `json:"currentBalance"`
	}
	if err := json.Unmarshal(rawBal, &bal); err != nil {
		t.Fatalf("unmarshal onBalance failed: %v", err)
	}
	if bal.CurrentBalance != 999 {
		t.Fatalf("expected alice balance 999, got %+v", bal)
	}

	_ = alice.Close()
	_ = bob.Close()

	waitStats(t, edgeHealth, 10*time.Second, "example edge zero leaks", func(s cluster.StatsSnapshot) bool {
		return s.Connections == 0 && s.ActiveSessions == 0
	})
	waitStats(t, chatHealth, 10*time.Second, "example chat zero active sessions", func(s cluster.StatsSnapshot) bool {
		return s.ActiveSessions == 0
	})
}
