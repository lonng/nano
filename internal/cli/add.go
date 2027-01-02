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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"unicode"

	"github.com/spf13/cobra"
)

func (a *App) newAddCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "add",
		Short: "Generate a Nano component or add a cluster node to nano.yaml",
	}

	cmd.AddCommand(
		a.newAddComponentCmd(),
		a.newAddNodeCmd(),
	)
	return cmd
}

type componentGenData struct {
	Package   string
	TypeName  string
	RouteName string
}

func (a *App) newAddComponentCmd() *cobra.Command {
	var (
		dirFlag string
		pkgFlag string
		force   bool
	)

	cmd := &cobra.Command{
		Use:   "component <ComponentName>",
		Short: "Generate a Nano component and companion mock unit test",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			typeName := toPascalCase(args[0])
			if typeName == "" {
				return usageErrorf("nano add component: invalid component name %q", args[0])
			}

			targetDir := dirFlag
			if !filepath.IsAbs(targetDir) {
				targetDir = filepath.Join(a.WorkDir, targetDir)
			}
			pkgName := strings.TrimSpace(pkgFlag)
			if pkgName == "" {
				pkgName = toPackageName(filepath.Base(targetDir))
			}
			if pkgName == "" {
				pkgName = "service"
			}

			fileBase := toSnakeCase(typeName)
			compPath := filepath.Join(targetDir, fileBase+".go")
			testPath := filepath.Join(targetDir, fileBase+"_test.go")

			if !force {
				for _, p := range []string{compPath, testPath} {
					if _, err := os.Stat(p); err == nil {
						return runtimeErrorf("nano add component: %s already exists (use --force to overwrite)", p)
					}
				}
			}

			data := componentGenData{
				Package:   pkgName,
				TypeName:  typeName,
				RouteName: strings.ToLower(typeName),
			}

			compBytes, err := executeInlineTemplate("component.go", componentSourceTmpl, data)
			if err != nil {
				return runtimeErrorf("nano add component: %v", err)
			}
			testBytes, err := executeInlineTemplate("component_test.go", componentTestTmpl, data)
			if err != nil {
				return runtimeErrorf("nano add component: %v", err)
			}

			if err := os.MkdirAll(targetDir, 0o755); err != nil {
				return runtimeErrorf("nano add component: %v", err)
			}
			if err := os.WriteFile(compPath, compBytes, 0o644); err != nil {
				return runtimeErrorf("nano add component: %v", err)
			}
			if err := os.WriteFile(testPath, testBytes, 0o644); err != nil {
				return runtimeErrorf("nano add component: %v", err)
			}

			_, _ = fmt.Fprintf(a.Stdout, "Generated component %s:\n  %s\n  %s\n", typeName, compPath, testPath)
			return nil
		},
	}

	cmd.Flags().StringVarP(&dirFlag, "dir", "d", "internal/service", "Target directory for generated component files")
	cmd.Flags().StringVar(&pkgFlag, "pkg", "", "Go package name (default: base directory name)")
	cmd.Flags().BoolVarP(&force, "force", "f", false, "Overwrite existing files")
	return cmd
}

type nodeGenData struct {
	ClusterMTLS string
	Name        string
	Role        string
	Module      string
	ServicePkg  string
	ServiceType string
	ServiceAddr string
	ClientAddr  string
	HealthAddr  string
	SeedAddr    string
	NodeID      uint64
	IsJSON      bool
}

