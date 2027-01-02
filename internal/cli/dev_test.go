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
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func freeLocalAddr(t *testing.T) string {
	t.Helper()
	return freeLocalAddrs(t, 1)[0]
}

// Keep all reservations live until the topology is complete. Otherwise the
// kernel can recycle a just-released service port for another node's probe.
func freeLocalAddrs(t *testing.T, count int) []string {
	t.Helper()
	addrs := make([]string, count)
	for i := range addrs {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("allocate free port: %v", err)
		}
		defer func() { _ = ln.Close() }()
		addrs[i] = ln.Addr().String()
	}
	return addrs
}

func TestDevTopologyAddresses(t *testing.T) {
	addrs := freeLocalAddrs(t, 9)
	seen := make(map[string]bool)
	for _, addr := range addrs {
		if seen[addr] {
			t.Fatalf("duplicate topology address: %s", addr)
		}
		seen[addr] = true
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = ln.Close() }()
	}
}

func writeDevStubProgram(t *testing.T, path, marker string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	src := fmt.Sprintf(`package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func recordEvent(ev string) {
	p := os.Getenv("EVENT_LOG")
	if p == "" {
		return
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintln(f, ev)
}

func main() {
	name := os.Getenv("NANO_NODE_NAME")
	health := os.Getenv("NANO_HEALTH_ADDR")
	seed := os.Getenv("NANO_SEED_ADDR")

	mux := http.NewServeMux()
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready"))
	})
	srv := &http.Server{Addr: health, Handler: mux}
	go func() {
		_ = srv.ListenAndServe()
	}()

	recordEvent("start:" + name)
	fmt.Printf("node=%%s seed=%%s marker=%s\n", name, seed)

	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh

	recordEvent("stop:" + name)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
`, marker)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDevMultiNodeStartupReadinessAndGracefulShutdown(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping multi-process nano dev test in short mode")
	}

	dir := t.TempDir()
	eventLog := filepath.Join(dir, "events.log")
	ports := freeLocalAddrs(t, 4)
	seedSvc, seedHealth := ports[0], ports[1]
	edgeSvc, edgeHealth := ports[2], ports[3]

	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/devtest\n\ngo 1.26\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeDevStubProgram(t, filepath.Join(dir, "cmd", "seed", "main.go"), "v1")
	writeDevStubProgram(t, filepath.Join(dir, "cmd", "edge", "main.go"), "v1")

	m := &Manifest{
		Name:       "devtest",
		Module:     "example.com/devtest",
		Mode:       "cluster",
		Serializer: "json",
		Nodes: []NodeSpec{
			{
				Name:        "edge-1",
				Role:        RoleEdge,
				Cmd:         "./cmd/edge",
				DependsOn:   []string{"seed"},
				NodeID:      1,
				ServiceAddr: edgeSvc,
				HealthAddr:  edgeHealth,
				Env:         map[string]string{"EVENT_LOG": eventLog},
			},
			{
				Name:        "seed",
				Role:        RoleSeed,
				Cmd:         "./cmd/seed",
				ServiceAddr: seedSvc,
				HealthAddr:  seedHealth,
				Env:         map[string]string{"EVENT_LOG": eventLog},
			},
		},
	}
	if err := SaveManifest(filepath.Join(dir, ManifestFilename), m); err != nil {
		t.Fatalf("SaveManifest: %v", err)
	}

	var stdout, stderr syncBuffer
	app := &App{Stdout: &stdout, Stderr: &stderr, WorkDir: dir}

	ctx, cancel := context.WithCancel(context.Background())
	doneCh := make(chan int, 1)
	go func() {
		doneCh <- app.runDevContext(ctx, []string{"--no-watch", "--no-color", "--ready-timeout", "15s"})
	}()

	// Wait until nano dev reports all nodes running and edge-1 responds 200 on /readyz.
	deadline := time.Now().Add(20 * time.Second)
	ready := false
	for time.Now().Before(deadline) {
		if strings.Contains(stdout.String(), "[nano] all 2 node(s) running") {
			resp, err := http.Get("http://" + edgeHealth + "/readyz")
			if err == nil {
				_ = resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					ready = true
					break
				}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	cancel()

	exitCode := <-doneCh
	if !ready {
		t.Fatalf("edge-1 never became ready\nstdout:\n%s\nstderr:\n%s", stdout.String(), stderr.String())
	}
	if exitCode != 0 {
		t.Fatalf("expected exit 0, got %d\nstdout:\n%s\nstderr:\n%s", exitCode, stdout.String(), stderr.String())
	}

	out := stdout.String()
	for _, want := range []string{
		"[seed] node=seed seed=" + seedSvc + " marker=v1",
		"[edge-1] node=edge-1 seed=" + seedSvc + " marker=v1",
		"[nano] all 2 node(s) running",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout missing %q\nfull stdout:\n%s", want, out)
		}
	}

	rawEvents, err := os.ReadFile(eventLog)
	if err != nil {
		t.Fatalf("read event log: %v", err)
	}
	events := strings.Fields(string(rawEvents))
	wantOrder := []string{"start:seed", "start:edge-1", "stop:edge-1", "stop:seed"}
	if strings.Join(events, ",") != strings.Join(wantOrder, ",") {
		t.Fatalf("unexpected lifecycle order: got %v, want %v", events, wantOrder)
	}
}

func TestDevHotReloadRebuildsAndRestarts(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping hot-reload nano dev test in short mode")
	}

	dir := t.TempDir()
	healthAddr := freeLocalAddr(t)
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/reloadtest\n\ngo 1.26\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mainPath := filepath.Join(dir, "main.go")
	writeDevStubProgram(t, mainPath, "v1")

	m := &Manifest{
		Name:       "reloadtest",
		Module:     "example.com/reloadtest",
		Mode:       RoleUnified,
		Serializer: "json",
		Nodes: []NodeSpec{
			{
				Name:       "server",
				Role:       RoleUnified,
				Cmd:        ".",
				HealthAddr: healthAddr,
			},
		},
	}
	if err := SaveManifest(filepath.Join(dir, ManifestFilename), m); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr syncBuffer
	app := &App{Stdout: &stdout, Stderr: &stderr, WorkDir: dir}

	ctx, cancel := context.WithCancel(context.Background())
	doneCh := make(chan int, 1)
	go func() {
		doneCh <- app.runDevContext(ctx, []string{"--poll", "50ms", "--no-color", "--ready-timeout", "15s"})
	}()

	waitForText := func(substr string) bool {
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			if strings.Contains(stdout.String(), substr) {
				return true
			}
			time.Sleep(50 * time.Millisecond)
		}
		return false
	}

	if !waitForText("marker=v1") || !waitForText("watching ") {
		cancel()
		<-doneCh
		t.Fatalf("initial server startup did not complete\nstdout:\n%s\nstderr:\n%s", stdout.String(), stderr.String())
	}

	// Modify main.go to trigger debounced rebuild & restart.
	time.Sleep(100 * time.Millisecond)
	writeDevStubProgram(t, mainPath, "v2")

	reloaded := waitForText("marker=v2")
	cancel()
	exitCode := <-doneCh

	if !reloaded {
		t.Fatalf("expected hot reload to emit marker=v2\nstdout:\n%s\nstderr:\n%s", stdout.String(), stderr.String())
	}
	if exitCode != 0 {
		t.Fatalf("expected exit 0, got %d\nstderr:\n%s", exitCode, stderr.String())
	}
}

