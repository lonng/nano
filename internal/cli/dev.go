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
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nano-ecosystem/nano/internal/devcert"
	"github.com/spf13/cobra"
)

var nodeColorPalette = []string{
	"\033[36m", // cyan
	"\033[32m", // green
	"\033[33m", // yellow
	"\033[35m", // magenta
	"\033[34m", // blue
	"\033[96m", // bright cyan
}

const ansiReset = "\033[0m"

type devOptions struct {
	mtls, reset  bool
	noWatch      bool
	onlyRaw      string
	docker       bool
	poll         time.Duration
	readyTimeout time.Duration
	noColor      bool
}

func (a *App) newDevCmd() *cobra.Command {
	var opts devOptions

	cmd := &cobra.Command{
		Use:   "dev",
		Short: "Run the local Nano topology defined in nano.yaml with hot reload",
		Long: "Build and run all nodes declared in nano.yaml in topological depends_on order,\n" +
			"waiting for each node's /readyz endpoint before starting dependents. Watches\n" +
			"Go source files and nano.yaml for changes to rebuild and restart automatically.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// An omitted selector runs every node. An explicit empty list
			// must never widen a requested subset to the full topology.
			if cmd.Flags().Changed("only") && strings.TrimSpace(strings.ReplaceAll(opts.onlyRaw, ",", "")) == "" {
				return usageErrorf("nano dev: --only requires at least one node")
			}
			ctx := cmd.Context()
			if ctx == nil || ctx == context.Background() {
				var stop context.CancelFunc
				ctx, stop = devNotifyContext(context.Background())
				defer stop()
			}
			return a.executeDev(ctx, opts)
		},
	}

	cmd.Flags().BoolVar(&opts.noWatch, "no-watch", false, "Disable file watching and automatic rebuild/restart")
	cmd.Flags().StringVar(&opts.onlyRaw, "only", "", "Comma-separated subset of node names from nano.yaml to run")
	cmd.Flags().BoolVar(&opts.mtls, "mtls", false, "Generate local credentials and require cluster mTLS on every node")
	cmd.Flags().BoolVar(&opts.reset, "mtls-reset", false, "Issue a new development CA and node credentials (requires --mtls)")
	cmd.Flags().BoolVar(&opts.docker, "docker", false, "Delegate topology execution to docker compose up --build")
	cmd.Flags().DurationVar(&opts.poll, "poll", 500*time.Millisecond, "Polling interval for file watcher")
	cmd.Flags().DurationVar(&opts.readyTimeout, "ready-timeout", 30*time.Second, "Maximum time to wait for each node's /readyz probe")
	cmd.Flags().BoolVar(&opts.noColor, "no-color", false, "Disable ANSI colors on node log prefixes")
	return cmd
}

func (a *App) runDevContext(ctx context.Context, args []string) int {
	return a.RunContext(ctx, append([]string{"dev"}, args...))
}

func (a *App) executeDev(ctx context.Context, opts devOptions) error {
	if opts.reset && !opts.mtls {
		return usageErrorf("nano dev: --mtls-reset requires --mtls")
	}
	if opts.mtls && (opts.docker || opts.onlyRaw != "") {
		return usageErrorf("nano dev: --mtls cannot be combined with --docker or --only")
	}
	if opts.poll <= 0 {
		return usageErrorf("nano dev: --poll must be positive")
	}
	if opts.readyTimeout <= 0 {
		return usageErrorf("nano dev: --ready-timeout must be positive")
	}
	if os.Getenv("NO_COLOR") != "" {
		opts.noColor = true
	}

	manifestPath, err := FindManifest(a.WorkDir)
	if err != nil {
		return runtimeErrorf("nano dev: %v", err)
	}
	projectDir := filepath.Dir(manifestPath)

	if opts.docker {
		return a.runDevDocker(ctx, projectDir)
	}

	manifest, err := LoadManifest(manifestPath)
	if err != nil {
		return runtimeErrorf("nano dev: %v", err)
	}

	onlySet, err := parseOnlyFilter(opts.onlyRaw, manifest)
	if err != nil {
		return runtimeErrorf("nano dev: %v", err)
	}

	runner := &devRunner{
		app:          a,
		manifestPath: manifestPath,
		projectDir:   projectDir,
		onlySet:      onlySet,
		opts:         opts,
		running:      make(map[string]*runningNode),
	}

	if err := runner.run(ctx, manifest); err != nil {
		return runtimeErrorf("nano dev: %v", err)
	}
	return nil
}

