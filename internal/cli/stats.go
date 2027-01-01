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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
)

// nodeStatsSnapshot mirrors cluster.StatsSnapshot JSON fields without pulling
// gRPC/protobuf runtime dependencies into the CLI binary.
type nodeStatsSnapshot struct {
	ServiceAddr         string   `json:"serviceAddr"`
	Label               string   `json:"label,omitempty"`
	Role                string   `json:"role,omitempty"`
	Ready               bool     `json:"ready"`
	Connections         int64    `json:"connections"`
	ActiveSessions      int      `json:"activeSessions"`
	SchedulerQueueDepth int      `json:"schedulerQueueDepth"`
	LocalServices       []string `json:"localServices"`
	RemoteServices      []string `json:"remoteServices"`
	ClusterMembers      int      `json:"clusterMembers"`
}

type statsTarget struct {
	Name string
	Role string
	Addr string
}

// NodeStatsReport describes the live diagnostic status of a single Nano node.
type NodeStatsReport struct {
	Node                string   `json:"node"`
	Role                string   `json:"role,omitempty"`
	HealthAddr          string   `json:"health_addr"`
	ServiceAddr         string   `json:"service_addr,omitempty"`
	Healthy             bool     `json:"healthy"`
	Ready               bool     `json:"ready"`
	Status              string   `json:"status"`
	Connections         int64    `json:"connections"`
	ActiveSessions      int      `json:"active_sessions"`
	SchedulerQueueDepth int      `json:"scheduler_queue_depth"`
	ClusterMembers      int      `json:"cluster_members"`
	LocalServices       []string `json:"local_services,omitempty"`
	RemoteServices      []string `json:"remote_services,omitempty"`
	LatencyMs           int64    `json:"latency_ms"`
	Error               string   `json:"error,omitempty"`
}

// StatsReport is the JSON payload emitted by nano stats --json.
type StatsReport struct {
	Timestamp string            `json:"timestamp"`
	Nodes     []NodeStatsReport `json:"nodes"`
}

func (a *App) newStatsCmd() *cobra.Command {
	var (
		watchInterval time.Duration
		asJSON        bool
		timeout       time.Duration
	)

	cmd := &cobra.Command{
		Use:   "stats [health-addr...]",
		Short: "Inspect live /healthz, /readyz, and /stats across Nano nodes",
		Long: "Inspect live /healthz, /readyz, and /stats diagnostics for Nano nodes.\n" +
			"When no addresses are specified, targets are discovered from nano.yaml.",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if ctx == nil || ctx == context.Background() {
				var stop context.CancelFunc
				ctx, stop = devNotifyContext(context.Background())
				defer stop()
			}
			return a.executeStats(ctx, args, watchInterval, asJSON, timeout)
		},
	}

	cmd.Flags().DurationVarP(&watchInterval, "watch", "w", 0, "Continuously poll at the given interval (e.g. 1s, 2s)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Emit structured JSON output (NDJSON when combined with --watch)")
	cmd.Flags().DurationVar(&timeout, "timeout", 3*time.Second, "Per-node HTTP request timeout")
	return cmd
}

func (a *App) runStatsContext(ctx context.Context, args []string) int {
	return a.RunContext(ctx, append([]string{"stats"}, args...))
}

func (a *App) executeStats(ctx context.Context, posArgs []string, watchInterval time.Duration, asJSON bool, timeout time.Duration) error {
	if timeout <= 0 {
		return usageErrorf("nano stats: --timeout must be positive")
	}
	if watchInterval < 0 {
		return usageErrorf("nano stats: --watch must be >= 0")
	}

	targets, err := a.resolveStatsTargets(posArgs)
	if err != nil {
		return runtimeErrorf("nano stats: %v", err)
	}

	client := &http.Client{Timeout: timeout}

	renderOnce := func(isWatch bool, iteration int) bool {
		report := collectStatsReport(ctx, client, targets)
		if asJSON {
			if isWatch {
				enc := json.NewEncoder(a.Stdout)
				_ = enc.Encode(report)
			} else {
				enc := json.NewEncoder(a.Stdout)
				enc.SetIndent("", "  ")
				_ = enc.Encode(report)
			}
		} else {
			if isWatch {
				if iteration > 0 {
					_, _ = fmt.Fprintln(a.Stdout)
				}
				_, _ = fmt.Fprintf(a.Stdout, "=== Nano Topology Stats (%s) ===\n", report.Timestamp)
			}
			renderStatsTable(a.Stdout, report.Nodes)
		}

		allReady := true
		for _, n := range report.Nodes {
			if !n.Healthy || !n.Ready {
				allReady = false
				break
			}
		}
		return allReady
	}

	if watchInterval == 0 {
		if renderOnce(false, 0) {
			return nil
		}
		return silentExit(1)
	}

	renderOnce(true, 0)
	ticker := time.NewTicker(watchInterval)
	defer ticker.Stop()

	iter := 1
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			renderOnce(true, iter)
			iter++
		}
	}
}

