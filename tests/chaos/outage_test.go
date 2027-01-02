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

//go:build chaos && (linux || darwin)

package chaos

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/internal/devcert"
	"github.com/nano-ecosystem/nano/tests/e2e/client"
)

type player struct {
	conn     *client.Client
	sid, uid int64
	room     string
}

func join(t *testing.T, edge *process, uid int64) player {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	conn, err := client.DialTCP(ctx, edge.client)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	var login, joined struct {
		SID, UID int64
		Node     string
	}
	if err := conn.Request(ctx, "gate.Login", map[string]int64{"uid": uid}, &login); err != nil {
		t.Fatal(err)
	}
	if err := conn.Request(ctx, "room.Join", map[string]string{"room": "outage"}, &joined); err != nil {
		t.Fatal(err)
	}
	if login.Node != edge.label || joined.Node == "" || login.SID == 0 || joined.SID != login.SID || joined.UID != uid {
		t.Fatalf("login=%+v joined=%+v", login, joined)
	}
	return player{conn, login.SID, uid, joined.Node}
}

// probe exercises both the RPC path and a group push over the existing
// connection. Each phase uses a distinct token to expose delayed replies.
func (p player) probe(t *testing.T, phase string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	token := fmt.Sprintf("%s:%d", phase, p.uid)
	req := map[string]string{"text": token, "room": "outage"}
	var got struct {
		SID, UID    int64
		Node, Reply string
	}
	if err := p.conn.Request(ctx, "gate.CallRoom", req, &got); err != nil {
		t.Fatalf("%s: %v", token, err)
	}
	if got.SID != p.sid || got.UID != p.uid || got.Node != p.room || got.Reply != "computed:"+token {
		t.Fatalf("%s: wrong response %+v", token, got)
	}
	var response struct{ Count int }
	if err := p.conn.Request(ctx, "room.Broadcast", req, &response); err != nil {
		t.Fatal(err)
	}
	raw, err := p.conn.WaitPush(ctx, "onRoomMsg")
	if err != nil {
		t.Fatal(err)
	}
	var push struct {
		Text, Node string
		From       int64
	}
	if err := json.Unmarshal(raw, &push); err != nil {
		t.Fatal(err)
	}
	if response.Count != 1 || push.Text != token || push.From != p.uid || push.Node != p.room {
		t.Fatalf("%s: count=%d push=%+v", token, response.Count, push)
	}
}

// TestSeedOutage is the single-Seed control, not a leader election test.
// It intentionally keeps the Seed dead across multiple heartbeat intervals.
func TestSeedOutage(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "node")
	args := []string{"build", "-race", "-o", bin}
	if os.Getenv("NANO_CHAOS_COVERDIR") != "" {
		args = append(args, "-cover", "-covermode=atomic", "-coverpkg=github.com/nano-ecosystem/nano/...")
	}
	build := exec.CommandContext(t.Context(), "go", append(args, "../e2e/app")...)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build fixture: %v\n%s", err, out)
	}
	t.Run("plaintext", func(t *testing.T) { exerciseSeedOutage(t, bin, nil) })
	hosts := map[string]string{"seed": "127.0.0.1", "room-1": "127.0.0.1", "room-2": "127.0.0.1", "edge-1": "127.0.0.1", "edge-2": "127.0.0.1", "late-chat": "127.0.0.1"}
	files, err := devcert.Prepare(t.TempDir(), hosts, false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	t.Run("mtls", func(t *testing.T) { exerciseSeedOutage(t, bin, files) })
}

func exerciseSeedOutage(t *testing.T, bin string, files map[string]devcert.Files) {
	hub := newNode(t, "seed", "seed", 0)
	hub.tls = files[hub.label]
	seed := hub.start(t, bin, "")
	var peers []*process
	for i, role := range []string{"room", "room", "edge", "edge"} {
		node := newNode(t, role, fmt.Sprintf("%s-%d", role, i%2+1), i+1)
		node.tls = files[node.label]
		peers = append(peers, node.start(t, bin, hub.service))
	}
	full := func(s cluster.StatsSnapshot) bool { return s.ClusterMembers == 5 }
	seed.wait(t, "four registered peers", full)
	for _, edge := range peers[2:] {
		edge.wait(t, "room route", func(s cluster.StatsSnapshot) bool { return slices.Contains(s.RemoteServices, "room") })
	}
	a, b := join(t, peers[2], 1000), join(t, peers[3], 1001)
	if a.sid == b.sid || a.room == b.room {
		t.Fatal("expected distinct sessions and both shards")
	}
	a.probe(t, "before")
	b.probe(t, "before")
	seed.kill(t)
	start := time.Now()
	for i := 0; time.Since(start) < 2500*time.Millisecond; i++ {
		a.probe(t, fmt.Sprintf("offline-%d", i))
		b.probe(t, fmt.Sprintf("offline-%d", i))
		time.Sleep(150 * time.Millisecond)
	}
	t.Logf("both existing sessions remained usable with Seed down for %s", time.Since(start))
	restart := time.Now()
	seed = hub.start(t, bin, "")
	seed.wait(t, "heartbeat re-registration", full)
	t.Logf("four peers re-registered in %s", time.Since(restart))
	a.probe(t, "recovered")
	b.probe(t, "recovered")
	for _, p := range []player{a, b} {
		if err := p.conn.Close(); err != nil {
			t.Fatal(err)
		}
	}
	drained := func(s cluster.StatsSnapshot) bool {
		return s.Connections == 0 && s.ActiveSessions == 0 && s.SchedulerQueueDepth == 0
	}
	for _, p := range peers {
		p.wait(t, "post-disconnect drain", drained)
	}
	// Re-registration alone is insufficient: a replacement Seed must also
	// introduce new services to existing peers.
	late := newNode(t, "chat", "late-chat", 5)
	late.tls = files[late.label]
	chat := late.start(t, bin, hub.service)
	seed.wait(t, "late member admission", func(s cluster.StatsSnapshot) bool { return s.ClusterMembers == 6 })
	for _, edge := range peers[2:] {
		edge.wait(t, "new chat route", func(s cluster.StatsSnapshot) bool { return slices.Contains(s.RemoteServices, "chat") })
	}
	fresh := join(t, peers[2], 1002)
	fresh.probe(t, "fresh")
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	var result struct {
		SID, UID int64
		Reply    string
	}
	if err := fresh.conn.Request(ctx, "chat.CallRoom", map[string]string{"text": "late-join"}, &result); err != nil {
		t.Fatal(err)
	}
	if result.SID != fresh.sid || result.UID != fresh.uid || result.Reply != "computed:late-join" {
		t.Fatalf("call through the late member returned %+v", result)
	}
	peers = append(peers, chat)
	if err := fresh.conn.Close(); err != nil {
		t.Fatal(err)
	}
	for _, p := range peers {
		p.wait(t, "final drain", drained)
	}
}
