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
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

func (a *App) newTemplateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "template",
		Short: "List or export built-in project templates",
	}

	cmd.AddCommand(
		a.newTemplateListCmd(),
		a.newTemplateExportCmd(),
	)
	return cmd
}

func (a *App) newTemplateListCmd() *cobra.Command {
	var jsonOut bool

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List built-in project templates",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			if jsonOut {
				enc := json.NewEncoder(a.Stdout)
				enc.SetIndent("", "  ")
				_ = enc.Encode(builtinTemplates)
				return nil
			}

			_, _ = fmt.Fprintln(a.Stdout, "Built-in Nano templates:")
			for _, t := range builtinTemplates {
				_, _ = fmt.Fprintf(a.Stdout, "  %-12s [%s] %s\n", t.Name, t.Mode, t.Description)
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&jsonOut, "json", false, "Output templates as JSON")
	return cmd
}

func (a *App) newTemplateExportCmd() *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:   "export <template-name> <output-dir>",
		Short: "Export a built-in template for customization with --template-dir",
		Args:  cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			name := args[0]
			if !isBuiltinTemplate(name) {
				return usageErrorf("nano template export: unknown template %q", name)
			}

			outDir := args[1]
			if !filepath.IsAbs(outDir) {
				outDir = filepath.Join(a.WorkDir, outDir)
			}
			if err := ensureTargetDir(outDir, force); err != nil {
				return runtimeErrorf("nano template export: %v", err)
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
				return runtimeErrorf("nano template export: %v", err)
			}

			_, _ = fmt.Fprintf(a.Stdout, "Exported template %q (%d files) to %s\n", name, count, args[1])
			_, _ = fmt.Fprintf(a.Stdout, "Use it with: nano init my-app --template-dir %s\n", args[1])
			return nil
		},
	}

	cmd.Flags().BoolVarP(&force, "force", "f", false, "Allow exporting into a non-empty directory")
	return cmd
}