func TestDevUnknownOnlyNodeReturnsError(t *testing.T) {
	dir := t.TempDir()
	m := &Manifest{
		Name:       "onlytest",
		Module:     "example.com/onlytest",
		Mode:       RoleUnified,
		Serializer: "json",
		Nodes:      []NodeSpec{{Name: "server", Role: RoleUnified, Cmd: "."}},
	}
	if err := SaveManifest(filepath.Join(dir, ManifestFilename), m); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	app := &App{Stdout: &stdout, Stderr: &stderr, WorkDir: dir}
	if code := app.runDevContext(context.Background(), []string{"--only", "nonexistent"}); code == 0 {
		t.Fatalf("expected non-zero exit code for unknown --only node")
	}
	if !strings.Contains(stderr.String(), `unknown node "nonexistent"`) {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestDevOnlyRejectsEmptySelectionBeforeBuild(t *testing.T) {
	dir := t.TempDir()
	m := &Manifest{Name: "test", Mode: RoleUnified, Serializer: "json", Nodes: []NodeSpec{{Name: "server", Role: RoleUnified, Cmd: "."}}}
	if err := SaveManifest(filepath.Join(dir, ManifestFilename), m); err != nil {
		t.Fatal(err)
	}
	// A regression must not launch any node or invoke a real build.
	t.Setenv("PATH", dir)
	if _, err := parseOnlyFilter(", ,", m); err == nil {
		t.Fatal("accepted a selector without any names")
	}
	for _, raw := range []string{"", " ", ",", ", ,", "\t,\t"} {
		var stdout, stderr bytes.Buffer
		app := &App{Stdout: &stdout, Stderr: &stderr, WorkDir: dir}
		code := app.runDevContext(t.Context(), []string{"--only", raw, "--no-watch"})
		if code != 2 || !strings.Contains(stderr.String(), "--only requires at least one node") || stdout.Len() != 0 {
			t.Errorf("selector %q: exit %d, stdout %q, stderr %q", raw, code, stdout.String(), stderr.String())
		}
	}
}

func TestDevOnlyPreservesSelectionOrder(t *testing.T) {
	m := &Manifest{Nodes: []NodeSpec{{Name: "seed"}, {Name: "room"}, {Name: "edge"}}}
	only, err := parseOnlyFilter("edge, seed,seed,", m)
	if err != nil {
		t.Fatal(err)
	}
	runner := devRunner{onlySet: only}
	got := runner.filterNodes(m.Nodes)
	if len(got) != 2 || got[0].Name != "seed" || got[1].Name != "edge" {
		t.Fatalf("unexpected startup order: %+v", got)
	}
	runner.onlySet, err = parseOnlyFilter("", m)
	if err != nil || len(runner.filterNodes(m.Nodes)) != 3 {
		t.Fatalf("omitted selector must run the full topology: %v", err)
	}
}
