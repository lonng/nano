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
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/nano-ecosystem/nano"
)

//go:embed all:templates
var embeddedTemplates embed.FS

// TemplateData provides template variables when scaffolding a Nano project.
type TemplateData struct {
	ProjectName string
	Module      string
	NanoVersion string
	Serializer  string
	IsJSON      bool
}

// BuiltinTemplate describes an embedded project scaffold template.
type BuiltinTemplate struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Mode        string `json:"mode"`
}

var builtinTemplates = []BuiltinTemplate{
	{
		Name:        "standalone",
		Description: "Production-ready single-node Hybrid TCP+WebSocket server with middleware, health probes, and mock unit tests",
		Mode:        RoleStandalone,
	},
	{
		Name:        "cluster",
		Description: "Multi-node distributed cluster (Coordinator + Gate + Room backend) with nano.yaml, Session.Sync, and Docker Compose",
		Mode:        "cluster",
	},
	{
		Name:        "ws-chat",
		Description: "Minimal WebSocket chat server with a built-in browser debug client",
		Mode:        RoleStandalone,
	},
}

func isBuiltinTemplate(name string) bool {
	for _, t := range builtinTemplates {
		if t.Name == name {
			return true
		}
	}
	return false
}

func (a *App) runInit(args []string) int {
	fsFlags := flag.NewFlagSet("init", flag.ContinueOnError)
	fsFlags.SetOutput(a.Stderr)
	tmplName := fsFlags.String("template", "standalone", "project template (standalone, cluster, ws-chat)")
	modulePath := fsFlags.String("module", "", "Go module path (default: project directory name)")
	serializer := fsFlags.String("serializer", "json", "payload serializer (json or protobuf)")
	noAI := fsFlags.Bool("no-ai", false, "skip generating project AGENTS.md")
	templateDir := fsFlags.String("template-dir", "", "scaffold from a custom local template directory")
	force := fsFlags.Bool("force", false, "allow initializing into a non-empty directory")
	fsFlags.Usage = func() {
		_, _ = fmt.Fprint(a.Stderr, `Usage:
  nano init [flags] <project-dir>

Flags:
`)
		fsFlags.PrintDefaults()
	}

	if err := fsFlags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	if fsFlags.NArg() != 1 {
		_, _ = fmt.Fprintln(a.Stderr, "nano init: expected exactly one <project-dir> argument")
		fsFlags.Usage()
		return 2
	}

	targetArg := fsFlags.Arg(0)
	targetDir := targetArg
	if !filepath.IsAbs(targetDir) {
		targetDir = filepath.Join(a.WorkDir, targetDir)
	}
	projectName := sanitizeProjectName(filepath.Base(targetDir))
	if projectName == "" || projectName == "." || projectName == "/" {
		_, _ = fmt.Fprintf(a.Stderr, "nano init: invalid project directory %q\n", targetArg)
		return 2
	}

	ser := strings.ToLower(strings.TrimSpace(*serializer))
	if ser != "json" && ser != "protobuf" {
		_, _ = fmt.Fprintf(a.Stderr, "nano init: invalid serializer %q (want json or protobuf)\n", *serializer)
		return 2
	}

	mod := strings.TrimSpace(*modulePath)
	if mod == "" {
		mod = projectName
	}

	if err := ensureTargetDir(targetDir, *force); err != nil {
		_, _ = fmt.Fprintf(a.Stderr, "nano init: %v\n", err)
		return 1
	}

	data := TemplateData{
		ProjectName: projectName,
		Module:      mod,
		NanoVersion: "v" + nano.VERSION,
		Serializer:  ser,
		IsJSON:      ser == "json",
	}

	var (
		srcFS   fs.FS
		srcRoot string
		label   string
	)
	if *templateDir != "" {
		customPath := *templateDir
		if !filepath.IsAbs(customPath) {
			customPath = filepath.Join(a.WorkDir, customPath)
		}
		info, err := os.Stat(customPath)
		if err != nil || !info.IsDir() {
			_, _ = fmt.Fprintf(a.Stderr, "nano init: custom template directory %q not found\n", *templateDir)
			return 1
		}
		srcFS = os.DirFS(customPath)
		srcRoot = "."
		label = customPath
	} else {
		if !isBuiltinTemplate(*tmplName) {
			_, _ = fmt.Fprintf(a.Stderr, "nano init: unknown template %q (run `nano template list`)\n", *tmplName)
			return 2
		}
		srcFS = embeddedTemplates
		srcRoot = path.Join("templates", *tmplName)
		label = *tmplName
	}

	written, err := renderTemplateTree(srcFS, srcRoot, targetDir, data)
	if err != nil {
		_, _ = fmt.Fprintf(a.Stderr, "nano init: failed to render template: %v\n", err)
		return 1
	}

	if !*noAI {
		agentsPath := filepath.Join(targetDir, "AGENTS.md")
		if _, statErr := os.Stat(agentsPath); errors.Is(statErr, os.ErrNotExist) {
			raw, readErr := embeddedTemplates.ReadFile("templates/shared/AGENTS.md.tmpl")
			if readErr != nil {
				_, _ = fmt.Fprintf(a.Stderr, "nano init: failed to read shared AGENTS.md template: %v\n", readErr)
				return 1
			}
			rendered, renderErr := renderTemplateBytes("AGENTS.md.tmpl", raw, data)
			if renderErr != nil {
				_, _ = fmt.Fprintf(a.Stderr, "nano init: failed to render AGENTS.md: %v\n", renderErr)
				return 1
			}
			if writeErr := os.WriteFile(agentsPath, rendered, 0o644); writeErr != nil {
				_, _ = fmt.Fprintf(a.Stderr, "nano init: failed to write AGENTS.md: %v\n", writeErr)
				return 1
			}
			written = append(written, "AGENTS.md")
		}
	}

	// Validate generated nano.yaml if present.
	manifestPath := filepath.Join(targetDir, ManifestFilename)
	if _, statErr := os.Stat(manifestPath); statErr == nil {
		if _, loadErr := LoadManifest(manifestPath); loadErr != nil {
			_, _ = fmt.Fprintf(a.Stderr, "nano init: generated nano.yaml failed validation: %v\n", loadErr)
			return 1
		}
	}

	_, _ = fmt.Fprintf(a.Stdout, "Initialized Nano project %q (template=%s, module=%s, %d files)\n\n",
		projectName, label, mod, len(written))
	_, _ = fmt.Fprintf(a.Stdout, "Next steps:\n")
	_, _ = fmt.Fprintf(a.Stdout, "  cd %s\n", targetArg)
	_, _ = fmt.Fprintf(a.Stdout, "  go mod tidy\n")
	_, _ = fmt.Fprintf(a.Stdout, "  go test -race -count=1 ./...\n")
	_, _ = fmt.Fprintf(a.Stdout, "  nano dev\n")
	return 0
}

