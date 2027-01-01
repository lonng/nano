package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTemplateListAndExport(t *testing.T) {
	dir := t.TempDir()
	var out, errBuf bytes.Buffer
	app := &App{Stdout: &out, Stderr: &errBuf, WorkDir: dir}

	if code := app.Run([]string{"template", "list", "--json"}); code != 0 {
		t.Fatalf("template list exit = %d, err=%s", code, errBuf.String())
	}
	var list []BuiltinTemplate
	if err := json.Unmarshal(out.Bytes(), &list); err != nil {
		t.Fatalf("invalid template list JSON: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("expected 3 built-in templates, got %d", len(list))
	}

	out.Reset()
	errBuf.Reset()
	exported := filepath.Join(dir, "custom-standalone")
	if code := app.Run([]string{"template", "export", "standalone", exported}); code != 0 {
		t.Fatalf("template export exit = %d, err=%s", code, errBuf.String())
	}
	if _, err := os.Stat(filepath.Join(exported, "main.go.tmpl")); err != nil {
		t.Fatalf("expected exported main.go.tmpl: %v", err)
	}

	// Re-init using the exported custom template directory.
	out.Reset()
	errBuf.Reset()
	customApp := filepath.Join(dir, "from-custom")
	if code := app.Run([]string{"init", "--template-dir", exported, "--module", "example.com/from-custom", customApp}); code != 0 {
		t.Fatalf("init --template-dir exit = %d, err=%s", code, errBuf.String())
	}
	if _, err := os.Stat(filepath.Join(customApp, "AGENTS.md")); err != nil {
		t.Fatalf("expected AGENTS.md in custom scaffolded app: %v", err)
	}
}

func TestInitAllTemplatesCompileAndPassTests(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}

	for _, tmpl := range []string{"standalone", "cluster", "ws-chat"} {
		t.Run(tmpl, func(t *testing.T) {
			work := t.TempDir()
			projectDir := filepath.Join(work, "demo-"+tmpl)

			var out, errBuf bytes.Buffer
			app := &App{Stdout: &out, Stderr: &errBuf, WorkDir: work}
			code := app.Run([]string{
				"init",
				"--template", tmpl,
				"--module", "example.com/demo-" + tmpl,
				projectDir,
			})
			if code != 0 {
				t.Fatalf("nano init (%s) exit = %d\nstdout=%s\nstderr=%s", tmpl, code, out.String(), errBuf.String())
			}

			// Verify nano.yaml parses cleanly.
			m, err := LoadManifest(filepath.Join(projectDir, ManifestFilename))
			if err != nil {
				t.Fatalf("LoadManifest(%s): %v", tmpl, err)
			}
			if len(m.Nodes) == 0 {
				t.Fatalf("expected at least 1 node in %s nano.yaml", tmpl)
			}

			// Verify AGENTS.md exists.
			if _, err := os.Stat(filepath.Join(projectDir, "AGENTS.md")); err != nil {
				t.Fatalf("missing AGENTS.md in %s: %v", tmpl, err)
			}

			// Point generated go.mod to the local repo checkout and run go vet + go test.
			goModPath := filepath.Join(projectDir, "go.mod")
			goModData, err := os.ReadFile(goModPath)
			if err != nil {
				t.Fatal(err)
			}
			patched := string(goModData) + "\nreplace github.com/nano-ecosystem/nano => " + repoRoot + "\n"
			if err := os.WriteFile(goModPath, []byte(patched), 0o644); err != nil {
				t.Fatal(err)
			}

			// Copy repo go.sum so offline/fast resolution works cleanly.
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
					t.Fatalf("go %s failed in %s: %v\n%s", strings.Join(cmdArgs, " "), tmpl, err, string(output))
				}
			}
		})
	}
}

func TestInitRejectsNonEmptyDirAndSupportsNoAI(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "occupied")
	if err := os.MkdirAll(existing, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(existing, "keep.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	app := &App{Stdout: &out, Stderr: &errBuf, WorkDir: dir}
	if code := app.Run([]string{"init", existing}); code == 0 {
		t.Fatal("expected init into non-empty directory without --force to fail")
	}

	out.Reset()
	errBuf.Reset()
	if code := app.Run([]string{"init", "--force", "--no-ai", existing}); code != 0 {
		t.Fatalf("expected init --force --no-ai to succeed, got %d (%s)", code, errBuf.String())
	}
	if _, err := os.Stat(filepath.Join(existing, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatal("expected AGENTS.md to be omitted when --no-ai is passed")
	}
}
