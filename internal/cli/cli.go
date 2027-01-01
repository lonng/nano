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

// Package cli implements the zero-dependency nano command-line interface.
package cli

import (
	"fmt"
	"io"
	"os"
)

// Build metadata optionally injected via -ldflags during release builds.
var (
	Commit = "dev"
	Date   = ""
)

// App holds injectable I/O and working directory state for CLI execution.
type App struct {
	Stdout  io.Writer
	Stderr  io.Writer
	WorkDir string
}

// Execute runs the nano CLI with args and returns a POSIX exit code.
func Execute(args []string, stdout, stderr io.Writer) int {
	wd, err := os.Getwd()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "nano: failed to resolve working directory: %v\n", err)
		return 1
	}
	app := &App{
		Stdout:  stdout,
		Stderr:  stderr,
		WorkDir: wd,
	}
	return app.Run(args)
}

// Run dispatches a CLI invocation and returns the exit code.
func (a *App) Run(args []string) int {
	if len(args) == 0 {
		a.printUsage()
		return 0
	}

	cmd := args[0]
	rest := args[1:]

	switch cmd {
	case "help", "-h", "--help":
		a.printUsage()
		return 0
	case "version", "-v", "--version":
		return a.runVersion(rest)
	case "doctor":
		return a.runDoctor(rest)
	case "init":
		return a.runInit(rest)
	case "template":
		return a.runTemplate(rest)
	case "add":
		return a.runAdd(rest)
	case "dev":
		return a.runDev(rest)
	case "stats":
		return a.runStats(rest)
	case "proto":
		return a.runProto(rest)
	default:
		_, _ = fmt.Fprintf(a.Stderr, "nano: unknown command %q\n\n", cmd)
		a.printUsage()
		return 2
	}
}

func (a *App) printUsage() {
	_, _ = fmt.Fprint(a.Stdout, `nano — Official CLI for Nano game server framework (https://nanogg.dev)

Usage:
  nano <command> [flags] [arguments]

Commands:
  init        Initialize a new Nano project from a built-in or custom template
  add         Generate a Nano component or add a cluster node to nano.yaml
  dev         Run the local Nano topology defined in nano.yaml with hot reload
  stats       Inspect live /healthz, /readyz, and /stats across Nano nodes
  template    List or export built-in project templates
  proto       Compile .proto definitions with protoc and Go plugins
  doctor      Check local Go, protobuf, Docker, and Nano project prerequisites
  version     Print nano CLI version and runtime details
  help        Show this help message

Run "nano <command> --help" for command-specific flags.
`)
}
