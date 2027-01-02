package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCommandFailures(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("NO_COLOR", "1")
	var output bytes.Buffer
	app := App{WorkDir: dir, Stdout: &output, Stderr: &output}
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"doctor"}, 1, "[FAIL]"},
		{[]string{"dev", "--poll=0s"}, 2, "poll must be positive"},
		{[]string{"dev", "--ready-timeout=-1s"}, 2, "ready-timeout must be positive"},
		{[]string{"dev"}, 1, "nano.yaml not found"},
		{[]string{"add", "node", "bad node", "--role", "seed"}, 2, "invalid node name"},
		{[]string{"add", "node", "node", "--role", "unknown"}, 2, "invalid role"},
		{[]string{"add", "node", "node", "--role", "domain"}, 1, "nano.yaml not found"},
		{[]string{"add", "component", "___"}, 2, "invalid component name"},
		{[]string{"template", "export", "unknown", "dir"}, 2, "unknown template"},
		{[]string{"stats", "--timeout=0s"}, 2, "timeout must be positive"},
		{[]string{"stats", "--watch=-1s"}, 2, "watch must be"},
		{[]string{"stats", " "}, 1, "no valid health addresses"},
		{[]string{"stats"}, 1, "nano.yaml not found"},
		{[]string{"proto"}, 1, "protoc not found"},
	} {
		output.Reset()
		if code := app.RunContext(t.Context(), tc.args); code != tc.code || !strings.Contains(output.String(), tc.want) {
			t.Errorf("%q: exit %d, want %d containing %q: %s", tc.args, code, tc.code, tc.want, output.String())
		}
	}
}

func TestManifestRejectsMalformedInput(t *testing.T) {
	for _, invalid := range []string{
		"nodes: invalid", "unknown: field", "  name: invalid", "nodes:\n  name: x",
		"nodes:\n  - bad", "nodes:\n  - env:\n      bad", "nodes:\n  - node_id: -1",
		"nodes:\n  - env: bad", "nodes:\n  - name: x\n    unknown: key",
		"nodes:\n  - depends_on: seed", "nodes:\n  - args: --debug",
	} {
		if _, err := ParseManifest([]byte(invalid)); err == nil || !strings.Contains(err.Error(), "line ") {
			t.Errorf("missing location for %q: %v", invalid, err)
		}
	}
	dir := t.TempDir()
	p := filepath.Join(dir, ManifestFilename)
	if _, err := LoadManifest(p); err == nil {
		t.Fatal("loaded missing manifest")
	}
	for _, bad := range []string{"name: bad\nmode: other", "name: bad\nserializer: other", "name: bad", "nodes: invalid", "name: bad\nnodes:\n  - name: a\n    role: fake", "name: bad\nnodes:\n  - name: a\n    role: edge", "name: bad\nnodes:\n  - role: seed", "name: bad\nnodes:\n  - name: a\n    role: seed\n    cmd: s\n  - name: a"} {
		if err := os.WriteFile(p, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadManifest(p); err == nil || !strings.Contains(err.Error(), p) {
			t.Errorf("expected path in validation error for %q: %v", bad, err)
		}
	}
	if err := SaveManifest(p, &Manifest{}); err == nil {
		t.Fatal("overwrote file with invalid manifest")
	}
}

func TestDependencyAndArgumentParsing(t *testing.T) {
	data := []byte("name: demo\nmode: cluster\nnodes:\n  - name: room\n    role: domain\n    cmd: ./room\n    depends_on: [seed]\n    args:\n      - '--role=room#1' # comment\n  - name: seed\n    role: seed\n    cmd: ./seed\n    args: []")
	m, err := ParseManifest(data)
	if err != nil {
		t.Fatal(err)
	}
	if err = m.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := m.Nodes[0].Args; len(got) != 1 || got[0] != "--role=room#1" {
		t.Fatalf("quoted arguments: %v", got)
	}
	if _, err := parseOnlyFilter("seed,unknown", m); err == nil {
		t.Fatal("accepted a partial selection with an unknown node")
	}
	only, err := parseOnlyFilter(",seed,seed,room", m)
	if err != nil || len(only) != 2 {
		t.Fatalf("node filter: %v, %v", only, err)
	}
	p := filepath.Join(t.TempDir(), ManifestFilename)
	if err := SaveManifest(p, m); err != nil {
		t.Fatal(err)
	}
	app := App{WorkDir: filepath.Dir(p)}
	if _, err := app.resolveStatsTargets(nil); err == nil || !strings.Contains(err.Error(), "health_addr") {
		t.Fatalf("no health endpoint: %v", err)
	}
}

func TestExternalCommandContracts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell stub")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	var out bytes.Buffer
	app := App{WorkDir: dir, Stdout: &out, Stderr: &out}
	file := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	run := func(code int, want string, args ...string) {
		t.Helper()
		out.Reset()
		if got := app.RunContext(t.Context(), args); got != code || !strings.Contains(out.String(), want) {
			t.Fatalf("%v: got exit %d: %s, expected %d and %q", args, got, out.String(), code, want)
		}
	}
	const echo = "#!/bin/sh\nprintf '%s\\n' \"$@\"\n"
	file("protoc", echo)
	run(1, "protoc-gen-go not found", "proto")
	file("protoc-gen-go", echo)
	run(1, "protoc-gen-go-grpc not found", "proto", "--grpc")
	file("protoc-gen-go-grpc", echo)
	run(1, "failed to scan", "proto")
	if err := os.Mkdir(filepath.Join(dir, "proto"), 0700); err != nil {
		t.Fatal(err)
	}
	run(1, "no .proto files", "proto")
	file("proto/b.proto", "")
	file("proto/a.proto", "")
	file("proto/ignore.md", "")
	run(0, "--go-grpc_opt=paths=source_relative", "proto", "--grpc", "--out", "generated")
	if !strings.Contains(out.String(), filepath.Join(dir, "proto/a.proto")+"\n"+filepath.Join(dir, "proto/b.proto")) || strings.Contains(out.String(), "ignore.md") {
		t.Fatalf("unexpected input files: %s", out.String())
	}
	run(0, "Compiled 2", "proto")
	if strings.Contains(out.String(), "--go-grpc") {
		t.Fatal("unexpected gRPC plugin")
	}
	file("protoc", "#!/bin/sh\nexit 4\n")
	run(1, "protoc failed", "proto")
	file(ManifestFilename, "name: example")
	run(1, "no docker-compose", "dev", "--docker")
	file("compose.yaml", "services: {}")
	run(1, "docker executable not found", "dev", "--docker")
	file("docker", echo)
	run(0, "compose\n-f\n"+filepath.Join(dir, "compose.yaml")+"\nup\n--build", "dev", "--docker")
	file("docker", "#!/bin/sh\nexit 1\n")
	run(1, "exit status 1", "dev", "--docker")
}

func TestStatsPartialFailures(t *testing.T) {
	for _, tc := range []struct {
		path   string
		code   int
		status string
	}{
		{"/healthz", 500, "unhealthy(500)"}, {"/readyz", 503, "not_ready"}, {"/stats", 500, "error"}, {"/stats", 200, "error"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == tc.path {
					w.WriteHeader(tc.code)
					_, _ = w.Write([]byte("unavailable"))
					return
				}
				_, _ = w.Write([]byte("{}"))
			}))
			defer srv.Close()
			report := probeNodeStats(t.Context(), srv.Client(), statsTarget{Addr: srv.URL})
			if report.Status != tc.status {
				t.Fatalf("unexpected health: %+v", report)
			}
		})
	}
}