func (a *App) runDevDocker(ctx context.Context, projectDir string) error {
	composeFile := ""
	for _, candidate := range []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"} {
		p := filepath.Join(projectDir, candidate)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			composeFile = p
			break
		}
	}
	if composeFile == "" {
		return runtimeErrorf("nano dev --docker: no docker-compose.yml or compose.yml found in %s", projectDir)
	}
	if _, err := exec.LookPath("docker"); err != nil {
		return runtimeErrorf("nano dev --docker: docker executable not found in PATH")
	}

	_, _ = fmt.Fprintf(a.Stdout, "[nano] starting Docker Compose topology (%s)...\n", filepath.Base(composeFile))
	cmd := exec.CommandContext(ctx, "docker", "compose", "-f", composeFile, "up", "--build")
	cmd.Dir = projectDir
	cmd.Stdout = a.Stdout
	cmd.Stderr = a.Stderr
	if err := cmd.Run(); err != nil && ctx.Err() == nil {
		return runtimeErrorf("nano dev --docker: %v", err)
	}
	return nil
}

func parseOnlyFilter(raw string, m *Manifest) (map[string]struct{}, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	known := make(map[string]struct{}, len(m.Nodes))
	for _, n := range m.Nodes {
		known[n.Name] = struct{}{}
	}
	selected := make(map[string]struct{})
	for _, part := range strings.Split(raw, ",") {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		if _, ok := known[name]; !ok {
			return nil, fmt.Errorf("unknown node %q in --only", name)
		}
		selected[name] = struct{}{}
	}
	if len(selected) == 0 {
		return nil, errors.New("--only requires at least one node")
	}
	return selected, nil
}

type runningNode struct {
	spec   NodeSpec
	cmd    *exec.Cmd
	done   chan error
	exited chan struct{}
	stdout *prefixedLineWriter
	stderr *prefixedLineWriter
}

type devRunner struct {
	files        map[string]devcert.Files
	app          *App
	manifestPath string
	projectDir   string
	onlySet      map[string]struct{}
	opts         devOptions

	outMu   sync.Mutex
	running map[string]*runningNode
}

func (r *devRunner) logf(format string, args ...any) {
	r.outMu.Lock()
	defer r.outMu.Unlock()
	_, _ = fmt.Fprintf(r.app.Stdout, "[nano] "+format+"\n", args...)
}

func (r *devRunner) filterNodes(nodes []NodeSpec) []NodeSpec {
	if len(r.onlySet) == 0 {
		return nodes
	}
	out := make([]NodeSpec, 0, len(nodes))
	for _, n := range nodes {
		if _, ok := r.onlySet[n.Name]; ok {
			out = append(out, n)
		}
	}
	return out
}

