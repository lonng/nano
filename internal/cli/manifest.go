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
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// ManifestFilename is the canonical declarative topology manifest filename.
const ManifestFilename = "nano.yaml"

// Canonical node roles in a Nano topology.
const (
	RoleStandalone  = "standalone"
	RoleCoordinator = "coordinator"
	RoleGate        = "gate"
	RoleBackend     = "backend"
)

// Manifest describes a Nano project and its local/cluster node topology.
type Manifest struct {
	Name       string     `json:"name"`
	Module     string     `json:"module"`
	Mode       string     `json:"mode"`
	Serializer string     `json:"serializer"`
	Nodes      []NodeSpec `json:"nodes"`
}

// NodeSpec describes a runnable node in a Nano project topology.
type NodeSpec struct {
	Name        string            `json:"name"`
	Role        string            `json:"role"`
	Cmd         string            `json:"cmd"`
	DependsOn   []string          `json:"depends_on,omitempty"`
	NodeID      uint64            `json:"node_id,omitempty"`
	ServiceAddr string            `json:"service_addr,omitempty"`
	ClientAddr  string            `json:"client_addr,omitempty"`
	HealthAddr  string            `json:"health_addr,omitempty"`
	Args        []string          `json:"args,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
}

// NormalizeRole maps role strings (including legacy "master") to canonical roles.
func NormalizeRole(role string) string {
	r := strings.ToLower(strings.TrimSpace(role))
	if r == "master" {
		return RoleCoordinator
	}
	return r
}

// IsValidRole reports whether role is one of Nano's canonical node roles.
func IsValidRole(role string) bool {
	switch NormalizeRole(role) {
	case RoleStandalone, RoleCoordinator, RoleGate, RoleBackend:
		return true
	default:
		return false
	}
}

// FindManifest searches startDir and its parent directories for nano.yaml.
func FindManifest(startDir string) (string, error) {
	dir, err := filepath.Abs(startDir)
	if err != nil {
		return "", err
	}
	for {
		candidate := filepath.Join(dir, ManifestFilename)
		if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("%s not found in %s or any parent directory", ManifestFilename, startDir)
		}
		dir = parent
	}
}

// LoadManifest reads, parses, and validates a nano.yaml manifest file.
func LoadManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	m, err := ParseManifest(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := m.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return m, nil
}

// SaveManifest validates and writes m to path in canonical nano.yaml format.
func SaveManifest(path string, m *Manifest) error {
	if err := m.Validate(); err != nil {
		return err
	}
	return os.WriteFile(path, MarshalManifest(m), 0o644)
}

// ParseManifest parses the declarative nano.yaml subset using only the Go
// standard library.
func ParseManifest(data []byte) (*Manifest, error) {
	m := &Manifest{
		Mode:       RoleStandalone,
		Serializer: "json",
	}

	var (
		inNodes   bool
		inEnv     bool
		inListKey string
		cur       *NodeSpec
	)

	flushNode := func() {
		if cur != nil {
			m.Nodes = append(m.Nodes, *cur)
			cur = nil
		}
	}

	scanner := bufio.NewScanner(bytes.NewReader(data))
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		raw := stripYAMLComment(scanner.Text())
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}

		indent := countLeadingSpaces(raw)

		if indent == 0 {
			flushNode()
			inNodes = false
			inEnv = false
			inListKey = ""

			k, v, ok := splitKV(trimmed)
			if !ok {
				return nil, fmt.Errorf("line %d: expected key: value, got %q", lineNum, trimmed)
			}
			switch k {
			case "name":
				m.Name = unquoteYAML(v)
			case "module":
				m.Module = unquoteYAML(v)
			case "mode":
				m.Mode = strings.ToLower(unquoteYAML(v))
			case "serializer":
				m.Serializer = strings.ToLower(unquoteYAML(v))
			case "nodes":
				if v != "" && v != "[]" {
					return nil, fmt.Errorf("line %d: nodes must be a list", lineNum)
				}
				inNodes = true
			default:
				return nil, fmt.Errorf("line %d: unknown top-level field %q", lineNum, k)
			}
			continue
		}

		if !inNodes {
			return nil, fmt.Errorf("line %d: unexpected indentation outside nodes section", lineNum)
		}

		// Start of a new node item: "  - name: ..."
		if strings.HasPrefix(trimmed, "- ") && indent <= 4 && (!inEnv && inListKey == "" || indent == 2) {
			flushNode()
			inEnv = false
			inListKey = ""
			cur = &NodeSpec{}
			rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
			if rest != "" {
				if err := applyNodeField(cur, rest, lineNum, &inEnv, &inListKey); err != nil {
					return nil, err
				}
			}
			continue
		}

		if cur == nil {
			return nil, fmt.Errorf("line %d: node property before list item", lineNum)
		}

		// Block list item under depends_on / args
		if inListKey != "" && strings.HasPrefix(trimmed, "- ") {
			val := unquoteYAML(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")))
			switch inListKey {
			case "depends_on":
				cur.DependsOn = append(cur.DependsOn, val)
			case "args":
				cur.Args = append(cur.Args, val)
			}
			continue
		}

		// Nested env map entry (indent >= 6)
		if inEnv && indent >= 6 {
			k, v, ok := splitKV(trimmed)
			if !ok {
				return nil, fmt.Errorf("line %d: invalid env entry %q", lineNum, trimmed)
			}
			if cur.Env == nil {
				cur.Env = make(map[string]string)
			}
			cur.Env[k] = unquoteYAML(v)
			continue
		}

		inEnv = false
		inListKey = ""
		if err := applyNodeField(cur, trimmed, lineNum, &inEnv, &inListKey); err != nil {
			return nil, err
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}
	flushNode()
	return m, nil
}

func applyNodeField(node *NodeSpec, expr string, lineNum int, inEnv *bool, inListKey *string) error {
	k, v, ok := splitKV(expr)
	if !ok {
		return fmt.Errorf("line %d: expected key: value in node definition, got %q", lineNum, expr)
	}
	switch k {
	case "name":
		node.Name = unquoteYAML(v)
	case "role":
		node.Role = NormalizeRole(unquoteYAML(v))
	case "cmd":
		node.Cmd = unquoteYAML(v)
	case "service_addr":
		node.ServiceAddr = unquoteYAML(v)
	case "client_addr":
		node.ClientAddr = unquoteYAML(v)
	case "health_addr":
		node.HealthAddr = unquoteYAML(v)
	case "node_id":
		if v != "" {
			id, err := strconv.ParseUint(unquoteYAML(v), 10, 64)
			if err != nil {
				return fmt.Errorf("line %d: invalid node_id %q: %w", lineNum, v, err)
			}
			node.NodeID = id
		}
	case "depends_on":
		if v == "" {
			*inListKey = "depends_on"
		} else {
			items, err := parseInlineList(v)
			if err != nil {
				return fmt.Errorf("line %d: invalid depends_on: %w", lineNum, err)
			}
			node.DependsOn = items
		}
	case "args":
		if v == "" {
			*inListKey = "args"
		} else {
			items, err := parseInlineList(v)
			if err != nil {
				return fmt.Errorf("line %d: invalid args: %w", lineNum, err)
			}
			node.Args = items
		}
	case "env":
		if v != "" && v != "{}" {
			return fmt.Errorf("line %d: env must be a mapping", lineNum)
		}
		*inEnv = true
	default:
		return fmt.Errorf("line %d: unknown node field %q", lineNum, k)
	}
	return nil
}

// MarshalManifest serializes m into clean, canonical nano.yaml bytes.
func MarshalManifest(m *Manifest) []byte {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "name: %s\n", formatYAMLScalar(m.Name))
	fmt.Fprintf(&buf, "module: %s\n", formatYAMLScalar(m.Module))
	fmt.Fprintf(&buf, "mode: %s\n", formatYAMLScalar(m.Mode))
	fmt.Fprintf(&buf, "serializer: %s\n", formatYAMLScalar(m.Serializer))
	buf.WriteString("\nnodes:\n")
	for _, n := range m.Nodes {
		fmt.Fprintf(&buf, "  - name: %s\n", formatYAMLScalar(n.Name))
		fmt.Fprintf(&buf, "    role: %s\n", formatYAMLScalar(NormalizeRole(n.Role)))
		fmt.Fprintf(&buf, "    cmd: %s\n", formatYAMLScalar(n.Cmd))
		if len(n.DependsOn) > 0 {
			fmt.Fprintf(&buf, "    depends_on: [%s]\n", strings.Join(n.DependsOn, ", "))
		}
		if n.NodeID > 0 {
			fmt.Fprintf(&buf, "    node_id: %d\n", n.NodeID)
		}
		if n.ServiceAddr != "" {
			fmt.Fprintf(&buf, "    service_addr: %s\n", formatYAMLScalar(n.ServiceAddr))
		}
		if n.ClientAddr != "" {
			fmt.Fprintf(&buf, "    client_addr: %s\n", formatYAMLScalar(n.ClientAddr))
		}
		if n.HealthAddr != "" {
			fmt.Fprintf(&buf, "    health_addr: %s\n", formatYAMLScalar(n.HealthAddr))
		}
		if len(n.Args) > 0 {
			quoted := make([]string, len(n.Args))
			for i, a := range n.Args {
				quoted[i] = formatYAMLScalar(a)
			}
			fmt.Fprintf(&buf, "    args: [%s]\n", strings.Join(quoted, ", "))
		}
		if len(n.Env) > 0 {
			buf.WriteString("    env:\n")
			keys := make([]string, 0, len(n.Env))
			for k := range n.Env {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				fmt.Fprintf(&buf, "      %s: %s\n", k, formatYAMLScalar(n.Env[k]))
			}
		}
	}
	return buf.Bytes()
}

// Validate checks manifest schema, unique names, unique gate node_ids,
// non-conflicting bind addresses, and acyclic depends_on ordering.
func (m *Manifest) Validate() error {
	if strings.TrimSpace(m.Name) == "" {
		return errors.New("manifest name is required")
	}
	if m.Mode != RoleStandalone && m.Mode != "cluster" {
		return fmt.Errorf("invalid mode %q (want %q or %q)", m.Mode, RoleStandalone, "cluster")
	}
	if m.Serializer != "json" && m.Serializer != "protobuf" {
		return fmt.Errorf("invalid serializer %q (want \"json\" or \"protobuf\")", m.Serializer)
	}
	if len(m.Nodes) == 0 {
		return errors.New("manifest must define at least one node")
	}

	names := make(map[string]struct{}, len(m.Nodes))
	gateNodeIDs := make(map[uint64]string)
	boundAddrs := make(map[string]string)

	for i := range m.Nodes {
		n := &m.Nodes[i]
		n.Role = NormalizeRole(n.Role)
		if strings.TrimSpace(n.Name) == "" {
			return fmt.Errorf("node[%d]: name is required", i)
		}
		if _, dup := names[n.Name]; dup {
			return fmt.Errorf("duplicate node name %q", n.Name)
		}
		names[n.Name] = struct{}{}

		if !IsValidRole(n.Role) {
			return fmt.Errorf("node %q: invalid role %q (want standalone, coordinator, gate, or backend)", n.Name, n.Role)
		}
		if strings.TrimSpace(n.Cmd) == "" {
			return fmt.Errorf("node %q: cmd is required", n.Name)
		}

		if n.Role == RoleGate && n.NodeID > 0 {
			if prev, dup := gateNodeIDs[n.NodeID]; dup {
				return fmt.Errorf("duplicate gate node_id %d on nodes %q and %q", n.NodeID, prev, n.Name)
			}
			gateNodeIDs[n.NodeID] = n.Name
		}

		for _, addrField := range []struct {
			kind string
			val  string
		}{
			{"service_addr", n.ServiceAddr},
			{"client_addr", n.ClientAddr},
			{"health_addr", n.HealthAddr},
		} {
			if addrField.val == "" {
				continue
			}
			norm := normalizeAddrKey(addrField.val)
			if prev, conflict := boundAddrs[norm]; conflict {
				return fmt.Errorf("address conflict on %s (%s on %q collides with %s)", addrField.val, addrField.kind, n.Name, prev)
			}
			boundAddrs[norm] = fmt.Sprintf("%s on %q", addrField.kind, n.Name)
		}
	}

	_, err := m.StartupOrder()
	return err
}

// StartupOrder returns nodes sorted in deterministic topological order so every
// dependency starts before the nodes that depend on it.
func (m *Manifest) StartupOrder() ([]NodeSpec, error) {
	byName := make(map[string]NodeSpec, len(m.Nodes))
	inDegree := make(map[string]int, len(m.Nodes))
	dependents := make(map[string][]string, len(m.Nodes))
	orderIndex := make(map[string]int, len(m.Nodes))

	for i, n := range m.Nodes {
		byName[n.Name] = n
		inDegree[n.Name] = 0
		orderIndex[n.Name] = i
	}

	for _, n := range m.Nodes {
		for _, dep := range n.DependsOn {
			if dep == n.Name {
				return nil, fmt.Errorf("node %q cannot depend on itself", n.Name)
			}
			if _, ok := byName[dep]; !ok {
				return nil, fmt.Errorf("node %q depends on unknown node %q", n.Name, dep)
			}
			inDegree[n.Name]++
			dependents[dep] = append(dependents[dep], n.Name)
		}
	}

	var queue []string
	for _, n := range m.Nodes {
		if inDegree[n.Name] == 0 {
			queue = append(queue, n.Name)
		}
	}

	var result []NodeSpec
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		result = append(result, byName[cur])

		nexts := dependents[cur]
		slices.SortFunc(nexts, func(a, b string) int {
			return orderIndex[a] - orderIndex[b]
		})
		for _, nxt := range nexts {
			inDegree[nxt]--
			if inDegree[nxt] == 0 {
				queue = append(queue, nxt)
			}
		}
	}

	if len(result) != len(m.Nodes) {
		return nil, errors.New("cyclic depends_on graph detected in nano.yaml")
	}
	return result, nil
}

// ShutdownOrder returns nodes in graceful shutdown order:
// gates/standalone first (drain client traffic), then backends, then coordinators.
func (m *Manifest) ShutdownOrder() ([]NodeSpec, error) {
	startup, err := m.StartupOrder()
	if err != nil {
		return nil, err
	}
	// Reverse topological order as tie-breaker, prioritized by role tier.
	slices.Reverse(startup)
	roleRank := func(role string) int {
		switch NormalizeRole(role) {
		case RoleGate, RoleStandalone:
			return 0
		case RoleBackend:
			return 1
		case RoleCoordinator:
			return 2
		default:
			return 1
		}
	}
	sort.SliceStable(startup, func(i, j int) bool {
		return roleRank(startup[i].Role) < roleRank(startup[j].Role)
	})
	return startup, nil
}

// CoordinatorAddr returns the service_addr of the first coordinator node, or "".
func (m *Manifest) CoordinatorAddr() string {
	for _, n := range m.Nodes {
		if NormalizeRole(n.Role) == RoleCoordinator && n.ServiceAddr != "" {
			return n.ServiceAddr
		}
	}
	return ""
}

// NextGateNodeID returns the next unused positive Snowflake node_id for a gate.
func (m *Manifest) NextGateNodeID() uint64 {
	var maxID uint64
	for _, n := range m.Nodes {
		if NormalizeRole(n.Role) == RoleGate && n.NodeID > maxID {
			maxID = n.NodeID
		}
	}
	return maxID + 1
}

// NextAvailablePort finds the smallest TCP port >= startPort not already used
// by any node in the manifest.
func (m *Manifest) NextAvailablePort(startPort int) int {
	used := make(map[int]struct{})
	addPort := func(addr string) {
		if addr == "" {
			return
		}
		_, portStr, err := net.SplitHostPort(addr)
		if err != nil {
			return
		}
		if p, err := strconv.Atoi(portStr); err == nil {
			used[p] = struct{}{}
		}
	}
	for _, n := range m.Nodes {
		addPort(n.ServiceAddr)
		addPort(n.ClientAddr)
		addPort(n.HealthAddr)
	}
	port := startPort
	for {
		if _, exists := used[port]; !exists {
			return port
		}
		port++
	}
}

func normalizeAddrKey(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return strings.TrimSpace(addr)
	}
	if host == "" || host == "0.0.0.0" || host == "::" || host == "localhost" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

func stripYAMLComment(line string) string {
	inSingle := false
	inDouble := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case '#':
			if !inSingle && !inDouble && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t') {
				return line[:i]
			}
		}
	}
	return line
}

func countLeadingSpaces(s string) int {
	n := 0
	for n < len(s) && s[n] == ' ' {
		n++
	}
	return n
}

func splitKV(s string) (key, val string, ok bool) {
	idx := strings.IndexByte(s, ':')
	if idx <= 0 {
		return "", "", false
	}
	return strings.TrimSpace(s[:idx]), strings.TrimSpace(s[idx+1:]), true
}

func unquoteYAML(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func parseInlineList(s string) ([]string, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "[") || !strings.HasSuffix(s, "]") {
		return nil, fmt.Errorf("expected [...] list, got %q", s)
	}
	inner := strings.TrimSpace(s[1 : len(s)-1])
	if inner == "" {
		return nil, nil
	}
	parts := strings.Split(inner, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		item := unquoteYAML(p)
		if item != "" {
			out = append(out, item)
		}
	}
	return out, nil
}

func formatYAMLScalar(s string) string {
	if s == "" {
		return `""`
	}
	if strings.ContainsAny(s, ":#[]{}\"'") && !strings.Contains(s, "://") {
		// Quote strings containing YAML structural characters (except host:port).
		if _, _, err := net.SplitHostPort(s); err == nil {
			return s
		}
		return strconv.Quote(s)
	}
	if strings.ContainsAny(s, " \t") {
		return strconv.Quote(s)
	}
	return s
}
