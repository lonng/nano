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
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// DoctorCheck captures the outcome of a single environment diagnostic check.
type DoctorCheck struct {
	Name     string `json:"name"`
	Required bool   `json:"required"`
	Status   string `json:"status"` // "ok" | "warn" | "fail"
	Detail   string `json:"detail"`
	Hint     string `json:"hint,omitempty"`
}

// DoctorReport aggregates all environment and project checks.
type DoctorReport struct {
	WorkDir string        `json:"work_dir"`
	OK      bool          `json:"ok"`
	Checks  []DoctorCheck `json:"checks"`
}

func (a *App) newDoctorCmd() *cobra.Command {
	var jsonOut bool

	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check local Go, protobuf, Docker, and Nano project prerequisites",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			report := a.collectDoctorReport()

			if jsonOut {
				enc := json.NewEncoder(a.Stdout)
				enc.SetIndent("", "  ")
				_ = enc.Encode(report)
			} else {
				_, _ = fmt.Fprintf(a.Stdout, "Nano Environment Doctor (%s)\n\n", report.WorkDir)
				for _, c := range report.Checks {
					icon := "[OK]  "
					switch c.Status {
					case "warn":
						icon = "[WARN]"
					case "fail":
						icon = "[FAIL]"
					}
					_, _ = fmt.Fprintf(a.Stdout, "  %s %-18s %s\n", icon, c.Name, c.Detail)
					if c.Hint != "" && c.Status != "ok" {
						_, _ = fmt.Fprintf(a.Stdout, "         hint: %s\n", c.Hint)
					}
				}
				_, _ = fmt.Fprintln(a.Stdout)
				if report.OK {
					_, _ = fmt.Fprintln(a.Stdout, "All required checks passed.")
				} else {
					_, _ = fmt.Fprintln(a.Stdout, "One or more required checks failed.")
				}
			}

			if !report.OK {
				return silentExit(1)
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&jsonOut, "json", false, "Output diagnostic report as JSON")
	return cmd
}

func (a *App) collectDoctorReport() DoctorReport {
	checks := []DoctorCheck{
		checkGoVersion(),
		checkOptionalBinary("protoc", []string{"--version"}, "install Protocol Buffers compiler for `nano proto`"),
		checkOptionalBinary("protoc-gen-go", []string{"--version"}, "go install google.golang.org/protobuf/cmd/protoc-gen-go@latest"),
		checkOptionalBinary("protoc-gen-go-grpc", []string{"--version"}, "go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest"),
		checkOptionalBinary("docker", []string{"compose", "version"}, "install Docker with Compose v2 for containerized topologies"),
		checkOptionalBinary("golangci-lint", []string{"version"}, "go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest"),
		checkProjectGoMod(a.WorkDir),
		checkProjectManifest(a.WorkDir),
	}

	ok := true
	for _, c := range checks {
		if c.Required && c.Status == "fail" {
			ok = false
		}
	}

	return DoctorReport{
		WorkDir: a.WorkDir,
		OK:      ok,
		Checks:  checks,
	}
}

func checkGoVersion() DoctorCheck {
	out, err := exec.Command("go", "version").CombinedOutput()
	if err != nil {
		return DoctorCheck{
			Name:     "go",
			Required: true,
			Status:   "fail",
			Detail:   "not found in PATH",
			Hint:     "install Go 1.26+ from https://go.dev/dl/",
		}
	}
	line := strings.TrimSpace(string(out))
	major, minor, parsed := parseGoMajorMinor(line)
	if !parsed || major < 1 || (major == 1 && minor < 26) {
		return DoctorCheck{
			Name:     "go",
			Required: true,
			Status:   "fail",
			Detail:   line,
			Hint:     "Nano requires Go 1.26 or later (https://go.dev/dl/)",
		}
	}
	return DoctorCheck{
		Name:     "go",
		Required: true,
		Status:   "ok",
		Detail:   line,
	}
}

func parseGoMajorMinor(versionOutput string) (major, minor int, ok bool) {
	for _, field := range strings.Fields(versionOutput) {
		if !strings.HasPrefix(field, "go") {
			continue
		}
		ver := strings.TrimPrefix(field, "go")
		parts := strings.Split(ver, ".")
		if len(parts) < 2 {
			continue
		}
		maj, err1 := strconv.Atoi(parts[0])
		minStr := parts[1]
		for i := 0; i < len(minStr); i++ {
			if minStr[i] < '0' || minStr[i] > '9' {
				minStr = minStr[:i]
				break
			}
		}
		minV, err2 := strconv.Atoi(minStr)
		if err1 == nil && err2 == nil {
			return maj, minV, true
		}
	}
	return 0, 0, false
}

func checkOptionalBinary(name string, args []string, hint string) DoctorCheck {
	path, err := exec.LookPath(name)
	if err != nil {
		return DoctorCheck{
			Name:     name,
			Required: false,
			Status:   "warn",
			Detail:   "not installed (optional)",
			Hint:     hint,
		}
	}
	out, cmdErr := exec.Command(path, args...).CombinedOutput()
	detail := path
	if cmdErr == nil {
		firstLine := strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0]
		if firstLine != "" {
			detail = firstLine
		}
	}
	return DoctorCheck{
		Name:     name,
		Required: false,
		Status:   "ok",
		Detail:   detail,
	}
}

func checkProjectGoMod(workDir string) DoctorCheck {
	modPath := filepath.Join(workDir, "go.mod")
	data, err := os.ReadFile(modPath)
	if err != nil {
		return DoctorCheck{
			Name:     "go.mod",
			Required: false,
			Status:   "warn",
			Detail:   "no go.mod in current directory",
			Hint:     "run inside a Nano project or initialize one with `nano init`",
		}
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return DoctorCheck{
				Name:     "go.mod",
				Required: false,
				Status:   "ok",
				Detail:   line,
			}
		}
	}
	return DoctorCheck{
		Name:     "go.mod",
		Required: false,
		Status:   "ok",
		Detail:   "present",
	}
}

func checkProjectManifest(workDir string) DoctorCheck {
	manifestPath, err := FindManifest(workDir)
	if err != nil {
		return DoctorCheck{
			Name:     ManifestFilename,
			Required: false,
			Status:   "warn",
			Detail:   "not found in current project tree",
			Hint:     "run `nano init` to scaffold a project with nano.yaml",
		}
	}
	m, err := LoadManifest(manifestPath)
	if err != nil {
		return DoctorCheck{
			Name:     ManifestFilename,
			Required: true,
			Status:   "fail",
			Detail:   err.Error(),
			Hint:     "fix validation errors in nano.yaml",
		}
	}
	return DoctorCheck{
		Name:     ManifestFilename,
		Required: false,
		Status:   "ok",
		Detail:   fmt.Sprintf("%s (%s, %d node(s))", m.Name, m.Mode, len(m.Nodes)),
	}
}