func ensureTargetDir(dir string, force bool) error {
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return os.MkdirAll(dir, 0o755)
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%q exists and is not a directory", dir)
	}
	if !force {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		if len(entries) > 0 {
			return fmt.Errorf("directory %q is not empty (use --force to overwrite)", dir)
		}
	}
	return nil
}

func renderTemplateTree(srcFS fs.FS, srcRoot, dstDir string, data TemplateData) ([]string, error) {
	var written []string
	err := fs.WalkDir(srcFS, srcRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if p == srcRoot {
			return nil
		}
		rel := strings.TrimPrefix(p, srcRoot+"/")
		if srcRoot == "." {
			rel = p
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dstDir, filepath.FromSlash(rel)), 0o755)
		}

		raw, err := fs.ReadFile(srcFS, p)
		if err != nil {
			return err
		}

		outRel := rel
		content := raw
		if strings.HasSuffix(rel, ".tmpl") {
			outRel = strings.TrimSuffix(rel, ".tmpl")
			content, err = renderTemplateBytes(rel, raw, data)
			if err != nil {
				return err
			}
		}

		outPath := filepath.Join(dstDir, filepath.FromSlash(outRel))
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(outPath, content, 0o644); err != nil {
			return err
		}
		written = append(written, outRel)
		return nil
	})
	return written, err
}

func renderTemplateBytes(name string, raw []byte, data TemplateData) ([]byte, error) {
	tmpl, err := template.New(name).Parse(string(raw))
	if err != nil {
		return nil, fmt.Errorf("parse template %s: %w", name, err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("execute template %s: %w", name, err)
	}
	return buf.Bytes(), nil
}

func sanitizeProjectName(raw string) string {
	raw = strings.TrimSpace(raw)
	return strings.Trim(raw, string(filepath.Separator))
}
