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
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/nanotest"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
)

func TestMetricsHooksConnectionsAndHandlers(t *testing.T) {
	var opened, closed, handlerCalls, handlerErrs atomic.Int64
	hooks := &MetricsHooks{
		ConnectionOpened: func() { opened.Add(1) },
		ConnectionClosed: func() { closed.Add(1) },
		HandlerCompleted: func(_ string, _ time.Duration, err error) {
			handlerCalls.Add(1)
			if err != nil {
				handlerErrs.Add(1)
			}
		},
	}

	node := &Node{sessions: make(map[int64]*session.Session)}
	h := NewHandler(node, nil)
	h.metrics = hooks
	if err := h.register(&ErrorTestComponent{}, []component.Option{
		component.WithName("obs"),
		component.WithSchedulerResolver(func(_ *session.Session) scheduler.Scheduler { return inlineScheduler{} }),
	}); err != nil {
		t.Fatal(err)
	}

	// Verify connection opened/closed hooks.
	c1, s1 := net.Pipe()
	done := make(chan struct{})
	go func() { h.handle(s1); close(done) }()
	waitForSingleSession(t, node)
	_ = c1.Close()
	<-done

	if opened.Load() != 1 || closed.Load() != 1 {
		t.Fatalf("connection metrics opened=%d closed=%d, want 1/1", opened.Load(), closed.Load())
	}

	// Verify handler latency & error hooks.
	sess, _ := nanotest.NewSession()

	h.localProcess(h.localHandlers["obs.OK"], 1, sess, &message.Message{Type: message.Request, ID: 1, Route: "obs.OK"})
	h.localProcess(h.localHandlers["obs.Fail"], 2, sess, &message.Message{Type: message.Request, ID: 2, Route: "obs.Fail"})

	if handlerCalls.Load() != 2 || handlerErrs.Load() != 1 {
		t.Fatalf("handler metrics calls=%d errs=%d, want 2/1", handlerCalls.Load(), handlerErrs.Load())
	}
}

func TestHealthAndStatsEndpoints(t *testing.T) {
	node := &Node{
		ServiceAddr: "127.0.0.1:4100",
		Options: Options{
			Label:      "edge-1",
			SeedAddr:   "127.0.0.1:24560",
			ClientAddr: "127.0.0.1:24590",
			Components: component.NewRegistry(),
		},
		sessions: make(map[int64]*session.Session),
	}
	node.handler = NewHandler(node, nil)
	if err := node.handler.register(&ErrorTestComponent{}, []component.Option{component.WithName("room")}); err != nil {
		t.Fatal(err)
	}
	node.storeSession(session.New(nil))

	handler := node.HealthHandler()

	// /healthz always returns 200 OK.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/healthz status = %d, want 200", rec.Code)
	}

	// /readyz returns 503 before node is marked ready.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("/readyz before ready = %d, want 503", rec.Code)
	}

	// /readyz returns 200 once ready.
	node.ready.Store(true)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/readyz after ready = %d, want 200", rec.Code)
	}

	// /stats returns structured diagnostics JSON.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/stats", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/stats status = %d, want 200", rec.Code)
	}
	var snap StatsSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatalf("unmarshal /stats failed: %v", err)
	}
	if !snap.Ready || snap.Label != "edge-1" || snap.Role != RoleEdge || snap.ActiveSessions != 1 || len(snap.LocalServices) != 1 || snap.LocalServices[0] != "room" {
		t.Fatalf("unexpected stats snapshot: %+v", snap)
	}
}
