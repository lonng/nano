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

// Package cli implements the official nano command-line interface powered by
// Cobra (github.com/spf13/cobra).
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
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

type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string {
	if e.err == nil {
		return ""
	}
	return e.err.Error()
}

func (e *exitError) Unwrap() error {
	return e.err
}

func usageErrorf(format string, args ...any) error {
	return &exitError{code: 2, err: fmt.Errorf(format, args...)}
}

func runtimeErrorf(format string, args ...any) error {
	return &exitError{code: 1, err: fmt.Errorf(format, args...)}
}

func silentExit(code int) error {
	return &exitError{code: code}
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

// NewRootCmd constructs the root Cobra command tree for the nano CLI.
func (a *App) NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "nano",
		Short: "Official CLI for Nano game server framework (https://nanogg.dev)",
		Long:  "nano — Official CLI for scaffolding, developing, inspecting, and managing Nano game servers and distributed clusters (https://nanogg.dev).",
		// Errors and usage messages are formatted consistently in RunContext.
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.SetOut(a.Stdout)
	root.SetErr(a.Stderr)

	root.AddCommand(
		a.newInitCmd(),
		a.newAddCmd(),
		a.newDevCmd(),
		a.newStatsCmd(),
		a.newTemplateCmd(),
		a.newProtoCmd(),
		a.newDoctorCmd(),
		a.newVersionCmd(),
	)

	return root
}

// Run dispatches a CLI invocation and returns a POSIX exit code.
func (a *App) Run(args []string) int {
	return a.RunContext(context.Background(), args)
}

// RunContext dispatches a CLI invocation bound to ctx and returns a POSIX exit code.
func (a *App) RunContext(ctx context.Context, args []string) int {
	cmd := a.NewRootCmd()
	cmd.SetArgs(args)

	if err := cmd.ExecuteContext(ctx); err != nil {
		var ee *exitError
		if errors.As(err, &ee) {
			if ee.err != nil {
				_, _ = fmt.Fprintln(a.Stderr, ee.err)
			}
			return ee.code
		}
		_, _ = fmt.Fprintf(a.Stderr, "nano: %v\n", err)
		return 2
	}
	return 0
}