func (a *App) newAddNodeCmd() *cobra.Command {
	var (
		roleFlag string
		force    bool
	)

	cmd := &cobra.Command{
		Use:   "node <node-name>",
		Short: "Generate a cluster node entrypoint and register it in nano.yaml",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			nodeName := strings.TrimSpace(args[0])
			if nodeName == "" || strings.ContainsAny(nodeName, "/\\ \t") {
				return usageErrorf("nano add node: invalid node name %q", nodeName)
			}

			role := NormalizeRole(roleFlag)
			if role != RoleSeed && role != RoleEdge && role != RoleDomain {
				return usageErrorf("nano add node: invalid role %q (want seed, edge, or domain)", roleFlag)
			}

			manifestPath, err := FindManifest(a.WorkDir)
			if err != nil {
				return runtimeErrorf("nano add node: %v", err)
			}
			projectRoot := filepath.Dir(manifestPath)
			m, err := LoadManifest(manifestPath)
			if err != nil {
				return runtimeErrorf("nano add node: %v", err)
			}

			for _, existing := range m.Nodes {
				if existing.Name == nodeName {
					return runtimeErrorf("nano add node: node %q already exists in %s", nodeName, ManifestFilename)
				}
			}

			servicePort := m.NextAvailablePort(24560)
			healthPort := m.NextAvailablePort(28080)
			serviceAddr := fmt.Sprintf("127.0.0.1:%d", servicePort)
			healthAddr := fmt.Sprintf("127.0.0.1:%d", healthPort)

			spec := NodeSpec{
				Name:        nodeName,
				Role:        role,
				Cmd:         "./cmd/" + nodeName,
				ServiceAddr: serviceAddr,
				HealthAddr:  healthAddr,
			}

			seedName := ""
			seedAddr := m.SeedAddr()
			for _, n := range m.Nodes {
				if NormalizeRole(n.Role) == RoleSeed {
					seedName = n.Name
					break
				}
			}
			if role != RoleSeed && seedName != "" {
				spec.DependsOn = []string{seedName}
			}
			if seedAddr == "" {
				seedAddr = "127.0.0.1:24560"
			}

			var clientAddr string
			if role == RoleEdge {
				clientPort := m.NextAvailablePort(24590)
				clientAddr = fmt.Sprintf("127.0.0.1:%d", clientPort)
				spec.ClientAddr = clientAddr
				spec.NodeID = m.NextEdgeNodeID()
			}

			pkgName := toPackageName(nodeName)
			if pkgName == "" {
				pkgName = "service"
			}
			typeName := toPascalCase(nodeName)
			if typeName == "" {
				typeName = "Service"
			}

			cmdDir := filepath.Join(projectRoot, "cmd", nodeName)
			mainPath := filepath.Join(cmdDir, "main.go")
			if !force {
				if _, err := os.Stat(mainPath); err == nil {
					return runtimeErrorf("nano add node: %s already exists (use --force to overwrite)", mainPath)
				}
			}

			genData := nodeGenData{
				ClusterMTLS: clusterMTLSOption,
				Name:        nodeName,
				Role:        role,
				Module:      m.Module,
				ServicePkg:  pkgName,
				ServiceType: typeName,
				ServiceAddr: serviceAddr,
				ClientAddr:  clientAddr,
				HealthAddr:  healthAddr,
				SeedAddr:    seedAddr,
				NodeID:      spec.NodeID,
				IsJSON:      m.Serializer != "protobuf",
			}

			var mainTmpl string
			switch role {
			case RoleSeed:
				mainTmpl = nodeSeedMainTmpl
			case RoleEdge:
				mainTmpl = nodeEdgeMainTmpl
			case RoleDomain:
				mainTmpl = nodeDomainMainTmpl
			}

			mainBytes, err := executeInlineTemplate("node_main.go", mainTmpl, genData)
			if err != nil {
				return runtimeErrorf("nano add node: %v", err)
			}

			if err := os.MkdirAll(cmdDir, 0o755); err != nil {
				return runtimeErrorf("nano add node: %v", err)
			}
			if err := os.WriteFile(mainPath, mainBytes, 0o644); err != nil {
				return runtimeErrorf("nano add node: %v", err)
			}

			createdFiles := []string{mainPath}

			if role == RoleDomain {
				svcDir := filepath.Join(projectRoot, "internal", pkgName)
				compFile := filepath.Join(svcDir, toSnakeCase(typeName)+".go")
				testFile := filepath.Join(svcDir, toSnakeCase(typeName)+"_test.go")
				if _, statErr := os.Stat(compFile); errors.Is(statErr, os.ErrNotExist) || force {
					cData := componentGenData{
						Package:   pkgName,
						TypeName:  typeName,
						RouteName: strings.ToLower(typeName),
					}
					cb, err := executeInlineTemplate("domain_comp.go", componentSourceTmpl, cData)
					if err != nil {
						return runtimeErrorf("nano add node: %v", err)
					}
					tb, err := executeInlineTemplate("domain_test.go", componentTestTmpl, cData)
					if err != nil {
						return runtimeErrorf("nano add node: %v", err)
					}
					if err := os.MkdirAll(svcDir, 0o755); err != nil {
						return runtimeErrorf("nano add node: %v", err)
					}
					if err := os.WriteFile(compFile, cb, 0o644); err != nil {
						return runtimeErrorf("nano add node: %v", err)
					}
					if err := os.WriteFile(testFile, tb, 0o644); err != nil {
						return runtimeErrorf("nano add node: %v", err)
					}
					createdFiles = append(createdFiles, compFile, testFile)
				}
			}

			if m.Mode == RoleUnified {
				m.Mode = "cluster"
			}
			m.Nodes = append(m.Nodes, spec)
			if err := SaveManifest(manifestPath, m); err != nil {
				return runtimeErrorf("nano add node: failed to update %s: %v", ManifestFilename, err)
			}

			_, _ = fmt.Fprintf(a.Stdout, "Added %s node %q to %s:\n", role, nodeName, ManifestFilename)
			for _, f := range createdFiles {
				_, _ = fmt.Fprintf(a.Stdout, "  %s\n", f)
			}
			return nil
		},
	}

	cmd.Flags().StringVarP(&roleFlag, "role", "r", RoleDomain, "Node role (seed, edge, or domain)")
	cmd.Flags().BoolVarP(&force, "force", "f", false, "Overwrite existing entrypoint file")
	return cmd
}

