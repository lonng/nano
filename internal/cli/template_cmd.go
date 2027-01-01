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
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func (a *App) runTemplate(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		_, _ = fmt.Fprint(a.Stdout, `Usage:
  nano template <subcommand> [flags] [arguments]

Subcommands:
  list                  List built-in project templates
  export <name> <dir>   Export a built-in template for customization with --template-dir
`)
		return 0
	}

	switch args[0] {
	case "list":
		return a.runTemplateList(args[1:])
	case "export":
		return a.runTemplateExport(args[1:])
	default:
		_, _ = fmt.Fprintf(a.Stderr, "nano template: unknown subcommand %q (want list or export)\n", args[0])
		return 2
	}
}

func (a *App) runTemplateList(args []string) int {
	fsFlags := flag.NewFlagSet("template list", flag.ContinueOnError)
	fsFlags.SetOutput(a.Stderr)
	jsonOut := fsFlags.Bool("json", false, "output templates as JSON")
	if err := fsFlags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	if *jsonOut {
		enc := json.NewEncoder(a.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(builtinTemplates)
		return 0
	}

	_, _ = fmt.Fprintln(a.Stdout, "Built-in Nano templates:")
	for _, t := range builtinTemplates {
		_, _ = fmt.Fprintf(a.Stdout, "  %-12s [%s] %s\n", t.Name, t.Mode, t.Description)
	}
	return 0
}

func (a *App) runTemplateExport(args []string) int {
	fsFlags := flag.NewFlagSet("template export", flag.ContinueOnError)
	fsFlags.SetOutput(a.Stderr)
	force := fsFlags.Bool("force", false, "allow exporting into a non-empty directory")
	if err := fsFlags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	if fsFlags.NArg() != 2 {
		_, _ = fmt.Fprintln(a.Stderr, "nano template export: expected <template-name> <output-dir>")
		return 2
	}

	name := fsFlags.Arg(0)
	if !isBuiltinTemplate(name) {
		_, _ = fmt.Fprintf(a.Stderr, "nano template export: unknown template %q\n", name)
		return 2
	}

	outDir := fsFlags.Arg(1)
	if !filepath.IsAbs(outDir) {
		outDir = filepath.Join(a.WorkDir, outDir)
	}
	if err := ensureTargetDir(outDir, *force); err != nil {
		_, _ = fmt.Fprintf(a.Stderr, "nano template export: %v\n", err)
		return 1
	}

	srcRoot := path.Join("templates", name)
	count := 0
	err := fs.WalkDir(embeddedTemplates, srcRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if p == srcRoot {
			return nil
		}
		rel := strings.TrimPrefix(p, srcRoot+"/")
		dst := filepath.Join(outDir, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		data, err := embeddedTemplates.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		count++
		return os.WriteFile(dst, data, 0o644)
	})
	if err != nil {
		_, _ = fmt.Fprintf(a.Stderr, "nano template export: %v\n", err)
		return 1
	}

	_, _ = fmt.Fprintf(a.Stdout, "Exported template %q (%d files) to %s\n", name, count, fsFlags.Arg(1))
	_, _ = fmt.Fprintf(a.Stdout, "Use it with: nano init my-app --template-dir %s\n", fsFlags.Arg(1))
	return 0
}