func (a *App) resolveStatsTargets(posArgs []string) ([]statsTarget, error) {
	if len(posArgs) > 0 {
		targets := make([]statsTarget, 0, len(posArgs))
		for i, raw := range posArgs {
			addr := strings.TrimSpace(raw)
			if addr == "" {
				continue
			}
			targets = append(targets, statsTarget{
				Name: fmt.Sprintf("node-%d", i+1),
				Role: "-",
				Addr: addr,
			})
		}
		if len(targets) == 0 {
			return nil, errors.New("no valid health addresses provided")
		}
		return targets, nil
	}

	manifestPath, err := FindManifest(a.WorkDir)
	if err != nil {
		return nil, fmt.Errorf("%w (or pass explicit health addresses, e.g. nano stats 127.0.0.1:18080)", err)
	}
	manifest, err := LoadManifest(manifestPath)
	if err != nil {
		return nil, err
	}

	var targets []statsTarget
	for _, n := range manifest.Nodes {
		if strings.TrimSpace(n.HealthAddr) == "" {
			continue
		}
		targets = append(targets, statsTarget{
			Name: n.Name,
			Role: n.Role,
			Addr: n.HealthAddr,
		})
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("no nodes in %s define health_addr", manifestPath)
	}
	return targets, nil
}

func collectStatsReport(ctx context.Context, client *http.Client, targets []statsTarget) StatsReport {
	reports := make([]NodeStatsReport, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Add(1)
		go func(idx int, target statsTarget) {
			defer wg.Done()
			reports[idx] = probeNodeStats(ctx, client, target)
		}(i, t)
	}
	wg.Wait()

	return StatsReport{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Nodes:     reports,
	}
}

func probeNodeStats(ctx context.Context, client *http.Client, target statsTarget) NodeStatsReport {
	baseURL := normalizeStatsBaseURL(target.Addr)
	report := NodeStatsReport{
		Node:       target.Name,
		Role:       target.Role,
		HealthAddr: target.Addr,
		Status:     "unreachable",
	}

	start := time.Now()
	healthCode, err := probeHTTPStatus(ctx, client, baseURL+"/healthz")
	if err != nil {
		report.LatencyMs = time.Since(start).Milliseconds()
		report.Error = err.Error()
		return report
	}
	report.Healthy = healthCode == http.StatusOK

	readyCode, err := probeHTTPStatus(ctx, client, baseURL+"/readyz")
	if err != nil {
		report.LatencyMs = time.Since(start).Milliseconds()
		report.Status = "error"
		report.Error = err.Error()
		return report
	}
	report.Ready = readyCode == http.StatusOK

	snap, err := fetchStatsSnapshot(ctx, client, baseURL+"/stats")
	report.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		report.Status = "error"
		report.Error = err.Error()
		return report
	}

	if snap.Label != "" && strings.HasPrefix(target.Name, "node-") {
		report.Node = snap.Label
	}
	if snap.Role != "" && (report.Role == "" || report.Role == "-") {
		report.Role = snap.Role
	}
	report.ServiceAddr = snap.ServiceAddr
	report.Connections = snap.Connections
	report.ActiveSessions = snap.ActiveSessions
	report.SchedulerQueueDepth = snap.SchedulerQueueDepth
	report.ClusterMembers = snap.ClusterMembers
	report.LocalServices = snap.LocalServices
	report.RemoteServices = snap.RemoteServices

	switch {
	case !report.Healthy:
		report.Status = fmt.Sprintf("unhealthy(%d)", healthCode)
	case !report.Ready:
		report.Status = "not_ready"
	default:
		report.Status = "ready"
	}
	return report
}

func normalizeStatsBaseURL(addr string) string {
	trimmed := strings.TrimSpace(addr)
	trimmed = strings.TrimRight(trimmed, "/")
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return trimmed
	}
	return "http://" + normalizeProbeAddr(trimmed)
}

func probeHTTPStatus(ctx context.Context, client *http.Client, url string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, nil
}

func fetchStatsSnapshot(ctx context.Context, client *http.Client, url string) (*nodeStatsSnapshot, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("/stats returned HTTP %d", resp.StatusCode)
	}
	var snap nodeStatsSnapshot
	if err := json.NewDecoder(resp.Body).Decode(&snap); err != nil {
		return nil, fmt.Errorf("decode /stats: %w", err)
	}
	return &snap, nil
}

func renderStatsTable(w io.Writer, nodes []NodeStatsReport) {
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "NODE\tROLE\tADDR\tSTATUS\tCONNS\tSESSIONS\tQUEUE\tMEMBERS\tSERVICES")
	var errs []string
	for _, n := range nodes {
		role := n.Role
		if role == "" {
			role = "-"
		}
		if n.Error != "" {
			_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t-\t-\t-\t-\t-\n",
				n.Node, role, n.HealthAddr, n.Status)
			errs = append(errs, fmt.Sprintf("  %s (%s): %s", n.Node, n.HealthAddr, n.Error))
			continue
		}
		services := "-"
		if len(n.LocalServices) > 0 {
			services = strings.Join(n.LocalServices, ",")
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d\t%d\t%d\t%d\t%s\n",
			n.Node,
			role,
			n.HealthAddr,
			n.Status,
			n.Connections,
			n.ActiveSessions,
			n.SchedulerQueueDepth,
			n.ClusterMembers,
			services,
		)
	}
	_ = tw.Flush()

	if len(errs) > 0 {
		_, _ = fmt.Fprintln(w, "\nErrors:")
		for _, e := range errs {
			_, _ = fmt.Fprintln(w, e)
		}
	}
}