func executeInlineTemplate(name, tmplSrc string, data any) ([]byte, error) {
	t, err := template.New(name).Parse(tmplSrc)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func toPascalCase(raw string) string {
	var parts []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			parts = append(parts, cur.String())
			cur.Reset()
		}
	}
	for _, r := range raw {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	var out strings.Builder
	for _, p := range parts {
		runes := []rune(p)
		if len(runes) == 0 {
			continue
		}
		runes[0] = unicode.ToUpper(runes[0])
		out.WriteString(string(runes))
	}
	res := out.String()
	if res != "" && unicode.IsDigit(rune(res[0])) {
		res = "N" + res
	}
	return res
}

func toSnakeCase(s string) string {
	var out strings.Builder
	runes := []rune(s)
	for i, r := range runes {
		if unicode.IsUpper(r) && i > 0 && (unicode.IsLower(runes[i-1]) || (i+1 < len(runes) && unicode.IsLower(runes[i+1]))) {
			out.WriteByte('_')
		}
		out.WriteRune(unicode.ToLower(r))
	}
	return out.String()
}

func toPackageName(raw string) string {
	var out strings.Builder
	for _, r := range strings.ToLower(raw) {
		if unicode.IsLetter(r) || (out.Len() > 0 && unicode.IsDigit(r)) {
			out.WriteRune(r)
		}
	}
	return out.String()
}

