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
	"flag"
	"fmt"
	"io/fs"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

func (a *App) runProto(args []string) int {
	fsFlags := flag.NewFlagSet("proto", flag.ContinueOnError)
	fsFlags.SetOutput(a.Stderr)
	dirFlag := fsFlags.String("dir", "proto", "directory containing .proto files")
	outFlag := fsFlags.String("out", ".", "output directory for generated Go files")
	withGRPC := fsFlags.Bool("grpc", false, "also generate gRPC service stubs via protoc-gen-go-grpc")
	if err := fsFlags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	if _, err := exec.LookPath("protoc"); err != nil {
		_, _ = fmt.Fprintln(a.Stderr, "nano proto: protoc not found in PATH (install Protocol Buffers compiler)")
		return 1
	}
	if _, err := exec.LookPath("protoc-gen-go"); err != nil {
		_, _ = fmt.Fprintln(a.Stderr, "nano proto: protoc-gen-go not found (install: go install google.golang.org/protobuf/cmd/protoc-gen-go@latest)")
		return 1
	}
	if *withGRPC {
		if _, err := exec.LookPath("protoc-gen-go-grpc"); err != nil {
			_, _ = fmt.Fprintln(a.Stderr, "nano proto: protoc-gen-go-grpc not found (install: go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest)")
			return 1
		}
	}

	protoDir := *dirFlag
	if !filepath.IsAbs(protoDir) {
		protoDir = filepath.Join(a.WorkDir, protoDir)
	}
	outDir := *outFlag
	if !filepath.IsAbs(outDir) {
		outDir = filepath.Join(a.WorkDir, outDir)
	}

	var protoFiles []string
	err := filepath.WalkDir(protoDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".proto") {
			protoFiles = append(protoFiles, p)
		}
		return nil
	})
	if err != nil {
		_, _ = fmt.Fprintf(a.Stderr, "nano proto: failed to scan %s: %v\n", *dirFlag, err)
		return 1
	}
	if len(protoFiles) == 0 {
		_, _ = fmt.Fprintf(a.Stderr, "nano proto: no .proto files found under %s\n", *dirFlag)
		return 1
	}
	sort.Strings(protoFiles)

	protocArgs := []string{
		"-I", protoDir,
		"--go_out=" + outDir,
		"--go_opt=paths=source_relative",
	}
	if *withGRPC {
		protocArgs = append(protocArgs,
			"--go-grpc_out="+outDir,
			"--go-grpc_opt=paths=source_relative",
		)
	}
	protocArgs = append(protocArgs, protoFiles...)

	cmd := exec.Command("protoc", protocArgs...)
	cmd.Dir = a.WorkDir
	cmd.Stdout = a.Stdout
	cmd.Stderr = a.Stderr
	if err := cmd.Run(); err != nil {
		_, _ = fmt.Fprintf(a.Stderr, "nano proto: protoc failed: %v\n", err)
		return 1
	}

	_, _ = fmt.Fprintf(a.Stdout, "Compiled %d .proto file(s) from %s -> %s\n", len(protoFiles), *dirFlag, *outFlag)
	return 0
}
