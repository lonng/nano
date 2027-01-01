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

package client_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/scheduler"
	nanojson "github.com/nano-ecosystem/nano/serialize/json"
	"github.com/nano-ecosystem/nano/session"
	"github.com/nano-ecosystem/nano/tests/e2e/client"
)

type echoReq struct {
	Text string `json:"text"`
}

type echoResp struct {
	Reply string `json:"reply"`
}

type ClientTestSvc struct {
	component.Base
}

func (ClientTestSvc) Echo(s *session.Session, req *echoReq) error {
	return s.Response(&echoResp{Reply: "echo:" + req.Text})
}

func (ClientTestSvc) PushMe(s *session.Session, req *echoReq) error {
	return s.Push("onAlert", &echoResp{Reply: "push:" + req.Text})
}

func (ClientTestSvc) KickMe(s *session.Session, req *echoReq) error {
	return s.Kick(req.Text)
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func generateTestCert(t *testing.T) (string, string) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	keyBytes, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	certFile := filepath.Join(dir, "cert.pem")
	keyFile := filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes}), 0o600); err != nil {
		t.Fatal(err)
	}
	return certFile, keyFile
}

func waitTCPReady(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for listener at %s", addr)
}

func TestClientHybridTCPWSAndKick(t *testing.T) {
	prevSer := env.Serializer
	prevWS := env.WSPath
	t.Cleanup(func() {
		env.Serializer = prevSer
		env.WSPath = prevWS
	})
	env.Serializer = nanojson.NewSerializer()
	env.WSPath = "/nano"

	go scheduler.Sched()

	comps := &component.Components{}
	comps.Register(&ClientTestSvc{}, component.WithName("svc"))

	addr := freeAddr(t)
	node := &cluster.Node{
		ServiceAddr: addr,
		Options: cluster.Options{
			ClientAddr: addr,
			IsHybrid:   true,
			Components: comps,
		},
	}
	if err := node.Startup(); err != nil {
		t.Fatalf("Startup failed: %v", err)
	}
	defer node.Shutdown()
	waitTCPReady(t, addr)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. Raw TCP client: Request/Response + Push + Kick.
	tcpCli, err := client.DialTCP(ctx, addr)
	if err != nil {
		t.Fatalf("DialTCP failed: %v", err)
	}
	defer func() { _ = tcpCli.Close() }()

	var resp echoResp
	if err := tcpCli.Request(ctx, "svc.Echo", &echoReq{Text: "tcp"}, &resp); err != nil {
		t.Fatalf("TCP Request failed: %v", err)
	}
	if resp.Reply != "echo:tcp" {
		t.Fatalf("TCP reply = %q, want echo:tcp", resp.Reply)
	}

	if err := tcpCli.Notify("svc.PushMe", &echoReq{Text: "hello"}); err != nil {
		t.Fatalf("TCP Notify failed: %v", err)
	}
	rawPush, err := tcpCli.WaitPush(ctx, "onAlert")
	if err != nil {
		t.Fatalf("WaitPush failed: %v", err)
	}
	if string(rawPush) != `{"reply":"push:hello"}` {
		t.Fatalf("unexpected push payload: %s", string(rawPush))
	}

	if err := tcpCli.Notify("svc.KickMe", &echoReq{Text: "bye-now"}); err != nil {
		t.Fatalf("KickMe Notify failed: %v", err)
	}
	reason, err := tcpCli.WaitKick(ctx)
	if err != nil {
		t.Fatalf("WaitKick failed: %v", err)
	}
	if reason != "bye-now" {
		t.Fatalf("kick reason = %q, want bye-now", reason)
	}
	if err := tcpCli.WaitClosed(ctx); err != nil {
		t.Fatalf("WaitClosed after kick failed: %v", err)
	}

	// 2. WebSocket client on the same Hybrid port.
	wsCli, err := client.DialWS(ctx, "ws://"+addr+"/nano")
	if err != nil {
		t.Fatalf("DialWS failed: %v", err)
	}
	defer func() { _ = wsCli.Close() }()

	var wsResp echoResp
	if err := wsCli.Request(ctx, "svc.Echo", &echoReq{Text: "ws"}, &wsResp); err != nil {
		t.Fatalf("WS Request failed: %v", err)
	}
	if wsResp.Reply != "echo:ws" {
		t.Fatalf("WS reply = %q, want echo:ws", wsResp.Reply)
	}
}

func TestClientTCPTLSAndHandshakeRejection(t *testing.T) {
	prevSer := env.Serializer
	prevHS := env.HandshakeHandler
	t.Cleanup(func() {
		env.Serializer = prevSer
		env.HandshakeHandler = prevHS
	})
	env.Serializer = nanojson.NewSerializer()

	go scheduler.Sched()

	certFile, keyFile := generateTestCert(t)
	comps := &component.Components{}
	comps.Register(&ClientTestSvc{}, component.WithName("svc"))

	addr := freeAddr(t)
	node := &cluster.Node{
		ServiceAddr: addr,
		Options: cluster.Options{
			ClientAddr:     addr,
			TSLCertificate: certFile,
			TSLKey:         keyFile,
			Components:     comps,
		},
	}
	if err := node.Startup(); err != nil {
		t.Fatalf("TLS Startup failed: %v", err)
	}
	defer node.Shutdown()
	waitTCPReady(t, addr)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Reject handshake with code 501.
	env.HandshakeHandler = func(_ *session.Session, _ []byte) (any, error) {
		return nil, &cluster.HandshakeError{Code: cluster.HandshakeCodeOldClient, Message: "upgrade"}
	}
	_, err := client.DialTCPTLS(ctx, addr, client.WithTLSConfig(&tls.Config{InsecureSkipVerify: true}))
	var rejErr *client.HandshakeRejectedError
	if !errors.As(err, &rejErr) || rejErr.Result.Code != cluster.HandshakeCodeOldClient {
		t.Fatalf("expected HandshakeRejectedError(501), got %v", err)
	}

	// Accept handshake with custom user payload.
	env.HandshakeHandler = func(_ *session.Session, _ []byte) (any, error) {
		return map[string]string{"env": "tls-e2e"}, nil
	}
	tlsCli, err := client.DialTCPTLS(ctx, addr, client.WithTLSConfig(&tls.Config{InsecureSkipVerify: true}))
	if err != nil {
		t.Fatalf("DialTCPTLS failed: %v", err)
	}
	defer func() { _ = tlsCli.Close() }()

	if string(tlsCli.Handshake().User) != `{"env":"tls-e2e"}` {
		t.Fatalf("unexpected handshake user payload: %s", string(tlsCli.Handshake().User))
	}
	var resp echoResp
	if err := tlsCli.Request(ctx, "svc.Echo", &echoReq{Text: "tls"}, &resp); err != nil {
		t.Fatalf("TLS Request failed: %v", err)
	}
	if resp.Reply != "echo:tls" {
		t.Fatalf("TLS reply = %q, want echo:tls", resp.Reply)
	}
}