const componentSourceTmpl = `package {{.Package}}

import (
	"context"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/session"
)

// {{.TypeName}} is a Nano service component.
type {{.TypeName}} struct {
	component.Base
	group *nano.Group
}

// {{.TypeName}}PingRequest is an example request payload.
type {{.TypeName}}PingRequest struct {
	Message string ` + "`json:\"message\"`" + `
}

// {{.TypeName}}PingResponse is an example response payload.
type {{.TypeName}}PingResponse struct {
	Reply   string ` + "`json:\"reply\"`" + `
	Members int    ` + "`json:\"members\"`" + `
}

// New{{.TypeName}} creates a new {{.TypeName}} component.
func New{{.TypeName}}() *{{.TypeName}} {
	return &{{.TypeName}}{
		group: nano.NewGroup("{{.RouteName}}"),
	}
}

// OnSessionClosed removes disconnected sessions on this component's scheduler lane.
func (c *{{.TypeName}}) OnSessionClosed(s *session.Session) {
	_ = c.group.Leave(s)
}

// Join adds the session to the component group.
func (c *{{.TypeName}}) Join(_ context.Context, s *session.Session, _ []byte) (*{{.TypeName}}PingResponse, error) {
	if s.UID() == 0 {
		if err := s.Bind(s.ID()); err != nil {
			return nil, err
		}
	}
	if err := c.group.Add(s); err != nil {
		return nil, err
	}
	return &{{.TypeName}}PingResponse{
		Reply:   "joined",
		Members: c.group.Count(),
	}, nil
}

// Ping echoes the incoming message back to the caller.
func (c *{{.TypeName}}) Ping(_ context.Context, _ *session.Session, req *{{.TypeName}}PingRequest) (*{{.TypeName}}PingResponse, error) {
	return &{{.TypeName}}PingResponse{
		Reply:   req.Message,
		Members: c.group.Count(),
	}, nil
}
`

const componentTestTmpl = `package {{.Package}}

import (
	"testing"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/nanotest"
)

func Test{{.TypeName}}JoinAndPing(t *testing.T) {
	nano.WithCodec(codec.JSON())(nil)

	comp := New{{.TypeName}}()
	s, _ := nanotest.NewSession()
	ctx := nanotest.NewRequestContext(s, 1, "{{.RouteName}}.join", nil)

	if _, err := comp.Join(ctx, s, nil); err != nil {
		t.Fatalf("Join failed: %v", err)
	}
	resp, err := comp.Ping(ctx, s, &{{.TypeName}}PingRequest{Message: "hello"})
	if err != nil {
		t.Fatalf("Ping failed: %v", err)
	}
	if resp.Reply != "hello" || resp.Members != 1 {
		t.Fatalf("unexpected Ping response: %#v", resp)
	}
}
`

const nodeSeedMainTmpl = `package main

import (
	"flag"
	"log"
	"os"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/cluster"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	serviceAddr := flag.String("service", envOr("NANO_SERVICE_ADDR", "{{.ServiceAddr}}"), "Seed gRPC service address")
	healthAddr := flag.String("health", envOr("NANO_HEALTH_ADDR", "{{.HealthAddr}}"), "HTTP diagnostics address")
	label := flag.String("label", envOr("NANO_LABEL", "{{.Name}}"), "Node label")
	mtls := flag.Bool("nano-mtls", false, "Require mutual TLS for cluster RPCs")
	flag.Parse()

	log.Printf("Starting seed %s (service=%s, health=%s)", *label, *serviceAddr, *healthAddr)
	nano.Listen(*serviceAddr,
		{{.ClusterMTLS}}
		nano.WithSeed(),
		nano.WithLabel(*label),
		nano.WithHeartbeatInterval(5*time.Second),
		nano.WithHealthAddr(*healthAddr),
	)
}
`

