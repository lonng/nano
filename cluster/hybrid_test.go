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
	"net"
	"net/http"
	"net/netip"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/internal/framing"
	"github.com/nano-ecosystem/nano/internal/packet"
	"github.com/nano-ecosystem/nano/session"
)

func TestHybridSinglePortTCPAndWebSocket(t *testing.T) {
	prevFilter := env.IPFilter
	t.Cleanup(func() { env.IPFilter = prevFilter })
	addrs := make(chan net.Addr, 2)
	env.IPFilter = func(addr net.Addr) bool {
		addrs <- addr
		return true
	}
	prevWSPath := env.WSPath
	t.Cleanup(func() { env.WSPath = prevWSPath })
	env.WSPath = "/nano"
	cache()

	node := &Node{
		Options:  Options{TrustedWebSocketProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}},
		sessions: make(map[int64]*session.Session),
	}
	node.handler = NewHandler(node, nil)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		node.serveHybrid(ln)
		close(done)
	}()
	defer func() {
		_ = ln.Close()
		<-done
	}()

	addr := ln.Addr().String()
	hsPkt, err := framing.Encode(packet.Handshake, []byte(`{"sys":{}}`))
	if err != nil {
		t.Fatal(err)
	}

	// 1. Raw TCP client on the hybrid port completes handshake.
	tcpConn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("TCP dial failed: %v", err)
	}
	if _, err := tcpConn.Write(hsPkt); err != nil {
		t.Fatalf("TCP write handshake failed: %v", err)
	}
	_ = tcpConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 512)
	n, err := tcpConn.Read(buf)
	if err != nil {
		t.Fatalf("TCP read handshake response failed: %v", err)
	}
	pkts, err := framing.NewDecoder().Decode(buf[:n])
	if err != nil || len(pkts) != 1 || pkts[0].Type != packet.Handshake {
		t.Fatalf("unexpected TCP handshake response: pkts=%+v err=%v", pkts, err)
	}
	_ = tcpConn.Close()

	// 2. WebSocket client on the exact same port completes upgrade + handshake.
	wsURL := "ws://" + addr + "/nano"
	wsConn, _, err := websocket.DefaultDialer.Dial(wsURL, http.Header{"X-Forwarded-For": {"192.0.2.10, 203.0.113.42"}})
	if err != nil {
		t.Fatalf("WebSocket dial failed: %v", err)
	}
	if err := wsConn.WriteMessage(websocket.BinaryMessage, hsPkt); err != nil {
		t.Fatalf("WebSocket write handshake failed: %v", err)
	}
	_ = wsConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, msg, err := wsConn.ReadMessage()
	if err != nil {
		t.Fatalf("WebSocket read handshake response failed: %v", err)
	}
	wsPkts, err := framing.NewDecoder().Decode(msg)
	if err != nil || len(wsPkts) != 1 || wsPkts[0].Type != packet.Handshake {
		t.Fatalf("unexpected WS handshake response: pkts=%+v err=%v", wsPkts, err)
	}
	_ = wsConn.Close()
	if got := (<-addrs).String(); got != tcpConn.LocalAddr().String() {
		t.Fatalf("TCP address = %s; want original socket address", got)
	}
	if got := (<-addrs).String(); got != "203.0.113.42:0" {
		t.Fatalf("WebSocket filter address = %s; want client address", got)
	}
}