func (r *devRunner) run(ctx context.Context, manifest *Manifest) error {
	defer r.stopAll(manifest)

	if err := r.startTopology(ctx, manifest); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}

	if r.opts.noWatch {
		<-ctx.Done()
		r.logf("shutting down topology...")
		return nil
	}

	r.logf("watching %s for changes (poll=%s)...", r.projectDir, r.opts.poll)
	prevSnap, err := snapshotProjectFiles(r.projectDir)
	if err != nil {
		return err
	}

	ticker := time.NewTicker(r.opts.poll)
	defer ticker.Stop()

	debounce := min(300*time.Millisecond, r.opts.poll*2)

	for {
		select {
		case <-ctx.Done():
			r.logf("shutting down topology...")
			return nil
		case <-ticker.C:
			currSnap, snapErr := snapshotProjectFiles(r.projectDir)
			if snapErr != nil {
				continue
			}
			changed := diffSnapshots(prevSnap, currSnap)
			if len(changed) == 0 {
				continue
			}
			// Wait for rapid consecutive editor writes to settle.
			settled, ok := waitForDebounce(ctx, r.projectDir, currSnap, debounce)
			if !ok {
				r.logf("shutting down topology...")
				return nil
			}
			prevSnap = settled

			r.logf("change detected (%s); rebuilding and restarting...", strings.Join(changed, ", "))
			reloadedManifest, loadErr := LoadManifest(r.manifestPath)
			if loadErr != nil {
				r.logf("manifest reload failed (waiting for next change): %v", loadErr)
				continue
			}
			if r.onlySet != nil {
				if _, err := parseOnlyFilter(r.opts.onlyRaw, reloadedManifest); err != nil {
					r.logf("filter error after manifest reload (waiting for next change): %v", err)
					continue
				}
			}

			r.stopAll(manifest)
			manifest = reloadedManifest
			if startErr := r.startTopology(ctx, manifest); startErr != nil {
				if ctx.Err() != nil {
					return nil
				}
				r.logf("reload failed (waiting for next change): %v", startErr)
				r.stopAll(manifest)
				continue
			}
			r.logf("topology reloaded successfully")
		}
	}
}

func (r *devRunner) startTopology(ctx context.Context, manifest *Manifest) error {
	ordered, err := manifest.StartupOrder()
	if err != nil {
		return err
	}
	nodes := r.filterNodes(ordered)
	if len(nodes) == 0 {
		return errors.New("no nodes selected to run")
	}

	if r.opts.mtls {
		if err := r.prepareMTLS(manifest); err != nil {
			return err
		}
	}
	binDir := filepath.Join(r.projectDir, ".nano", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return fmt.Errorf("create build cache directory: %w", err)
	}

	// Build all selected binaries first so compilation errors fail fast before starting nodes.
	binPaths := make(map[string]string, len(nodes))
	for _, n := range nodes {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		binName := n.Name
		if runtime.GOOS == "windows" {
			binName += ".exe"
		}
		binPath := filepath.Join(binDir, binName)
		r.logf("building %s (%s)...", n.Name, n.Cmd)
		if err := r.buildNode(ctx, n.Cmd, binPath); err != nil {
			return fmt.Errorf("build node %q: %w", n.Name, err)
		}
		binPaths[n.Name] = binPath
	}

	seedAddr := manifest.SeedAddr()
	for idx, n := range nodes {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		color := ""
		if !r.opts.noColor {
			color = nodeColorPalette[idx%len(nodeColorPalette)]
		}
		rn, err := r.launchNode(n, binPaths[n.Name], seedAddr, color)
		if err != nil {
			return fmt.Errorf("start node %q: %w", n.Name, err)
		}
		r.running[n.Name] = rn

		if n.HealthAddr != "" {
			r.logf("waiting for %s /readyz (%s)...", n.Name, n.HealthAddr)
			if err := waitForReady(ctx, n.HealthAddr, r.opts.readyTimeout, rn.done); err != nil {
				return fmt.Errorf("node %q failed readiness check: %w", n.Name, err)
			}
			if r.opts.mtls {
				if err := checkMTLS(ctx, n); err != nil {
					return err
				}
			}
			r.logf("node %s is ready", n.Name)
		} else {
			r.logf("started node %s (role=%s)", n.Name, n.Role)
		}
	}

	r.logf("all %d node(s) running", len(nodes))
	return nil
}

func (r *devRunner) buildNode(ctx context.Context, cmdPkg, outPath string) error {
	cmd := exec.CommandContext(ctx, "go", "build", "-o", outPath, cmdPkg)
	cmd.Dir = r.projectDir
	var combined bytes.Buffer
	cmd.Stdout = &combined
	cmd.Stderr = &combined
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(combined.String())
		if msg != "" {
			return fmt.Errorf("%w\n%s", err, msg)
		}
		return err
	}
	return nil
}

