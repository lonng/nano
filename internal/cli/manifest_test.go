package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestManifestParseMarshalAndTopoSort(t *testing.T) {
	raw := `
# Cluster topology
name: arena-server
module: github.com/acme/arena
mode: cluster
serializer: protobuf

nodes:
  - name: room-1
    role: domain
    cmd: ./cmd/room
    depends_on: [seed]
    service_addr: 127.0.0.1:34562
    health_addr: 127.0.0.1:18082
    env:
      ROOM_SHARD: "1"

  - name: edge-1
    role: edge
    cmd: ./cmd/edge
    depends_on:
      - seed
      - room-1
    node_id: 1
    service_addr: 127.0.0.1:34561
    client_addr: 127.0.0.1:3250
    health_addr: 127.0.0.1:18081
    args: ["--debug"]

  - name: seed
    role: seed
    cmd: ./cmd/seed
    service_addr: 127.0.0.1:34560
    health_addr: 127.0.0.1:18080
`

	m, err := ParseManifest([]byte(raw))
	if err != nil {
		t.Fatalf("ParseManifest failed: %v", err)
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("Validate failed: %v", err)
	}

	if m.SeedAddr() != "127.0.0.1:34560" {
		t.Fatalf("SeedAddr() = %q, want 127.0.0.1:34560", m.SeedAddr())
	}
	if m.NextEdgeNodeID() != 2 {
		t.Fatalf("NextEdgeNodeID() = %d, want 2", m.NextEdgeNodeID())
	}
	if got := m.NextAvailablePort(34560); got != 34563 {
		t.Fatalf("NextAvailablePort(34560) = %d, want 34563", got)
	}

	startup, err := m.StartupOrder()
	if err != nil {
		t.Fatalf("StartupOrder failed: %v", err)
	}
	gotStart := []string{startup[0].Name, startup[1].Name, startup[2].Name}
	wantStart := []string{"seed", "room-1", "edge-1"}
	for i := range wantStart {
		if gotStart[i] != wantStart[i] {
			t.Fatalf("StartupOrder = %v, want %v", gotStart, wantStart)
		}
	}
	if startup[0].Role != RoleSeed {
		t.Fatalf("expected role %q, got %q", RoleSeed, startup[0].Role)
	}

	shutdown, err := m.ShutdownOrder()
	if err != nil {
		t.Fatalf("ShutdownOrder failed: %v", err)
	}
	if shutdown[0].Role != RoleEdge || shutdown[1].Role != RoleDomain || shutdown[2].Role != RoleSeed {
		t.Fatalf("unexpected ShutdownOrder roles: %+v", shutdown)
	}

	// Round-trip save & load
	path := filepath.Join(t.TempDir(), ManifestFilename)
	if err := SaveManifest(path, m); err != nil {
		t.Fatalf("SaveManifest failed: %v", err)
	}
	reloaded, err := LoadManifest(path)
	if err != nil {
		t.Fatalf("LoadManifest failed: %v", err)
	}
	if reloaded.Name != m.Name || len(reloaded.Nodes) != len(m.Nodes) {
		t.Fatalf("reloaded manifest mismatch: %+v", reloaded)
	}
	if reloaded.Nodes[0].Env["ROOM_SHARD"] != "1" {
		t.Fatalf("env lost in round-trip: %+v", reloaded.Nodes[0].Env)
	}
}

func TestManifestValidationErrors(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{
			name: "cycle detection",
			yaml: `
name: cyc
module: example.com/cyc
mode: cluster
serializer: json
nodes:
  - name: a
    role: domain
    cmd: ./cmd/a
    depends_on: [b]
  - name: b
    role: domain
    cmd: ./cmd/b
    depends_on: [a]
`,
			wantErr: "cyclic depends_on",
		},
		{
			name: "duplicate edge node_id",
			yaml: `
name: dup-id
module: example.com/dup
mode: cluster
serializer: json
nodes:
  - name: edge-1
    role: edge
    cmd: ./cmd/edge
    node_id: 1
    client_addr: 127.0.0.1:3250
  - name: edge-2
    role: edge
    cmd: ./cmd/edge
    node_id: 1
    client_addr: 127.0.0.1:3251
`,
			wantErr: "duplicate edge node_id",
		},
		{
			name: "port conflict",
			yaml: `
name: port-clash
module: example.com/clash
mode: cluster
serializer: json
nodes:
  - name: seed
    role: seed
    cmd: ./cmd/seed
    service_addr: 127.0.0.1:34560
  - name: room
    role: domain
    cmd: ./cmd/room
    service_addr: 127.0.0.1:34560
`,
			wantErr: "address conflict",
		},
		{
			name: "unknown dependency",
			yaml: `
name: missing-dep
module: example.com/dep
mode: cluster
serializer: json
nodes:
  - name: edge
    role: edge
    cmd: ./cmd/edge
    depends_on: [ghost]
`,
			wantErr: "unknown node",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, err := ParseManifest([]byte(tc.yaml))
			if err != nil {
				t.Fatalf("ParseManifest unexpected error: %v", err)
			}
			err = m.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Validate() error = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}
