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
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/nanotest"
)

func readinessNode() *Node {
	return &Node{ServiceAddr: "unified", Options: Options{ClientAddr: "127.0.0.1:0", Components: component.NewRegistry()}}
}

func TestStartupWaitsForBind(t *testing.T) {
	n := readinessNode()
	started, release := make(chan struct{}), make(chan struct{})
	n.Transport = TransportFunc(func(_ string) (net.Listener, error) {
		close(started)
		<-release
		return newChanListener(nanotest.NetAddr{}), nil
	})
	done := make(chan error, 1)
	go func() { done <- n.Startup() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("client transport was never called")
	}
	if n.Stats().Ready {
		t.Error("ready while Listen is blocked")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	defer n.Shutdown()
	if !n.Stats().Ready {
		t.Fatal("successful startup is not ready")
	}
}

func TestStartupBindFailure(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = busy.Close() }()
	for _, mode := range []string{"tcp", "hybrid", "ws", "wss", "bad-key"} {
		t.Run(mode, func(t *testing.T) {
			n := readinessNode()
			n.ClientAddr = busy.Addr().String()
			n.IsHybrid = mode == "hybrid"
			n.IsWebSocket = mode == "ws" || mode == "wss" || mode == "bad-key"
			if mode == "wss" {
				n.TLSCertificate, n.TLSKey = generateSelfSignedCert(t)
			}
			if mode == "bad-key" {
				n.ClientAddr = "127.0.0.1:0"
				n.TLSCertificate = "missing.pem"
			}
			if err := n.Startup(); err == nil {
				n.Shutdown()
				t.Fatal("unexpected success")
			}
			if n.Stats().Ready || n.clientListener != nil {
				t.Fatal("failed node published a listener or readiness")
			}
		})
	}
}

func TestStartupWebSocketListener(t *testing.T) {
	previousPath, previousMux := env.WSPath, http.DefaultServeMux
	t.Cleanup(func() { env.WSPath = previousPath; http.DefaultServeMux = previousMux })
	http.DefaultServeMux = http.NewServeMux()
	http.HandleFunc("/web/", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	for _, mode := range []string{"ws", "wss", "root"} {
		t.Run(mode, func(t *testing.T) {
			env.WSPath = "/nano"
			if mode == "root" {
				env.WSPath = "/"
			}
			n := readinessNode()
			n.IsWebSocket = true
			var cfg *tls.Config
			scheme, prefix := "ws", "http"
			if mode == "wss" {
				scheme, prefix = "wss", "https"
				n.TLSCertificate, n.TLSKey = generateSelfSignedCert(t)
				pem, err := os.ReadFile(n.TLSCertificate)
				if err != nil {
					t.Fatal(err)
				}
				roots := x509.NewCertPool()
				if !roots.AppendCertsFromPEM(pem) {
					t.Fatal("invalid certificate")
				}
				cfg = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
			}
			if err := n.Startup(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if n.Stats().Ready {
					n.Shutdown()
				}
			})
			if n.clientListener == nil || !n.Stats().Ready {
				t.Fatal("missing listener at readiness")
			}
			addr := n.clientListener.Addr().String()
			httpClient := &http.Client{Transport: &http.Transport{TLSClientConfig: cfg, DisableKeepAlives: true}, Timeout: 2 * time.Second}
			resp, err := httpClient.Get(prefix + "://" + addr + "/web/")
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusNoContent {
				t.Fatalf("lost static HTTP route: %d", resp.StatusCode)
			}
			dialer := websocket.Dialer{TLSClientConfig: cfg, HandshakeTimeout: 2 * time.Second}
			conn, _, err := dialer.Dial(scheme+"://"+addr+env.WSPath, nil)
			if err != nil {
				t.Fatal(err)
			}
			_ = conn.Close()
			n.Shutdown()
			reused, err := net.Listen("tcp", addr)
			if err != nil {
				t.Fatalf("listener not released: %v", err)
			}
			_ = reused.Close()
		})
	}
}