func (r *devRunner) launchNode(n NodeSpec, binPath, seedAddr, color string) (*runningNode, error) {
	cmd := exec.Command(binPath, n.Args...)
	cmd.Dir = r.projectDir
	configureProcess(cmd)

	env := os.Environ()
	env = append(env,
		"NANO_NODE_NAME="+n.Name,
		"NANO_NODE_ROLE="+n.Role,
		"NANO_LABEL="+n.Name,
	)
	if n.ServiceAddr != "" {
		env = append(env, "NANO_SERVICE_ADDR="+n.ServiceAddr)
	}
	if n.ClientAddr != "" {
		env = append(env, "NANO_CLIENT_ADDR="+n.ClientAddr)
	}
	if n.HealthAddr != "" {
		env = append(env, "NANO_HEALTH_ADDR="+n.HealthAddr)
	}
	if n.NodeID > 0 {
		env = append(env, "NANO_NODE_ID="+strconv.FormatUint(n.NodeID, 10))
	}
	if seedAddr != "" {
		env = append(env, "NANO_SEED_ADDR="+seedAddr)
	}
	// Apply explicit node env overrides last so user config takes precedence.
	if len(n.Env) > 0 {
		keys := make([]string, 0, len(n.Env))
		for k := range n.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			env = append(env, k+"="+n.Env[k])
		}
	}
	if r.opts.mtls {
		f := r.files[n.Name]
		cmd.Args = append(cmd.Args, "-nano-mtls")
		env = append(env, "NANO_CLUSTER_CA_FILE="+f.CA, "NANO_CLUSTER_CERT_FILE="+f.Cert, "NANO_CLUSTER_KEY_FILE="+f.Key)
	}
	cmd.Env = env

	prefix := fmt.Sprintf("[%s] ", n.Name)
	if color != "" {
		prefix = fmt.Sprintf("%s[%s]%s ", color, n.Name, ansiReset)
	}

	stdoutWriter := newPrefixedLineWriter(r.app.Stdout, &r.outMu, prefix)
	stderrWriter := newPrefixedLineWriter(r.app.Stdout, &r.outMu, prefix)
	cmd.Stdout = stdoutWriter
	cmd.Stderr = stderrWriter

	if err := cmd.Start(); err != nil {
		return nil, err
	}

	done := make(chan error, 1)
	exited := make(chan struct{})
	go func() {
		err := cmd.Wait()
		stdoutWriter.Flush()
		stderrWriter.Flush()
		done <- err
		close(done)
		close(exited)
	}()

	return &runningNode{
		spec:   n,
		cmd:    cmd,
		done:   done,
		exited: exited,
		stdout: stdoutWriter,
		stderr: stderrWriter,
	}, nil
}

func (r *devRunner) stopAll(manifest *Manifest) {
	if len(r.running) == 0 {
		return
	}

	var order []NodeSpec
	if manifest != nil {
		if shut, err := manifest.ShutdownOrder(); err == nil {
			order = shut
		}
	}

	stopped := make(map[string]struct{}, len(r.running))
	for _, n := range order {
		rn, ok := r.running[n.Name]
		if !ok {
			continue
		}
		r.logf("stopping %s...", n.Name)
		stopProcess(rn.cmd, rn.exited, 5*time.Second)
		stopped[n.Name] = struct{}{}
	}
	// Stop any remaining running nodes not listed in the latest manifest.
	for name, rn := range r.running {
		if _, ok := stopped[name]; ok {
			continue
		}
		r.logf("stopping %s...", name)
		stopProcess(rn.cmd, rn.exited, 5*time.Second)
	}
	clear(r.running)
}

