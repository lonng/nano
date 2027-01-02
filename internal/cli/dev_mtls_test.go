//go:build linux || darwin

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/tests/e2e/client"
)

func TestDevMTLSScaffold(t *testing.T) {
	work := t.TempDir()
	project := filepath.Join(work, "demo")
	var stdout, stderr syncBuffer
	app := &App{WorkDir: work, Stdout: &stdout, Stderr: &stderr}
	if code := app.Run([]string{"init", "--template", "cluster", "--module", "example.com/demo", "demo"}); code != 0 {
		t.Fatal(stderr.String())
	}
	app.WorkDir = project
	if code := app.Run([]string{"add", "node", "--role", "domain", "match"}); code != 0 {
		t.Fatal(stderr.String())
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"mod", "edit", "-replace", "github.com/nano-ecosystem/nano=" + root}, {"mod", "tidy"}} {
		cmd := exec.CommandContext(t.Context(), "go", args...)
		cmd.Dir = project
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, b)
		}
	}
	path := filepath.Join(project, ManifestFilename)
	m, err := LoadManifest(path)
	if err != nil {
		t.Fatal(err)
	}
	ports := freeLocalAddrs(t, 2*len(m.Nodes)+1)
	edge := ports[0]
	for i := range m.Nodes {
		n := &m.Nodes[i]
		n.ServiceAddr, n.HealthAddr = ports[2*i+1], ports[2*i+2]
		if n.Role == RoleEdge {
			n.ClientAddr = edge
		}
	}
	if err := SaveManifest(path, m); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	done := make(chan int, 1)
	go func() { done <- app.runDevContext(ctx, []string{"--no-watch", "--mtls", "--no-color"}) }()
	defer func() {
		cancel()
		select {
		case code := <-done:
			if code != 0 {
				t.Errorf("exit %d: %s", code, stderr.String())
			}
		case <-time.After(15 * time.Second):
			t.Error("dev did not stop")
		}
		if strings.Contains(stdout.String()+stderr.String(), "PRIVATE KEY") {
			t.Error("key logged")
		}
	}()
	for !strings.Contains(stdout.String(), "all 4 node(s) running") {
		select {
		case <-ctx.Done():
			t.Fatalf("not ready: %s %s", stderr.String(), stdout.String())
		case code := <-done:
			done <- code
			t.Fatalf("early exit: %s %s", stderr.String(), stdout.String())
		case <-time.After(100 * time.Millisecond):
		}
	}
	conn, err := client.DialTCP(ctx, edge)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	var join struct {
		UID    int64
		Result string
	}
	if err := conn.Request(ctx, "room.join", map[string]any{"uid": 410, "room": "demo"}, &join); err != nil || join.Result != "ok" || join.UID != 410 {
		t.Fatalf("join %+v: %v", join, err)
	}
	if err := conn.Notify("room.say", map[string]string{"content": "secured"}); err != nil {
		t.Fatal(err)
	}
	data, err := conn.WaitPush(ctx, "onSay")
	var msg struct {
		UID     int64
		Content string
	}
	if err != nil || json.Unmarshal(data, &msg) != nil || msg.Content != "secured" || msg.UID != 410 {
		t.Fatalf("push %+v: %v", msg, err)
	}
	for _, file := range []string{".gitignore", ".dockerignore"} {
		data, err := os.ReadFile(filepath.Join(project, file))
		if err != nil || !bytes.Contains(data, []byte(".nano/")) {
			t.Fatalf("missing exclusion: %s", file)
		}
	}
}

func TestDevMTLSRejectsUnsafeTopology(t *testing.T) {
	for _, args := range [][]string{{"--mtls-reset"}, {"--mtls", "--docker"}, {"--mtls", "--only", "edge"}} {
		var stderr bytes.Buffer
		app := &App{WorkDir: t.TempDir(), Stdout: io.Discard, Stderr: &stderr}
		if code := app.runDevContext(t.Context(), args); code == 0 || !strings.Contains(stderr.String(), "--mtls") || strings.Contains(stderr.String(), "unknown flag") {
			t.Fatalf("%v: %s", args, stderr.String())
		}
	}
	for _, tc := range []string{"legacy", "external", "args", "override", "missing-health", "missing-ignore", "negated-ignore", "unified", "bin-link", "no-seed"} {
		t.Run(tc, func(t *testing.T) {
			project := filepath.Join(t.TempDir(), "demo")
			app := &App{WorkDir: filepath.Dir(project), Stdout: io.Discard, Stderr: io.Discard}
			if code := app.Run([]string{"init", "--template", "cluster", "demo"}); code != 0 {
				t.Fatal(code)
			}
			m, err := LoadManifest(filepath.Join(project, ManifestFilename))
			if err != nil {
				t.Fatal(err)
			}
			switch tc {
			case "legacy":
				err = os.WriteFile(filepath.Join(project, "cmd", "room", "main.go"), []byte("package main"), 0644)
			case "external":
				m.Nodes[0].ServiceAddr = "0.0.0.0:1234"
			case "args":
				m.Nodes[1].Args = []string{"-service=:5555"}
			case "override":
				m.Nodes[1].Env = map[string]string{"NANO_SEED_ADDR": "external:1"}
			case "missing-health":
				m.Nodes[2].HealthAddr = ""
			case "missing-ignore":
				err = os.Remove(filepath.Join(project, ".dockerignore"))
			case "negated-ignore":
				err = os.WriteFile(filepath.Join(project, ".dockerignore"), []byte(".nano/\n!.nano/mtls\n"), 0644)
			case "unified":
				m.Mode = RoleUnified
			case "no-seed":
				m.Nodes = m.Nodes[1:]
			case "bin-link":
				if err = os.Mkdir(filepath.Join(project, ".nano"), 0700); err == nil {
					err = os.Symlink(t.TempDir(), filepath.Join(project, ".nano", "bin"))
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			runner := &devRunner{projectDir: project, opts: devOptions{mtls: true}}
			if err := runner.prepareMTLS(m); err == nil {
				t.Fatal("invalid setup accepted")
			}
		})
	}
}

func TestMTLSHealthRequiresActualRuntime(t *testing.T) {
	for _, tc := range []string{"legacy", "wrong", "redirect", "malformed", "not-ready"} {
		t.Run(tc, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch tc {
				case "legacy":
					_, _ = w.Write([]byte(`{"ready":true}`))
				case "wrong":
					_, _ = w.Write([]byte(`{"ready":true,"clusterMTLS":true,"serviceAddr":"other","label":"seed"}`))
				case "redirect":
					http.Redirect(w, r, "/readyz", http.StatusTemporaryRedirect)
				case "malformed":
					_, _ = w.Write([]byte("not-json"))
				case "not-ready":
					w.WriteHeader(http.StatusServiceUnavailable)
				}
			}))
			defer srv.Close()
			if err := checkMTLS(t.Context(), NodeSpec{HealthAddr: srv.Listener.Addr().String(), Name: "seed", ServiceAddr: "127.0.0.1:12345"}); err == nil {
				t.Fatal("unexpected secure readiness")
			}
		})
	}
}
