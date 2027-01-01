package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddComponentAndNodesCompileAndPassTests(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}

	work := t.TempDir()
	projectDir := filepath.Join(work, "arena")

	var out, errBuf bytes.Buffer
	initApp := &App{Stdout: &out, Stderr: &errBuf, WorkDir: work}
	if code := initApp.Run([]string{"init", "--template", "cluster", "--module", "example.com/arena", projectDir}); code != 0 {
		t.Fatalf("init failed: code=%d err=%s", code, errBuf.String())
	}

	projApp := &App{Stdout: &out, Stderr: &errBuf, WorkDir: projectDir}

	out.Reset()
	errBuf.Reset()
	if code := projApp.Run([]string{"add", "component", "match_maker"}); code != 0 {
		t.Fatalf("add component failed: code=%d err=%s", code, errBuf.String())
	}
	if _, err := os.Stat(filepath.Join(projectDir, "internal", "service", "match_maker.go")); err != nil {
		t.Fatalf("missing generated component: %v", err)
	}

	out.Reset()
	errBuf.Reset()
	if code := projApp.Run([]string{"add", "node", "--role", "gate", "gate-2"}); code != 0 {
		t.Fatalf("add gate node failed: code=%d err=%s", code, errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := projApp.Run([]string{"add", "node", "--role", "backend", "chat"}); code != 0 {
		t.Fatalf("add backend node failed: code=%d err=%s", code, errBuf.String())
	}

	// Verify updated nano.yaml is valid and has 5 nodes with gate-2 having node_id=2.
	m, err := LoadManifest(filepath.Join(projectDir, ManifestFilename))
	if err != nil {
		t.Fatalf("LoadManifest after add node failed: %v", err)
	}
	if len(m.Nodes) != 5 {
		t.Fatalf("expected 5 nodes in nano.yaml, got %d", len(m.Nodes))
	}
	var foundGate2 bool
	for _, n := range m.Nodes {
		if n.Name == "gate-2" {
			foundGate2 = true
			if n.NodeID != 2 || n.Role != RoleGate {
				t.Fatalf("unexpected gate-2 spec: %+v", n)
			}
		}
	}
	if !foundGate2 {
		t.Fatal("gate-2 not found in nano.yaml")
	}

	// Wire local nano module replace and run vet + build + race tests on expanded project.
	goModPath := filepath.Join(projectDir, "go.mod")
	goModData, err := os.ReadFile(goModPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goModPath, []byte(string(goModData)+"\nreplace github.com/nano-ecosystem/nano => "+repoRoot+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if sumData, err := os.ReadFile(filepath.Join(repoRoot, "go.sum")); err == nil {
		_ = os.WriteFile(filepath.Join(projectDir, "go.sum"), sumData, 0o644)
	}

	for _, cmdArgs := range [][]string{
		{"mod", "tidy"},
		{"vet", "./..."},
		{"build", "./..."},
		{"test", "-race", "-count=1", "./..."},
	} {
		cmd := exec.Command("go", cmdArgs...)
		cmd.Dir = projectDir
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go %s failed: %v\n%s", strings.Join(cmdArgs, " "), err, string(output))
		}
	}
}

func TestProtoMissingDir(t *testing.T) {
	var out, errBuf bytes.Buffer
	app := &App{Stdout: &out, Stderr: &errBuf, WorkDir: t.TempDir()}
	if code := app.Run([]string{"proto", "--dir", "nonexistent"}); code == 0 {
		t.Fatal("expected nano proto with missing dir to return non-zero exit code")
	}
}
