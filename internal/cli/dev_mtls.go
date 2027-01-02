package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/internal/devcert"
)

// Older projects may still have a pre-mTLS Nano dependency. Keep normal
// builds working there, but never accept a secure launch on that runtime.
const clusterMTLSOption = `func(opt *cluster.Options) {
			if !*mtls {
				return
			}
			cfg, ok := any(opt).(interface{ SetClusterMTLS(string, string, string) })
			if !ok {
				log.Fatal("nano-mtls requires a Nano runtime with cluster mTLS support")
			}
			cfg.SetClusterMTLS(os.Getenv("NANO_CLUSTER_CA_FILE"), os.Getenv("NANO_CLUSTER_CERT_FILE"), os.Getenv("NANO_CLUSTER_KEY_FILE"))
		},`

func (r *devRunner) prepareMTLS(m *Manifest) error {
	if m.Mode != "cluster" || m.SeedAddr() == "" {
		return errors.New("--mtls requires a local cluster with one Seed")
	}
	for _, file := range []string{".gitignore", ".dockerignore"} {
		path := filepath.Join(r.projectDir, file)
		st, err := os.Lstat(path)
		if err != nil || !st.Mode().IsRegular() {
			return fmt.Errorf("--mtls requires a regular %s file", file)
		}
		data, err := os.ReadFile(path)
		lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
		if err != nil || !slices.Contains(lines, ".nano/") || slices.ContainsFunc(lines, func(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), "!") }) {
			return fmt.Errorf("--mtls requires .nano/ exclusion in %s without negations", file)
		}
	}
	base := filepath.Join(r.projectDir, ".nano", "bin")
	if s, err := os.Lstat(base); !os.IsNotExist(err) && (err != nil || !s.IsDir()) {
		return errors.New("unsafe .nano/bin directory")
	}
	hosts := make(map[string]string, len(m.Nodes))
	seeds := 0
	for _, n := range m.Nodes {
		if n.Role == RoleSeed {
			seeds++
		}
		if n.Role == RoleUnified || (n.Role == RoleEdge && n.ClientAddr == "") || n.ServiceAddr == "" || n.HealthAddr == "" || len(n.Args) != 0 || !filepath.IsLocal(n.Cmd) {
			return fmt.Errorf("--mtls needs local cluster commands, service and health addresses, and no argument overrides: %s", n.Name)
		}
		for k := range n.Env {
			if strings.HasPrefix(k, "NANO_") {
				return fmt.Errorf("--mtls does not allow NANO_* overrides on %s", n.Name)
			}
		}
		for _, addr := range []string{n.ClientAddr, n.HealthAddr, n.ServiceAddr} {
			if addr == "" {
				continue
			}
			host, port, err := net.SplitHostPort(addr)
			p, e := strconv.ParseUint(port, 10, 16)
			if err != nil || e != nil || p == 0 || !devcert.LocalHost(host) {
				return fmt.Errorf("--mtls requires explicit loopback addresses: %s", n.Name)
			}
		}
		if !filepath.IsLocal(n.Name) || filepath.Base(n.Name) != n.Name {
			return errors.New("unsafe build target")
		}
		if st, err := os.Lstat(filepath.Join(base, n.Name)); !os.IsNotExist(err) && (err != nil || !st.Mode().IsRegular()) {
			return errors.New("unsafe development binary path")
		}
		main, err := os.ReadFile(filepath.Join(r.projectDir, n.Cmd, "main.go"))
		if err != nil || !bytes.Contains(main, []byte(`flag.Bool("nano-mtls"`)) || !bytes.Contains(main, []byte("SetClusterMTLS(")) {
			return fmt.Errorf("upgrade %s to the mTLS cluster template before using --mtls", n.Name)
		}
		hosts[n.Name], _, _ = net.SplitHostPort(n.ServiceAddr)
	}
	if seeds != 1 {
		return errors.New("--mtls requires exactly one Seed")
	}
	files, err := devcert.Prepare(r.projectDir, hosts, r.opts.reset, time.Now())
	if err != nil {
		return err
	}
	r.files = files
	r.opts.reset = false
	return nil
}

// A legacy binary might report healthy even though its RPC server is
// plaintext. Require an explicit runtime signal for the intended node.
func checkMTLS(ctx context.Context, n NodeSpec) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+n.HealthAddr+"/stats", nil)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	var stats cluster.StatsSnapshot
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&stats) != nil || !stats.Ready || !stats.ClusterMTLS || stats.ServiceAddr != n.ServiceAddr || stats.Label != n.Name {
		return fmt.Errorf("node %s did not confirm cluster mTLS", n.Name)
	}
	return nil
}