const nodeEdgeMainTmpl = `package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/cluster"
{{- if .IsJSON}}
	"github.com/nano-ecosystem/nano/codec"
{{- else}}
	"github.com/nano-ecosystem/nano/codec"
{{- end}}
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envUint64Or(key string, fallback uint64) uint64 {
	if v := os.Getenv(key); v != "" {
		if parsed, err := strconv.ParseUint(v, 10, 64); err == nil {
			return parsed
		}
	}
	return fallback
}

func main() {
	serviceAddr := flag.String("service", envOr("NANO_SERVICE_ADDR", "{{.ServiceAddr}}"), "Edge gRPC service address")
	clientAddr := flag.String("client", envOr("NANO_CLIENT_ADDR", "{{.ClientAddr}}"), "Client Hybrid TCP+WS address")
	seedAddr := flag.String("seed", envOr("NANO_SEED_ADDR", "{{.SeedAddr}}"), "Seed node address")
	healthAddr := flag.String("health", envOr("NANO_HEALTH_ADDR", "{{.HealthAddr}}"), "HTTP diagnostics address")
	label := flag.String("label", envOr("NANO_LABEL", "{{.Name}}"), "Node label")
	nodeID := flag.Uint64("node-id", envUint64Or("NANO_NODE_ID", {{.NodeID}}), "Unique Snowflake node ID")
	mtls := flag.Bool("nano-mtls", false, "Require mutual TLS for cluster RPCs")
	flag.Parse()

	log.Printf("Starting edge %s (client=%s, service=%s, seed=%s, nodeID=%d)",
		*label, *clientAddr, *serviceAddr, *seedAddr, *nodeID)
	nano.Listen(*serviceAddr,
		{{.ClusterMTLS}}
		nano.WithSeedAddr(*seedAddr),
		nano.WithClientAddr(*clientAddr),
		nano.WithHybridTransport(),
		nano.WithWSPath("/nano"),
		nano.WithCheckOrigin(func(_ *http.Request) bool { return true }),
{{- if .IsJSON}}
		nano.WithCodec(codec.JSON()),
{{- else}}
		nano.WithCodec(codec.Protobuf()),
{{- end}}
		nano.WithNodeID(*nodeID),
		nano.WithLabel(*label),
		nano.WithHeartbeatInterval(15*time.Second),
		nano.WithRPCTimeout(5*time.Second),
		nano.WithHealthAddr(*healthAddr),
	)
}
`

const nodeDomainMainTmpl = `package main

import (
	"flag"
	"log"
	"os"
	"strings"
	"time"

	"{{.Module}}/internal/{{.ServicePkg}}"
	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/component"
{{- if .IsJSON}}
	"github.com/nano-ecosystem/nano/codec"
{{- else}}
	"github.com/nano-ecosystem/nano/codec"
{{- end}}
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	serviceAddr := flag.String("service", envOr("NANO_SERVICE_ADDR", "{{.ServiceAddr}}"), "Domain gRPC service address")
	seedAddr := flag.String("seed", envOr("NANO_SEED_ADDR", "{{.SeedAddr}}"), "Seed node address")
	healthAddr := flag.String("health", envOr("NANO_HEALTH_ADDR", "{{.HealthAddr}}"), "HTTP diagnostics address")
	label := flag.String("label", envOr("NANO_LABEL", "{{.Name}}"), "Node label")
	mtls := flag.Bool("nano-mtls", false, "Require mutual TLS for cluster RPCs")
	flag.Parse()

	comps := component.NewRegistry()
	comps.Register(
		{{.ServicePkg}}.New{{.ServiceType}}(),
		component.WithName("{{.ServicePkg}}"),
		component.WithNameFunc(strings.ToLower),
	)

	log.Printf("Starting domain %s (service=%s, seed=%s)", *label, *serviceAddr, *seedAddr)
	nano.Listen(*serviceAddr,
		{{.ClusterMTLS}}
		nano.WithSeedAddr(*seedAddr),
		nano.WithRegistry(comps),
{{- if .IsJSON}}
		nano.WithCodec(codec.JSON()),
{{- else}}
		nano.WithCodec(codec.Protobuf()),
{{- end}}
		nano.WithLabel(*label),
		nano.WithRPCTimeout(5*time.Second),
		nano.WithHealthAddr(*healthAddr),
	)
}
`
