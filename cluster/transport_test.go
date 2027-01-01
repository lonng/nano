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
	"sync/atomic"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/internal/framing"
	"github.com/nano-ecosystem/nano/internal/packet"
	"github.com/nano-ecosystem/nano/nanotest"
)

func TestCustomPluggableTransport(t *testing.T) {
	cache()

	inMemListener := newChanListener(nanotest.NetAddr{})
	var listenAddr atomic.Value

	node := &Node{
		ServiceAddr: "custom-node",
		Options: Options{
			ClientAddr: "kcp://custom:9999",
			Components: component.NewRegistry(),
			Transport: TransportFunc(func(addr string) (net.Listener, error) {
				listenAddr.Store(addr)
				return inMemListener, nil
			}),
		},
	}

	if err := node.Startup(); err != nil {
		t.Fatalf("Startup with custom transport failed: %v", err)
	}
	defer node.Shutdown()

	// Wait until listenAndServe registers the custom transport listener.
	deadline := time.Now().Add(2 * time.Second)
	for listenAddr.Load() == nil {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for custom transport Listen")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := listenAddr.Load().(string); got != "kcp://custom:9999" {
		t.Fatalf("Transport.Listen addr = %q, want kcp://custom:9999", got)
	}

	clientConn, serverConn := net.Pipe()
	defer func() { _ = clientConn.Close() }()
	if !inMemListener.enqueue(serverConn) {
		t.Fatal("failed to enqueue connection on custom listener")
	}

	hsPkt, err := framing.Encode(packet.Handshake, []byte(`{"sys":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := clientConn.Write(hsPkt); err != nil {
		t.Fatalf("write handshake over custom transport failed: %v", err)
	}

	_ = clientConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 512)
	n, err := clientConn.Read(buf)
	if err != nil {
		t.Fatalf("read handshake over custom transport failed: %v", err)
	}
	pkts, err := framing.NewDecoder().Decode(buf[:n])
	if err != nil || len(pkts) != 1 || pkts[0].Type != packet.Handshake {
		t.Fatalf("unexpected handshake packets: %+v err=%v", pkts, err)
	}
}
