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

//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/cluster"
)

// Shared DTOs mirroring tests/e2e/app/main.go.
type (
	loginReq struct {
		UID int64  `json:"uid"`
		Tag string `json:"tag"`
	}
	identityResp struct {
		SID        int64  `json:"sid"`
		UID        int64  `json:"uid"`
		Node       string `json:"node"`
		RemoteAddr string `json:"remoteAddr"`
		Tag        string `json:"tag,omitempty"`
	}
	echoReq struct {
		Text string `json:"text"`
	}
	echoResp struct {
		Reply         string `json:"reply"`
		Node          string `json:"node"`
		MiddlewareTag string `json:"middlewareTag,omitempty"`
	}
	errorResp struct {
		Error string `json:"error"`
	}
	kickReq struct {
		Reason string `json:"reason"`
	}
	joinReq struct {
		Room string `json:"room"`
		UID  int64  `json:"uid"`
		Tag  string `json:"tag"`
	}
	joinResp struct {
		SID        int64   `json:"sid"`
		UID        int64   `json:"uid"`
		Node       string  `json:"node"`
		RemoteAddr string  `json:"remoteAddr"`
		Members    []int64 `json:"members"`
	}
	broadcastReq struct {
		Room string `json:"room"`
		Text string `json:"text"`
	}
	broadcastPush struct {
		Room string `json:"room"`
		From int64  `json:"from"`
		Text string `json:"text"`
		Node string `json:"node"`
	}
	broadcastResp struct {
		Count int    `json:"count"`
		Node  string `json:"node"`
	}
	computeResp struct {
		Reply      string `json:"reply"`
		SID        int64  `json:"sid"`
		UID        int64  `json:"uid"`
		Node       string `json:"node"`
		RemoteAddr string `json:"remoteAddr"`
	}
	serialIncReq struct {
		Key     string `json:"key"`
		DelayMs int    `json:"delayMs"`
	}
	serialIncResp struct {
		Seq  int64  `json:"seq"`
		Node string `json:"node"`
	}
)

var httpClient = &http.Client{Timeout: 3 * time.Second}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func httpStatus(url string) (int, []byte, error) {
	resp, err := httpClient.Get(url)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	return resp.StatusCode, body, err
}

func fetchStats(baseURL string) (cluster.StatsSnapshot, error) {
	var snap cluster.StatsSnapshot
	code, body, err := httpStatus(baseURL + "/stats")
	if err != nil {
		return snap, err
	}
	if code != http.StatusOK {
		return snap, fmt.Errorf("GET %s/stats returned %d: %s", baseURL, code, string(body))
	}
	if err := json.Unmarshal(body, &snap); err != nil {
		return snap, fmt.Errorf("decode %s/stats: %w", baseURL, err)
	}
	return snap, nil
}

func assertHealthy(t *testing.T, baseURL string) cluster.StatsSnapshot {
	t.Helper()
	code, body, err := httpStatus(baseURL + "/healthz")
	if err != nil || code != http.StatusOK {
		t.Fatalf("GET %s/healthz: code=%d err=%v body=%s", baseURL, code, err, string(body))
	}
	code, body, err = httpStatus(baseURL + "/readyz")
	if err != nil || code != http.StatusOK {
		t.Fatalf("GET %s/readyz: code=%d err=%v body=%s", baseURL, code, err, string(body))
	}
	snap, err := fetchStats(baseURL)
	if err != nil {
		t.Fatalf("fetchStats(%s): %v", baseURL, err)
	}
	if !snap.Ready {
		t.Fatalf("%s /stats reports ready=false: %+v", baseURL, snap)
	}
	return snap
}

func waitStats(t *testing.T, baseURL string, timeout time.Duration, desc string, pred func(cluster.StatsSnapshot) bool) cluster.StatsSnapshot {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var last cluster.StatsSnapshot
	var lastErr error
	for time.Now().Before(deadline) {
		snap, err := fetchStats(baseURL)
		if err == nil {
			last = snap
			if pred(snap) {
				return snap
			}
		} else {
			lastErr = err
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s on %s (%v): last=%+v err=%v", desc, baseURL, timeout, last, lastErr)
	return last
}

func testCtx(t *testing.T, d time.Duration) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	t.Cleanup(cancel)
	return ctx
}

func hasService(services []string, want string) bool {
	for _, s := range services {
		if s == want {
			return true
		}
	}
	return false
}
