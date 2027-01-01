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

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newMockHealthServer(t *testing.T, ready bool, snap nodeStatsSnapshot) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		if !ready {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"not_ready"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ready"}`))
	})
	mux.HandleFunc("/stats", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(snap)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestStatsFromManifestTableAndJSON(t *testing.T) {
	seedSrv := newMockHealthServer(t, true, nodeStatsSnapshot{
		ServiceAddr:    "127.0.0.1:34560",
		Label:          "seed",
		Role:           RoleSeed,
		Ready:          true,
		ClusterMembers: 2,
	})
	edgeSrv := newMockHealthServer(t, true, nodeStatsSnapshot{
		ServiceAddr:         "127.0.0.1:34561",
		Label:               "edge-1",
		Role:                RoleEdge,
		Ready:               true,
		Connections:         12,
		ActiveSessions:      10,
		SchedulerQueueDepth: 3,
		ClusterMembers:      2,
		LocalServices:       []string{"edge", "auth"},
	})

	dir := t.TempDir()
	m := &Manifest{
		Name:       "statstest",
		Module:     "example.com/statstest",
		Mode:       "cluster",
		Serializer: "json",
		Nodes: []NodeSpec{
			{
				Name:        "seed",
				Role:        RoleSeed,
				Cmd:         "./cmd/seed",
				ServiceAddr: "127.0.0.1:34560",
				HealthAddr:  strings.TrimPrefix(seedSrv.URL, "http://"),
			},
			{
				Name:        "edge-1",
				Role:        RoleEdge,
				Cmd:         "./cmd/edge",
				DependsOn:   []string{"seed"},
				NodeID:      1,
				ServiceAddr: "127.0.0.1:34561",
				HealthAddr:  strings.TrimPrefix(edgeSrv.URL, "http://"),
			},
		},
	}
	if err := SaveManifest(filepath.Join(dir, ManifestFilename), m); err != nil {
		t.Fatal(err)
	}

	// Table output mode
	var stdout, stderr bytes.Buffer
	app := &App{Stdout: &stdout, Stderr: &stderr, WorkDir: dir}
	if code := app.Run([]string{"stats"}); code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"NODE", "ROLE", "seed", "edge-1", "edge", "ready", "12", "10", "edge,auth"} {
		if !strings.Contains(out, want) {
			t.Errorf("table output missing %q:\n%s", want, out)
		}
	}

	// JSON output mode
	stdout.Reset()
	stderr.Reset()
	if code := app.Run([]string{"stats", "--json"}); code != 0 {
		t.Fatalf("expected exit 0 for --json, got %d; stderr=%s", code, stderr.String())
	}
	var report StatsReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("invalid JSON report: %v\nraw:\n%s", err, stdout.String())
	}
	if len(report.Nodes) != 2 {
		t.Fatalf("expected 2 nodes, got %d", len(report.Nodes))
	}
	if report.Nodes[1].Connections != 12 || report.Nodes[1].ActiveSessions != 10 || report.Nodes[1].SchedulerQueueDepth != 3 || report.Nodes[1].Role != RoleEdge {
		t.Fatalf("unexpected edge-1 metrics: %+v", report.Nodes[1])
	}
}

func TestStatsNotReadyAndUnreachableExitNonZero(t *testing.T) {
	notReadySrv := newMockHealthServer(t, false, nodeStatsSnapshot{
		Label: "warming-room",
		Ready: false,
	})
	deadAddr := freeLocalAddr(t)

	var stdout, stderr bytes.Buffer
	app := &App{Stdout: &stdout, Stderr: &stderr, WorkDir: t.TempDir()}
	code := app.Run([]string{"stats", "--timeout", "500ms", notReadySrv.URL, deadAddr})
	if code != 1 {
		t.Fatalf("expected exit 1 when nodes are not_ready/unreachable, got %d", code)
	}
	out := stdout.String()
	if !strings.Contains(out, "warming-room") || !strings.Contains(out, "not_ready") || !strings.Contains(out, "unreachable") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestStatsWatchNDJSONStopsOnCancel(t *testing.T) {
	srv := newMockHealthServer(t, true, nodeStatsSnapshot{
		Label:          "unified",
		Role:           RoleUnified,
		Ready:          true,
		ActiveSessions: 5,
	})

	var stdout, stderr syncBuffer
	app := &App{Stdout: &stdout, Stderr: &stderr, WorkDir: t.TempDir()}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	go func() {
		done <- app.runStatsContext(ctx, []string{"--watch", "40ms", "--json", srv.URL})
	}()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
		if len(lines) >= 2 && lines[0] != "" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	if code := <-done; code != 0 {
		t.Fatalf("expected watch exit 0 on cancel, got %d; stderr=%s", code, stderr.String())
	}

	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected >= 2 NDJSON snapshots in watch mode, got %d:\n%s", len(lines), stdout.String())
	}
	var snap StatsReport
	if err := json.Unmarshal([]byte(lines[0]), &snap); err != nil {
		t.Fatalf("invalid NDJSON line: %v", err)
	}
	if len(snap.Nodes) != 1 || snap.Nodes[0].ActiveSessions != 5 || snap.Nodes[0].Role != RoleUnified {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
}