func waitForReady(ctx context.Context, healthAddr string, timeout time.Duration, procDone <-chan error) error {
	url := "http://" + normalizeProbeAddr(healthAddr) + "/readyz"
	client := &http.Client{Timeout: 1 * time.Second}

	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	probe := func() bool {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return false
		}
		resp, err := client.Do(req)
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}

	if probe() {
		return nil
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-procDone:
			if err != nil {
				return fmt.Errorf("process exited before ready: %w", err)
			}
			return errors.New("process exited with status 0 before ready")
		case <-deadline.C:
			return fmt.Errorf("timed out after %s waiting for %s", timeout, url)
		case <-ticker.C:
			if probe() {
				return nil
			}
		}
	}
}

func normalizeProbeAddr(addr string) string {
	addr = strings.TrimSpace(addr)
	addr = strings.TrimPrefix(addr, "http://")
	addr = strings.TrimPrefix(addr, "https://")
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

type fileStamp struct {
	modTime int64
	size    int64
}

func snapshotProjectFiles(root string) (map[string]fileStamp, error) {
	snap := make(map[string]fileStamp)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			switch name {
			case ".git", ".nano", "node_modules", "dist", "vendor", "bin":
				return filepath.SkipDir
			}
			return nil
		}
		if !isWatchedFile(name) {
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			rel = path
		}
		snap[rel] = fileStamp{
			modTime: info.ModTime().UnixNano(),
			size:    info.Size(),
		}
		return nil
	})
	return snap, err
}

func isWatchedFile(name string) bool {
	if name == ManifestFilename || name == "go.mod" || name == "go.sum" {
		return true
	}
	return strings.HasSuffix(name, ".go")
}

func diffSnapshots(prev, curr map[string]fileStamp) []string {
	var changed []string
	for k, v := range curr {
		if pv, ok := prev[k]; !ok || pv != v {
			changed = append(changed, k)
		}
	}
	for k := range prev {
		if _, ok := curr[k]; !ok {
			changed = append(changed, k)
		}
	}
	sort.Strings(changed)
	if len(changed) > 3 {
		return append(changed[:3], fmt.Sprintf("+%d more", len(changed)-3))
	}
	return changed
}

func waitForDebounce(ctx context.Context, root string, latest map[string]fileStamp, debounce time.Duration) (map[string]fileStamp, bool) {
	for {
		timer := time.NewTimer(debounce)
		select {
		case <-ctx.Done():
			timer.Stop()
			return latest, false
		case <-timer.C:
		}
		next, err := snapshotProjectFiles(root)
		if err != nil {
			return latest, true
		}
		if len(diffSnapshots(latest, next)) == 0 {
			return next, true
		}
		latest = next
	}
}

// prefixedLineWriter buffers incoming bytes into lines and emits each line
// with a consistent node prefix under a shared mutex.
type prefixedLineWriter struct {
	dst    io.Writer
	outMu  *sync.Mutex
	prefix string

	bufMu sync.Mutex
	buf   bytes.Buffer
}

func newPrefixedLineWriter(dst io.Writer, outMu *sync.Mutex, prefix string) *prefixedLineWriter {
	return &prefixedLineWriter{
		dst:    dst,
		outMu:  outMu,
		prefix: prefix,
	}
}

func (w *prefixedLineWriter) Write(p []byte) (int, error) {
	w.bufMu.Lock()
	defer w.bufMu.Unlock()

	n := len(p)
	for len(p) > 0 {
		idx := bytes.IndexByte(p, '\n')
		if idx < 0 {
			w.buf.Write(p)
			break
		}
		w.buf.Write(p[:idx])
		w.emitLineLocked(w.buf.String())
		w.buf.Reset()
		p = p[idx+1:]
	}
	return n, nil
}

func (w *prefixedLineWriter) Flush() {
	w.bufMu.Lock()
	defer w.bufMu.Unlock()
	if w.buf.Len() > 0 {
		w.emitLineLocked(w.buf.String())
		w.buf.Reset()
	}
}

func (w *prefixedLineWriter) emitLineLocked(line string) {
	line = strings.TrimRight(line, "\r")
	w.outMu.Lock()
	defer w.outMu.Unlock()
	_, _ = fmt.Fprintf(w.dst, "%s%s\n", w.prefix, line)
}
