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
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/internal/codec"
	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/internal/packet"
	"github.com/nano-ecosystem/nano/service"
	"github.com/nano-ecosystem/nano/session"
)

func TestConnectionCountAndMaxConnections(t *testing.T) {
	prevMax := env.MaxConnections
	t.Cleanup(func() {
		env.MaxConnections = prevMax
		service.Connections.Reset()
	})
	service.Connections.Reset()
	env.MaxConnections = 2

	node := &Node{sessions: make(map[int64]*session.Session)}
	h := NewHandler(node, nil)

	c1, s1 := net.Pipe()
	d1 := make(chan struct{})
	go func() { h.handle(s1); close(d1) }()

	c2, s2 := net.Pipe()
	d2 := make(chan struct{})
	go func() { h.handle(s2); close(d2) }()

	deadline := time.Now().Add(2 * time.Second)
	for service.Connections.Count() != 2 {
		if time.Now().After(deadline) {
			t.Fatalf("expected 2 connections, got %d", service.Connections.Count())
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Third connection exceeds MaxConnections and must be rejected immediately.
	c3, s3 := net.Pipe()
	d3 := make(chan struct{})
	go func() { h.handle(s3); close(d3) }()

	select {
	case <-d3:
	case <-time.After(2 * time.Second):
		t.Fatal("expected excess connection to be rejected promptly")
	}
	_ = c3.Close()

	if got := service.Connections.Count(); got != 2 {
		t.Fatalf("connection count after rejection = %d, want 2", got)
	}

	_ = c1.Close()
	_ = c2.Close()
	<-d1
	<-d2

	if got := service.Connections.Count(); got != 0 {
		t.Fatalf("final connection count = %d, want 0", got)
	}
}

func TestIPFilterBlocksRejectedConnection(t *testing.T) {
	prevFilter := env.IPFilter
	t.Cleanup(func() {
		env.IPFilter = prevFilter
		service.Connections.Reset()
	})
	service.Connections.Reset()

	called := false
	env.IPFilter = func(_ net.Addr) bool {
		called = true
		return false
	}

	node := &Node{sessions: make(map[int64]*session.Session)}
	h := NewHandler(node, nil)

	c, s := net.Pipe()
	defer func() { _ = c.Close() }()

	done := make(chan struct{})
	go func() { h.handle(s); close(done) }()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("expected filtered connection to close immediately")
	}

	if !called {
		t.Fatal("expected IPFilter to be invoked")
	}
	if service.Connections.Count() != 0 {
		t.Fatalf("expected 0 connections counted for rejected peer, got %d", service.Connections.Count())
	}
}

func TestHandshakeTimeout(t *testing.T) {
	prevTimeout := env.HandshakeTimeout
	t.Cleanup(func() { env.HandshakeTimeout = prevTimeout })
	env.HandshakeTimeout = 80 * time.Millisecond
	cache()

	node := &Node{sessions: make(map[int64]*session.Session)}
	h := NewHandler(node, nil)

	// Idle client that never sends a handshake is disconnected after timeout.
	idleClient, idleServer := net.Pipe()
	defer func() { _ = idleClient.Close() }()
	idleDone := make(chan struct{})
	go func() { h.handle(idleServer); close(idleDone) }()

	select {
	case <-idleDone:
	case <-time.After(2 * time.Second):
		t.Fatal("expected idle connection to time out before handshake")
	}

	// Client that completes handshake + ACK clears the read deadline and stays connected.
	goodClient, goodServer := net.Pipe()
	goodDone := make(chan struct{})
	go func() { h.handle(goodServer); close(goodDone) }()

	hsPkt, err := codec.Encode(packet.Handshake, []byte(`{"sys":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := goodClient.Write(hsPkt); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 512)
	_ = goodClient.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := goodClient.Read(buf); err != nil {
		t.Fatalf("failed to read handshake response: %v", err)
	}
	ackPkt, err := codec.Encode(packet.HandshakeAck, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := goodClient.Write(ackPkt); err != nil {
		t.Fatal(err)
	}

	select {
	case <-goodDone:
		t.Fatal("expected handshaked connection to remain open past handshake timeout")
	case <-time.After(150 * time.Millisecond):
	}

	_ = goodClient.Close()
	<-goodDone
}

func generateSelfSignedCert(t *testing.T) (string, string) {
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
	certFile := filepath.Join(dir, "server.crt")
	keyFile := filepath.Join(dir, "server.key")
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes}), 0o600); err != nil {
		t.Fatal(err)
	}
	return certFile, keyFile
}

func TestNativeTCPTLSListener(t *testing.T) {
	cache()
	certFile, keyFile := generateSelfSignedCert(t)

	node := &Node{
		Options: Options{
			ClientAddr:     "127.0.0.1:0",
			TSLCertificate: certFile,
			TSLKey:         keyFile,
		},
		sessions: make(map[int64]*session.Session),
	}
	node.handler = NewHandler(node, nil)

	ln, err := node.listenTCP()
	if err != nil {
		t.Fatalf("listenTCP with TLS failed: %v", err)
	}
	defer func() { _ = ln.Close() }()

	accepted := make(chan struct{})
	go func() {
		defer close(accepted)
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		node.handler.handle(conn)
	}()

	conn, err := tls.Dial("tcp", ln.Addr().String(), &tls.Config{InsecureSkipVerify: true})
	if err != nil {
		t.Fatalf("tls.Dial failed: %v", err)
	}

	hsPkt, err := codec.Encode(packet.Handshake, []byte(`{"sys":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(hsPkt); err != nil {
		t.Fatalf("TLS write handshake failed: %v", err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatalf("TLS read handshake response failed: %v", err)
	}
	pkts, err := codec.NewDecoder().Decode(buf[:n])
	if err != nil || len(pkts) != 1 || pkts[0].Type != packet.Handshake {
		t.Fatalf("unexpected TLS handshake response: pkts=%+v err=%v", pkts, err)
	}

	_ = conn.Close()
	<-accepted
}
