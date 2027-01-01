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
	"net/http"
	"os/exec"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/tests/e2e/client"
)

func runDockerCompose(t *testing.T, composeFile string, args ...string) {
	t.Helper()
	cmdArgs := append([]string{"compose", "-f", composeFile}, args...)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", cmdArgs...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("docker %v failed: %v\noutput:\n%s", cmdArgs, err, string(out))
	}
}

func waitReady(t *testing.T, baseURL string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		code, _, err := httpStatus(baseURL + "/readyz")
		if err == nil && code == http.StatusOK {
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s/readyz == 200 (%v)", baseURL, timeout)
}

func TestClusterChaos(t *testing.T) {
	composeFile := envOr("E2E_CHAOS_COMPOSE", "docker/compose.cluster-chaos.yml")
	gate1TCP := envOr("E2E_CHAOS_GATE1_TCP", "127.0.0.1:24591")
	gate2TCP := envOr("E2E_CHAOS_GATE2_TCP", "127.0.0.1:24592")
	masterHealth := envOr("E2E_CHAOS_MASTER_HEALTH", "http://127.0.0.1:18080")
	gate1Health := envOr("E2E_CHAOS_GATE1_HEALTH", "http://127.0.0.1:18081")
	gate2Health := envOr("E2E_CHAOS_GATE2_HEALTH", "http://127.0.0.1:18082")
	room1Health := envOr("E2E_CHAOS_ROOM1_HEALTH", "http://127.0.0.1:18083")
	room2Health := envOr("E2E_CHAOS_ROOM2_HEALTH", "http://127.0.0.1:18084")

	for _, url := range []string{masterHealth, gate1Health, gate2Health, room1Health, room2Health} {
		assertHealthy(t, url)
	}

	waitStats(t, masterHealth, 15*time.Second, "master clusterMembers==5", func(s cluster.StatsSnapshot) bool {
		return s.ClusterMembers == 5
	})
	gate1Baseline := waitStats(t, gate1Health, 15*time.Second, "gate-1 discovers room", func(s cluster.StatsSnapshot) bool {
		return hasService(s.RemoteServices, "room") && s.ClusterMembers >= 4
	})

	roomHealthByNode := map[string]string{
		"room-1": room1Health,
		"room-2": room2Health,
	}

	var victim, survivor string

	t.Run("BackendKillFailoverAndRouterInvalidation", func(t *testing.T) {
		ctx := testCtx(t, 30*time.Second)
		c, err := client.DialTCP(ctx, gate1TCP)
		if err != nil {
			t.Fatalf("DialTCP gate-1 failed: %v", err)
		}
		defer func() { _ = c.Close() }()

		var id identityResp
		if err := c.Request(ctx, "gate.Login", &loginReq{UID: 4001}, &id); err != nil {
			t.Fatalf("gate.Login failed: %v", err)
		}

		var before computeResp
		if err := c.Request(ctx, "room.Compute", &echoReq{Text: "before-kill"}, &before); err != nil {
			t.Fatalf("room.Compute before-kill failed: %v", err)
		}
		victim = before.Node
		if victim == "room-1" {
			survivor = "room-2"
		} else {
			survivor = "room-1"
		}

		// Confirm sticky session routing stays pinned to victim before fault injection.
		var sticky computeResp
		if err := c.Request(ctx, "room.Compute", &echoReq{Text: "sticky"}, &sticky); err != nil {
			t.Fatalf("room.Compute sticky failed: %v", err)
		}
		if sticky.Node != victim {
			t.Fatalf("expected sticky route to %s, got %s", victim, sticky.Node)
		}

		// Hard kill the pinned backend container (SIGKILL, no graceful Unregister).
		runDockerCompose(t, composeFile, "kill", victim)

		// Master heartbeat timeout is 4 * 1s; wait for eviction and DelMember broadcast to gate-1.
		waitStats(t, masterHealth, 15*time.Second, "master evicts killed backend (clusterMembers==4)", func(s cluster.StatsSnapshot) bool {
			return s.ClusterMembers == 4
		})
		waitStats(t, gate1Health, 15*time.Second, "gate-1 removes killed backend", func(s cluster.StatsSnapshot) bool {
			return s.ClusterMembers == gate1Baseline.ClusterMembers-1
		})

		// The exact same client session must transparently reroute to the surviving backend.
		var after computeResp
		if err := c.Request(ctx, "room.Compute", &echoReq{Text: "after-failover"}, &after); err != nil {
			t.Fatalf("room.Compute after failover failed: %v", err)
		}
		if after.Node != survivor || after.Reply != "computed:after-failover" {
			t.Fatalf("expected transparent failover to %s, got %+v", survivor, after)
		}
	})

	t.Run("BackendRestartAndRejoin", func(t *testing.T) {
		if victim == "" {
			t.Fatal("victim backend not determined by previous subtest")
		}
		runDockerCompose(t, composeFile, "start", victim)
		waitReady(t, roomHealthByNode[victim], 20*time.Second)

		waitStats(t, masterHealth, 15*time.Second, "master clusterMembers recovers to 5", func(s cluster.StatsSnapshot) bool {
			return s.ClusterMembers == 5
		})
		waitStats(t, gate1Health, 15*time.Second, "gate-1 regains rejoined backend", func(s cluster.StatsSnapshot) bool {
			return s.ClusterMembers == gate1Baseline.ClusterMembers
		})

		// Open fresh sessions until one routes to the restarted backend.
		ctx := testCtx(t, 20*time.Second)
		hitVictim := false
		for i := 0; i < 24; i++ {
			c, err := client.DialTCP(ctx, gate1TCP)
			if err != nil {
				t.Fatalf("DialTCP #%d failed: %v", i, err)
			}
			var comp computeResp
			err = c.Request(ctx, "room.Compute", &echoReq{Text: "rejoin-probe"}, &comp)
			_ = c.Close()
			if err != nil {
				t.Fatalf("room.Compute rejoin probe #%d failed: %v", i, err)
			}
			if comp.Node == victim {
				hitVictim = true
				break
			}
		}
		if !hitVictim {
			t.Fatalf("expected restarted backend %s to receive routed traffic within 24 sessions", victim)
		}
	})

	t.Run("MasterRestartSelfHealingWithoutDroppingClients", func(t *testing.T) {
		ctx := testCtx(t, 30*time.Second)
		c, err := client.DialTCP(ctx, gate1TCP)
		if err != nil {
			t.Fatalf("DialTCP gate-1 failed: %v", err)
		}
		defer func() { _ = c.Close() }()

		var id identityResp
		if err := c.Request(ctx, "gate.Login", &loginReq{UID: 4002}, &id); err != nil {
			t.Fatalf("gate.Login failed: %v", err)
		}
		var before computeResp
		if err := c.Request(ctx, "room.Compute", &echoReq{Text: "before-master-restart"}, &before); err != nil {
			t.Fatalf("room.Compute before master restart failed: %v", err)
		}

		// Restart master container; all existing peers must re-register via heartbeats.
		runDockerCompose(t, composeFile, "restart", "master")
		waitReady(t, masterHealth, 20*time.Second)

		waitStats(t, masterHealth, 15*time.Second, "master heals clusterMembers==5 via heartbeats", func(s cluster.StatsSnapshot) bool {
			return s.ClusterMembers == 5
		})

		// Existing client session on gate-1 must stay alive and keep serving RPCs.
		var after computeResp
		if err := c.Request(ctx, "room.Compute", &echoReq{Text: "after-master-restart"}, &after); err != nil {
			t.Fatalf("room.Compute after master restart failed: %v", err)
		}
		if after.Reply != "computed:after-master-restart" || after.SID != id.SID {
			t.Fatalf("unexpected response after master restart: %+v", after)
		}
	})

	t.Run("GateGracefulShutdownAndScopedCleanup", func(t *testing.T) {
		ctx := testCtx(t, 30*time.Second)
		t.Cleanup(func() {
			runDockerCompose(t, composeFile, "start", "gate-2")
			waitReady(t, gate2Health, 20*time.Second)
		})

		c1, err := client.DialTCP(ctx, gate1TCP)
		if err != nil {
			t.Fatalf("DialTCP gate-1 failed: %v", err)
		}
		defer func() { _ = c1.Close() }()

		c2, err := client.DialTCP(ctx, gate2TCP)
		if err != nil {
			t.Fatalf("DialTCP gate-2 failed: %v", err)
		}
		defer func() { _ = c2.Close() }()

		var j1, j2 joinResp
		if err := c1.Request(ctx, "room.Join", &joinReq{Room: "g1-room", UID: 4010}, &j1); err != nil {
			t.Fatalf("c1 room.Join failed: %v", err)
		}
		if err := c2.Request(ctx, "room.Join", &joinReq{Room: "g2-room", UID: 4020}, &j2); err != nil {
			t.Fatalf("c2 room.Join failed: %v", err)
		}

		// Send SIGTERM via docker compose stop -t 5 gate-2.
		runDockerCompose(t, composeFile, "stop", "-t", "5", "gate-2")

		// Client on gate-2 must be cleanly closed and Master must unregister gate-2 immediately.
		if err := c2.WaitClosed(ctx); err != nil {
			t.Fatalf("expected c2 on stopped gate-2 to close: %v", err)
		}
		waitStats(t, masterHealth, 10*time.Second, "master unregisters stopped gate-2 (clusterMembers==4)", func(s cluster.StatsSnapshot) bool {
			return s.ClusterMembers == 4
		})

		// Surviving client on gate-1 must remain completely unaffected.
		var comp computeResp
		if err := c1.Request(ctx, "room.Compute", &echoReq{Text: "gate1-alive"}, &comp); err != nil {
			t.Fatalf("c1 on gate-1 failed after gate-2 stop: %v", err)
		}
		if comp.Reply != "computed:gate1-alive" {
			t.Fatalf("unexpected c1 compute reply: %+v", comp)
		}

		// Close c1 and verify all surviving nodes return to zero active sessions.
		_ = c1.Close()
		waitStats(t, gate1Health, 10*time.Second, "gate-1 zero leaks", func(s cluster.StatsSnapshot) bool {
			return s.Connections == 0 && s.ActiveSessions == 0
		})
		for _, rURL := range []string{room1Health, room2Health} {
			waitStats(t, rURL, 10*time.Second, "room zero active sessions after gate-2 drain", func(s cluster.StatsSnapshot) bool {
				return s.ActiveSessions == 0
			})
		}
	})
}
