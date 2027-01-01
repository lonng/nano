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
	"fmt"
	"io/fs"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

func (a *App) newProtoCmd() *cobra.Command {
	var (
		dirFlag  string
		outFlag  string
		withGRPC bool
	)

	cmd := &cobra.Command{
		Use:   "proto",
		Short: "Compile .proto definitions with protoc and Go plugins",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			if _, err := exec.LookPath("protoc"); err != nil {
				return runtimeErrorf("nano proto: protoc not found in PATH (install Protocol Buffers compiler)")
			}
			if _, err := exec.LookPath("protoc-gen-go"); err != nil {
				return runtimeErrorf("nano proto: protoc-gen-go not found (install: go install google.golang.org/protobuf/cmd/protoc-gen-go@latest)")
			}
			if withGRPC {
				if _, err := exec.LookPath("protoc-gen-go-grpc"); err != nil {
					return runtimeErrorf("nano proto: protoc-gen-go-grpc not found (install: go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest)")
				}
			}

			protoDir := dirFlag
			if !filepath.IsAbs(protoDir) {
				protoDir = filepath.Join(a.WorkDir, protoDir)
			}
			outDir := outFlag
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
				return runtimeErrorf("nano proto: failed to scan %s: %v", dirFlag, err)
			}
			if len(protoFiles) == 0 {
				return runtimeErrorf("nano proto: no .proto files found under %s", dirFlag)
			}
			sort.Strings(protoFiles)

			protocArgs := []string{
				"-I", protoDir,
				"--go_out=" + outDir,
				"--go_opt=paths=source_relative",
			}
			if withGRPC {
				protocArgs = append(protocArgs,
					"--go-grpc_out="+outDir,
					"--go-grpc_opt=paths=source_relative",
				)
			}
			protocArgs = append(protocArgs, protoFiles...)

			execCmd := exec.Command("protoc", protocArgs...)
			execCmd.Dir = a.WorkDir
			execCmd.Stdout = a.Stdout
			execCmd.Stderr = a.Stderr
			if err := execCmd.Run(); err != nil {
				return runtimeErrorf("nano proto: protoc failed: %v", err)
			}

			_, _ = fmt.Fprintf(a.Stdout, "Compiled %d .proto file(s) from %s -> %s\n", len(protoFiles), dirFlag, outFlag)
			return nil
		},
	}

	cmd.Flags().StringVarP(&dirFlag, "dir", "d", "proto", "Directory containing .proto files")
	cmd.Flags().StringVarP(&outFlag, "out", "o", ".", "Output directory for generated Go files")
	cmd.Flags().BoolVar(&withGRPC, "grpc", false, "Also generate gRPC service stubs via protoc-gen-go-grpc")
	return cmd
}
