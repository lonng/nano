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

//go:build chaos && (linux || darwin)

package chaos

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/internal/devcert"
)

type node struct {
	tls                                  devcert.Files
	role, label, service, health, client string
	id                                   int
	reservations                         []net.Listener
}

// Never accept a target or process ID from the environment. Only use
// loopback addresses below typical ephemeral ranges, reserved until start.
func newNode(t *testing.T, role, label string, id int) *node {
	t.Helper()
	n := &node{role: role, label: label, id: id}
	t.Cleanup(n.release)
	reserve := func() string {
		for range 64 {
			addr := fmt.Sprintf("127.0.0.1:%d", 20000+rand.IntN(12000))
			l, err := net.Listen("tcp4", addr)
			if err == nil {
				n.reservations = append(n.reservations, l)
				return addr
			}
		}
		t.Fatal("unable to reserve loopback ports")
		return ""
	}
	n.service, n.health = reserve(), reserve()
	if role == "edge" {
		n.client = reserve()
	}
	return n
}

func (n *node) release() {
	for _, l := range n.reservations {
		_ = l.Close()
	}
	n.reservations = nil
}

type process struct {
	*node
	cmd    *exec.Cmd
	log    bytes.Buffer
	done   chan struct{}
	err    error
	killed bool
}

func (n *node) start(t *testing.T, bin, seed string) *process {
	t.Helper()
	args := []string{"-role", n.role, "-label", n.label, "-listen", n.service, "-health-addr", n.health, "-heartbeat", "1s", "-node-id", strconv.Itoa(n.id)}
	if seed != "" {
		args = append(args, "-seed", seed)
	}
	if n.role == "edge" {
		args = append(args, "-client-addr", n.client, "-custom-sharding=true")
	}
	p := &process{node: n, cmd: exec.Command(bin, args...), done: make(chan struct{})}
	p.cmd.Env = []string{"GORACE=halt_on_error=1 atexit_sleep_ms=0"}
	if n.tls.CA != "" {
		p.cmd.Env = append(p.cmd.Env, "NANO_CLUSTER_CA_FILE="+n.tls.CA, "NANO_CLUSTER_CERT_FILE="+n.tls.Cert, "NANO_CLUSTER_KEY_FILE="+n.tls.Key)
	}
	if dir := os.Getenv("NANO_CHAOS_COVERDIR"); dir != "" {
		p.cmd.Env = append(p.cmd.Env, "GOCOVERDIR="+dir)
	}
	p.cmd.Stdout, p.cmd.Stderr = &p.log, &p.log
	n.release()
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { p.err = p.cmd.Wait(); close(p.done) }()
	t.Cleanup(func() { p.stop(t) })
	p.wait(t, "ready", func(s cluster.StatsSnapshot) bool { return s.Ready && s.ClusterMTLS == (n.tls.CA != "") })
	return p
}

func (p *process) kill(t *testing.T) {
	t.Helper()
	if err := p.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-p.done:
		if p.cmd.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
			t.Fatalf("%s failed before injection: %v", p.label, p.err)
		}
		p.killed = true
	case <-time.After(3 * time.Second):
		t.Fatalf("kill %s timed out", p.label)
	}
}

func (p *process) stop(t *testing.T) {
	t.Helper()
	select {
	case <-p.done:
		if !p.killed {
			t.Errorf("%s exited unexpectedly: %v", p.label, p.err)
		}
	default:
		_ = p.cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-p.done:
		case <-time.After(5 * time.Second):
			t.Errorf("%s did not drain on SIGTERM", p.label)
			_ = p.cmd.Process.Kill()
			<-p.done
		}
		if p.err != nil {
			t.Errorf("stop %s: %v", p.label, p.err)
		}
	}
	if bytes.Contains(p.log.Bytes(), []byte("WARNING: DATA RACE")) {
		t.Errorf("%s reported a data race", p.label)
	}
	if t.Failed() {
		t.Logf("%s fixture:\n%s", p.label, p.log.Bytes())
	}
}

func (p *process) wait(t *testing.T, condition string, ok func(cluster.StatsSnapshot) bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	httpClient := &http.Client{
		Timeout:       500 * time.Millisecond,
		Transport:     &http.Transport{},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer httpClient.CloseIdleConnections()
	var last cluster.StatsSnapshot
	for {
		select {
		case <-p.done:
			t.Fatalf("%s exited while waiting for %s: %v", p.label, condition, p.err)
		case <-ctx.Done():
			t.Fatalf("%s waiting for %s: last stats %+v", p.label, condition, last)
		case <-time.After(50 * time.Millisecond):
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+p.health+"/stats", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			continue
		}
		var snap cluster.StatsSnapshot
		err = json.NewDecoder(resp.Body).Decode(&snap)
		_ = resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK {
			continue
		}
		if snap.ServiceAddr != p.service || snap.Label != p.label {
			t.Fatalf("unexpected fixture: %+v", snap)
		}
		last = snap
		if ok(snap) {
			return
		}
	}
}
