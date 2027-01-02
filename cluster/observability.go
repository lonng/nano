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

package cluster

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
)

// Metrics receives runtime lifecycle and latency notifications from a Nano
// node. Implement Metrics (or use MetricsHooks) to export telemetry to
// Prometheus, OpenTelemetry, or custom monitoring backends without adding
// mandatory dependencies to Nano.
type Metrics interface {
	OnConnectionOpened()
	OnConnectionClosed()
	OnHandlerCompleted(route string, duration time.Duration, err error)
	OnRPCCallCompleted(route string, duration time.Duration, err error)
}

// MetricsHooks is a convenient struct implementation of Metrics where any
// nil callback field is treated as a no-op.
type MetricsHooks struct {
	ConnectionOpened func()
	ConnectionClosed func()
	HandlerCompleted func(route string, duration time.Duration, err error)
	RPCCallCompleted func(route string, duration time.Duration, err error)
}

// OnConnectionOpened implements Metrics.
func (m *MetricsHooks) OnConnectionOpened() {
	if m != nil && m.ConnectionOpened != nil {
		m.ConnectionOpened()
	}
}

// OnConnectionClosed implements Metrics.
func (m *MetricsHooks) OnConnectionClosed() {
	if m != nil && m.ConnectionClosed != nil {
		m.ConnectionClosed()
	}
}

// OnHandlerCompleted implements Metrics.
func (m *MetricsHooks) OnHandlerCompleted(route string, duration time.Duration, err error) {
	if m != nil && m.HandlerCompleted != nil {
		m.HandlerCompleted(route, duration, err)
	}
}

// OnRPCCallCompleted implements Metrics.
func (m *MetricsHooks) OnRPCCallCompleted(route string, duration time.Duration, err error) {
	if m != nil && m.RPCCallCompleted != nil {
		m.RPCCallCompleted(route, duration, err)
	}
}

// StatsSnapshot captures point-in-time runtime diagnostics for a Node.
type StatsSnapshot struct {
	ServiceAddr         string   `json:"serviceAddr"`
	Label               string   `json:"label,omitempty"`
	Role                string   `json:"role"`
	ClusterMTLS         bool     `json:"clusterMTLS,omitempty"`
	Ready               bool     `json:"ready"`
	Connections         int64    `json:"connections"`
	ActiveSessions      int      `json:"activeSessions"`
	SchedulerQueueDepth int      `json:"schedulerQueueDepth"`
	LocalServices       []string `json:"localServices"`
	RemoteServices      []string `json:"remoteServices"`
	ClusterMembers      int      `json:"clusterMembers"`
}

// Stats returns a point-in-time runtime diagnostics snapshot for this node.
func (n *Node) Stats() StatsSnapshot {
	n.mu.RLock()
	activeSessions := len(n.sessions)
	n.mu.RUnlock()

	var localServices, remoteServices []string
	if n.handler != nil {
		localServices = n.handler.LocalService()
		remoteServices = n.handler.RemoteService()
	}

	var memberCount int
	if n.cluster != nil {
		n.cluster.mu.RLock()
		memberCount = len(n.cluster.members)
		n.cluster.mu.RUnlock()
	}

	return StatsSnapshot{
		ServiceAddr:         n.ServiceAddr,
		Label:               n.Label,
		Role:                n.Role(),
		Ready:               n.ready.Load(),
		ClusterMTLS:         n.rpcClient != nil && n.rpcClient.secure,
		Connections:         session.Connections.Count(),
		ActiveSessions:      activeSessions,
		SchedulerQueueDepth: scheduler.QueueLen(),
		LocalServices:       localServices,
		RemoteServices:      remoteServices,
		ClusterMembers:      memberCount,
	}
}

// HealthHandler returns an http.Handler exposing /healthz, /readyz, and /stats
// endpoints suitable for Kubernetes probes and lightweight diagnostics.
func (n *Node) HealthHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if !n.ready.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"not_ready"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ready"}`))
	})
	mux.HandleFunc("/stats", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(n.Stats())
	})
	return mux
}
