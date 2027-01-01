package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIVersionHelpAndUnknownCommand(t *testing.T) {
	var out, errBuf bytes.Buffer
	app := &App{Stdout: &out, Stderr: &errBuf, WorkDir: t.TempDir()}

	if code := app.Run([]string{"version"}); code != 0 {
		t.Fatalf("version exit = %d, want 0", code)
	}
	if !strings.Contains(out.String(), "nano v") {
		t.Fatalf("unexpected version output: %q", out.String())
	}

	out.Reset()
	if code := app.Run([]string{"version", "--json"}); code != 0 {
		t.Fatalf("version --json exit = %d, want 0", code)
	}
	var vi versionInfo
	if err := json.Unmarshal(out.Bytes(), &vi); err != nil {
		t.Fatalf("invalid version json: %v (%s)", err, out.String())
	}
	if vi.Version == "" || vi.GoVersion == "" {
		t.Fatalf("incomplete version info: %+v", vi)
	}

	out.Reset()
	errBuf.Reset()
	if code := app.Run([]string{"not-a-command"}); code != 2 {
		t.Fatalf("unknown command exit = %d, want 2", code)
	}
	if !strings.Contains(errBuf.String(), "unknown command") {
		t.Fatalf("expected unknown command stderr, got %q", errBuf.String())
	}

	// Verify Cobra built-in shell completion works.
	out.Reset()
	errBuf.Reset()
	if code := app.Run([]string{"completion", "bash"}); code != 0 {
		t.Fatalf("completion bash exit = %d, want 0 (stderr=%q)", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "__start_nano") {
		t.Fatalf("expected bash completion script output")
	}
}

func TestCobraFlagsAfterPositionalArgs(t *testing.T) {
	dir := t.TempDir()
	proj := filepath.Join(dir, "mygame")

	var out, errBuf bytes.Buffer
	app := &App{Stdout: &out, Stderr: &errBuf, WorkDir: dir}
	// Cobra/pflag supports flags placed after positional arguments and short flags.
	if code := app.Run([]string{"init", proj, "-t", "cluster", "-m", "example.com/mygame"}); code != 0 {
		t.Fatalf("init with trailing/short flags failed: code=%d stderr=%s", code, errBuf.String())
	}

	projApp := &App{Stdout: &out, Stderr: &errBuf, WorkDir: proj}
	out.Reset()
	errBuf.Reset()
	if code := projApp.Run([]string{"add", "node", "edge-2", "-r", "edge"}); code != 0 {
		t.Fatalf("add node with trailing/short flags failed: code=%d stderr=%s", code, errBuf.String())
	}
	m, err := LoadManifest(filepath.Join(proj, ManifestFilename))
	if err != nil {
		t.Fatalf("LoadManifest failed: %v", err)
	}
	if len(m.Nodes) != 4 {
		t.Fatalf("expected 4 nodes after add node, got %d", len(m.Nodes))
	}
}

func TestCLIDoctor(t *testing.T) {
	dir := t.TempDir()
	manifest := `
name: sample
module: example.com/sample
mode: unified
serializer: json
nodes:
  - name: app
    role: unified
    cmd: .
    client_addr: 127.0.0.1:3250
`
	if err := os.WriteFile(filepath.Join(dir, ManifestFilename), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	app := &App{Stdout: &out, Stderr: &errBuf, WorkDir: dir}
	if code := app.Run([]string{"doctor", "--json"}); code != 0 {
		t.Fatalf("doctor --json exit = %d, want 0; out=%s err=%s", code, out.String(), errBuf.String())
	}
	var report DoctorReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("invalid doctor JSON: %v", err)
	}
	if !report.OK {
		t.Fatalf("expected doctor OK=true, got %+v", report)
	}
}

func TestParseGoMajorMinor(t *testing.T) {
	maj, minV, ok := parseGoMajorMinor("go version go1.26.3 darwin/arm64")
	if !ok || maj != 1 || minV != 26 {
		t.Fatalf("parseGoMajorMinor = (%d, %d, %v), want (1, 26, true)", maj, minV, ok)
	}
}
