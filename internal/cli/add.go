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
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"unicode"
)

func (a *App) runAdd(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		_, _ = fmt.Fprint(a.Stdout, `Usage:
  nano add <subcommand> [flags] <name>

Subcommands:
  component <Name>   Generate a Nano component and companion mock unit test
  node <name>        Generate a cluster node entrypoint and register it in nano.yaml
`)
		return 0
	}

	switch args[0] {
	case "component":
		return a.runAddComponent(args[1:])
	case "node":
		return a.runAddNode(args[1:])
	default:
		_, _ = fmt.Fprintf(a.Stderr, "nano add: unknown subcommand %q (want component or node)\n", args[0])
		return 2
	}
}

type componentGenData struct {
	Package   string
	TypeName  string
	RouteName string
}

func (a *App) runAddComponent(args []string) int {
	fsFlags := flag.NewFlagSet("add component", flag.ContinueOnError)
	fsFlags.SetOutput(a.Stderr)
	dirFlag := fsFlags.String("dir", "internal/service", "target directory for generated component files")
	pkgFlag := fsFlags.String("pkg", "", "Go package name (default: base directory name)")
	force := fsFlags.Bool("force", false, "overwrite existing files")
	if err := fsFlags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	if fsFlags.NArg() != 1 {
		_, _ = fmt.Fprintln(a.Stderr, "nano add component: expected <ComponentName>")
		return 2
	}

	typeName := toPascalCase(fsFlags.Arg(0))
	if typeName == "" {
		_, _ = fmt.Fprintf(a.Stderr, "nano add component: invalid component name %q\n", fsFlags.Arg(0))
		return 2
	}

	targetDir := *dirFlag
	if !filepath.IsAbs(targetDir) {
		targetDir = filepath.Join(a.WorkDir, targetDir)
	}
	pkgName := strings.TrimSpace(*pkgFlag)
	if pkgName == "" {
		pkgName = toPackageName(filepath.Base(targetDir))
	}
	if pkgName == "" {
		pkgName = "service"
	}

	fileBase := toSnakeCase(typeName)
	compPath := filepath.Join(targetDir, fileBase+".go")
	testPath := filepath.Join(targetDir, fileBase+"_test.go")

	if !*force {
		for _, p := range []string{compPath, testPath} {
			if _, err := os.Stat(p); err == nil {
				_, _ = fmt.Fprintf(a.Stderr, "nano add component: %s already exists (use --force to overwrite)\n", p)
				return 1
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
		_, _ = fmt.Fprintf(a.Stderr, "nano add component: %v\n", err)
		return 1
	}
	testBytes, err := executeInlineTemplate("component_test.go", componentTestTmpl, data)
	if err != nil {
		_, _ = fmt.Fprintf(a.Stderr, "nano add component: %v\n", err)
		return 1
	}

	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		_, _ = fmt.Fprintf(a.Stderr, "nano add component: %v\n", err)
		return 1
	}
	if err := os.WriteFile(compPath, compBytes, 0o644); err != nil {
		_, _ = fmt.Fprintf(a.Stderr, "nano add component: %v\n", err)
		return 1
	}
	if err := os.WriteFile(testPath, testBytes, 0o644); err != nil {
		_, _ = fmt.Fprintf(a.Stderr, "nano add component: %v\n", err)
		return 1
	}

	_, _ = fmt.Fprintf(a.Stdout, "Generated component %s:\n  %s\n  %s\n", typeName, compPath, testPath)
	return 0
}

type nodeGenData struct {
	Name            string
	Role            string
	Module          string
	ServicePkg      string
	ServiceType     string
	ServiceAddr     string
	ClientAddr      string
	HealthAddr      string
	CoordinatorAddr string
	NodeID          uint64
	IsJSON          bool
}

func (a *App) runAddNode(args []string) int {
	fsFlags := flag.NewFlagSet("add node", flag.ContinueOnError)
	fsFlags.SetOutput(a.Stderr)
	roleFlag := fsFlags.String("role", RoleBackend, "node role (coordinator, gate, or backend)")
	force := fsFlags.Bool("force", false, "overwrite existing entrypoint file")
	if err := fsFlags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	if fsFlags.NArg() != 1 {
		_, _ = fmt.Fprintln(a.Stderr, "nano add node: expected <node-name>")
		return 2
	}

	nodeName := strings.TrimSpace(fsFlags.Arg(0))
	if nodeName == "" || strings.ContainsAny(nodeName, "/\\ \t") {
		_, _ = fmt.Fprintf(a.Stderr, "nano add node: invalid node name %q\n", nodeName)
		return 2
	}

	role := NormalizeRole(*roleFlag)
	if role != RoleCoordinator && role != RoleGate && role != RoleBackend {
		_, _ = fmt.Fprintf(a.Stderr, "nano add node: invalid role %q (want coordinator, gate, or backend)\n", *roleFlag)
		return 2
	}

	manifestPath, err := FindManifest(a.WorkDir)
	if err != nil {
		_, _ = fmt.Fprintf(a.Stderr, "nano add node: %v\n", err)
		return 1
	}
	projectRoot := filepath.Dir(manifestPath)
	m, err := LoadManifest(manifestPath)
	if err != nil {
		_, _ = fmt.Fprintf(a.Stderr, "nano add node: %v\n", err)
		return 1
	}

	for _, existing := range m.Nodes {
		if existing.Name == nodeName {
			_, _ = fmt.Fprintf(a.Stderr, "nano add node: node %q already exists in %s\n", nodeName, ManifestFilename)
			return 1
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

	coordName := ""
	coordAddr := m.CoordinatorAddr()
	for _, n := range m.Nodes {
		if NormalizeRole(n.Role) == RoleCoordinator {
			coordName = n.Name
			break
		}
	}
	if role != RoleCoordinator && coordName != "" {
		spec.DependsOn = []string{coordName}
	}
	if coordAddr == "" {
		coordAddr = "127.0.0.1:24560"
	}

	var clientAddr string
	if role == RoleGate {
		clientPort := m.NextAvailablePort(24590)
		clientAddr = fmt.Sprintf("127.0.0.1:%d", clientPort)
		spec.ClientAddr = clientAddr
		spec.NodeID = m.NextGateNodeID()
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
	if !*force {
		if _, err := os.Stat(mainPath); err == nil {
			_, _ = fmt.Fprintf(a.Stderr, "nano add node: %s already exists (use --force to overwrite)\n", mainPath)
			return 1
		}
	}

	genData := nodeGenData{
		Name:            nodeName,
		Role:            role,
		Module:          m.Module,
		ServicePkg:      pkgName,
		ServiceType:     typeName,
		ServiceAddr:     serviceAddr,
		ClientAddr:      clientAddr,
		HealthAddr:      healthAddr,
		CoordinatorAddr: coordAddr,
		NodeID:          spec.NodeID,
		IsJSON:          m.Serializer != "protobuf",
	}

	var mainTmpl string
	switch role {
	case RoleCoordinator:
		mainTmpl = nodeCoordinatorMainTmpl
	case RoleGate:
		mainTmpl = nodeGateMainTmpl
	case RoleBackend:
		mainTmpl = nodeBackendMainTmpl
	}

	mainBytes, err := executeInlineTemplate("node_main.go", mainTmpl, genData)
	if err != nil {
		_, _ = fmt.Fprintf(a.Stderr, "nano add node: %v\n", err)
		return 1
	}

	if err := os.MkdirAll(cmdDir, 0o755); err != nil {
		_, _ = fmt.Fprintf(a.Stderr, "nano add node: %v\n", err)
		return 1
	}
	if err := os.WriteFile(mainPath, mainBytes, 0o644); err != nil {
		_, _ = fmt.Fprintf(a.Stderr, "nano add node: %v\n", err)
		return 1
	}

	createdFiles := []string{mainPath}

	if role == RoleBackend {
		svcDir := filepath.Join(projectRoot, "internal", pkgName)
		compFile := filepath.Join(svcDir, toSnakeCase(typeName)+".go")
		testFile := filepath.Join(svcDir, toSnakeCase(typeName)+"_test.go")
		if _, statErr := os.Stat(compFile); errors.Is(statErr, os.ErrNotExist) || *force {
			cData := componentGenData{
				Package:   pkgName,
				TypeName:  typeName,
				RouteName: strings.ToLower(typeName),
			}
			cb, err := executeInlineTemplate("backend_comp.go", componentSourceTmpl, cData)
			if err != nil {
				_, _ = fmt.Fprintf(a.Stderr, "nano add node: %v\n", err)
				return 1
			}
			tb, err := executeInlineTemplate("backend_test.go", componentTestTmpl, cData)
			if err != nil {
				_, _ = fmt.Fprintf(a.Stderr, "nano add node: %v\n", err)
				return 1
			}
			if err := os.MkdirAll(svcDir, 0o755); err != nil {
				_, _ = fmt.Fprintf(a.Stderr, "nano add node: %v\n", err)
				return 1
			}
			if err := os.WriteFile(compFile, cb, 0o644); err != nil {
				_, _ = fmt.Fprintf(a.Stderr, "nano add node: %v\n", err)
				return 1
			}
			if err := os.WriteFile(testFile, tb, 0o644); err != nil {
				_, _ = fmt.Fprintf(a.Stderr, "nano add node: %v\n", err)
				return 1
			}
			createdFiles = append(createdFiles, compFile, testFile)
		}
	}

	if m.Mode == RoleStandalone {
		m.Mode = "cluster"
	}
	m.Nodes = append(m.Nodes, spec)
	if err := SaveManifest(manifestPath, m); err != nil {
		_, _ = fmt.Fprintf(a.Stderr, "nano add node: failed to update %s: %v\n", ManifestFilename, err)
		return 1
	}

	_, _ = fmt.Fprintf(a.Stdout, "Added %s node %q to %s:\n", role, nodeName, ManifestFilename)
	for _, f := range createdFiles {
		_, _ = fmt.Fprintf(a.Stdout, "  %s\n", f)
	}
	return 0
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

// AfterInit registers cleanup hooks when client sessions close.
func (c *{{.TypeName}}) AfterInit() {
	session.Lifetime.OnClosed(func(s *session.Session) {
		_ = c.group.Leave(s)
	})
}

// Join adds the session to the component group.
func (c *{{.TypeName}}) Join(s *session.Session, _ []byte) error {
	if s.UID() == 0 {
		if err := s.Bind(s.ID()); err != nil {
			return err
		}
	}
	if err := c.group.Add(s); err != nil {
		return err
	}
	return s.Response(&{{.TypeName}}PingResponse{
		Reply:   "joined",
		Members: c.group.Count(),
	})
}

// Ping echoes the incoming message back to the caller.
func (c *{{.TypeName}}) Ping(s *session.Session, req *{{.TypeName}}PingRequest) error {
	return s.Response(&{{.TypeName}}PingResponse{
		Reply:   req.Message,
		Members: c.group.Count(),
	})
}
`

const componentTestTmpl = `package {{.Package}}

import (
	"testing"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/mock"
	"github.com/nano-ecosystem/nano/serialize/json"
	"github.com/nano-ecosystem/nano/session"
)

func Test{{.TypeName}}JoinAndPing(t *testing.T) {
	nano.WithSerializer(json.NewSerializer())(nil)

	comp := New{{.TypeName}}()
	entity := mock.NewNetworkEntity()
	s := session.New(entity)

	if err := comp.Join(s, nil); err != nil {
		t.Fatalf("Join failed: %v", err)
	}
	if err := comp.Ping(s, &{{.TypeName}}PingRequest{Message: "hello"}); err != nil {
		t.Fatalf("Ping failed: %v", err)
	}
	resp, ok := entity.LastResponse().(*{{.TypeName}}PingResponse)
	if !ok || resp.Reply != "hello" || resp.Members != 1 {
		t.Fatalf("unexpected Ping response: %#v", entity.LastResponse())
	}
}
`

const nodeCoordinatorMainTmpl = `package main

import (
	"flag"
	"log"
	"os"
	"time"

	"github.com/nano-ecosystem/nano"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	serviceAddr := flag.String("service", envOr("NANO_SERVICE_ADDR", "{{.ServiceAddr}}"), "Coordinator gRPC service address")
	healthAddr := flag.String("health", envOr("NANO_HEALTH_ADDR", "{{.HealthAddr}}"), "HTTP diagnostics address")
	label := flag.String("label", envOr("NANO_LABEL", "{{.Name}}"), "Node label")
	flag.Parse()

	log.Printf("Starting coordinator %s (service=%s, health=%s)", *label, *serviceAddr, *healthAddr)
	nano.Listen(*serviceAddr,
		nano.WithCoordinator(),
		nano.WithLabel(*label),
		nano.WithHeartbeatInterval(5*time.Second),
		nano.WithHealthAddr(*healthAddr),
	)
}
`

const nodeGateMainTmpl = `package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/nano-ecosystem/nano"
{{- if .IsJSON}}
	"github.com/nano-ecosystem/nano/serialize/json"
{{- else}}
	"github.com/nano-ecosystem/nano/serialize/protobuf"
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
	serviceAddr := flag.String("service", envOr("NANO_SERVICE_ADDR", "{{.ServiceAddr}}"), "Gate gRPC service address")
	clientAddr := flag.String("client", envOr("NANO_CLIENT_ADDR", "{{.ClientAddr}}"), "Client Hybrid TCP+WS address")
	coordinatorAddr := flag.String("coordinator", envOr("NANO_COORDINATOR_ADDR", "{{.CoordinatorAddr}}"), "Coordinator advertise address")
	healthAddr := flag.String("health", envOr("NANO_HEALTH_ADDR", "{{.HealthAddr}}"), "HTTP diagnostics address")
	label := flag.String("label", envOr("NANO_LABEL", "{{.Name}}"), "Node label")
	nodeID := flag.Uint64("node-id", envUint64Or("NANO_NODE_ID", {{.NodeID}}), "Unique Snowflake node ID")
	flag.Parse()

	log.Printf("Starting gate %s (client=%s, service=%s, coordinator=%s, nodeID=%d)",
		*label, *clientAddr, *serviceAddr, *coordinatorAddr, *nodeID)
	nano.Listen(*serviceAddr,
		nano.WithAdvertiseAddr(*coordinatorAddr),
		nano.WithClientAddr(*clientAddr),
		nano.WithHybridTransport(true),
		nano.WithWSPath("/nano"),
		nano.WithCheckOriginFunc(func(_ *http.Request) bool { return true }),
{{- if .IsJSON}}
		nano.WithSerializer(json.NewSerializer()),
{{- else}}
		nano.WithSerializer(protobuf.NewSerializer()),
{{- end}}
		nano.WithNodeID(*nodeID),
		nano.WithLabel(*label),
		nano.WithHeartbeatInterval(15*time.Second),
		nano.WithRPCTimeout(5*time.Second),
		nano.WithHealthAddr(*healthAddr),
	)
}
`

const nodeBackendMainTmpl = `package main

import (
	"flag"
	"log"
	"os"
	"strings"
	"time"

	"{{.Module}}/internal/{{.ServicePkg}}"
	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/component"
{{- if .IsJSON}}
	"github.com/nano-ecosystem/nano/serialize/json"
{{- else}}
	"github.com/nano-ecosystem/nano/serialize/protobuf"
{{- end}}
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	serviceAddr := flag.String("service", envOr("NANO_SERVICE_ADDR", "{{.ServiceAddr}}"), "Backend gRPC service address")
	coordinatorAddr := flag.String("coordinator", envOr("NANO_COORDINATOR_ADDR", "{{.CoordinatorAddr}}"), "Coordinator advertise address")
	healthAddr := flag.String("health", envOr("NANO_HEALTH_ADDR", "{{.HealthAddr}}"), "HTTP diagnostics address")
	label := flag.String("label", envOr("NANO_LABEL", "{{.Name}}"), "Node label")
	flag.Parse()

	comps := &component.Components{}
	comps.Register(
		{{.ServicePkg}}.New{{.ServiceType}}(),
		component.WithName("{{.ServicePkg}}"),
		component.WithNameFunc(strings.ToLower),
	)

	log.Printf("Starting backend %s (service=%s, coordinator=%s)", *label, *serviceAddr, *coordinatorAddr)
	nano.Listen(*serviceAddr,
		nano.WithAdvertiseAddr(*coordinatorAddr),
		nano.WithComponents(comps),
{{- if .IsJSON}}
		nano.WithSerializer(json.NewSerializer()),
{{- else}}
		nano.WithSerializer(protobuf.NewSerializer()),
{{- end}}
		nano.WithLabel(*label),
		nano.WithRPCTimeout(5*time.Second),
		nano.WithHealthAddr(*healthAddr),
	)
}
`
