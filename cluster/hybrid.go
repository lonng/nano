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
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/internal/log"
)

const hybridSniffTimeout = 5 * time.Second

var httpMethodPrefixes = [][]byte{
	[]byte("GET "),
	[]byte("POST"),
	[]byte("HEAD"),
	[]byte("PUT "),
	[]byte("DELE"),
	[]byte("OPTI"),
}

func isHTTPPrefix(b []byte) bool {
	if len(b) < 4 {
		return false
	}
	for _, prefix := range httpMethodPrefixes {
		if bytes.Equal(b[:4], prefix) {
			return true
		}
	}
	return false
}

// peekConn wraps a net.Conn with a buffered reader so the first bytes can be
// inspected for protocol detection without consuming them from downstream
// readers.
type peekConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *peekConn) Read(p []byte) (int, error) {
	return c.r.Read(p)
}

// chanListener adapts an in-memory channel of accepted net.Conns into a
// net.Listener for serving upgraded HTTP/WebSocket connections on a shared port.
type chanListener struct {
	addr      net.Addr
	conns     chan net.Conn
	closeOnce sync.Once
	closed    chan struct{}
}

func newChanListener(addr net.Addr) *chanListener {
	return &chanListener{
		addr:   addr,
		conns:  make(chan net.Conn, 128),
		closed: make(chan struct{}),
	}
}

func (l *chanListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *chanListener) Close() error {
	l.closeOnce.Do(func() {
		close(l.closed)
	})
	return nil
}

func (l *chanListener) Addr() net.Addr {
	return l.addr
}

func (l *chanListener) enqueue(c net.Conn) bool {
	select {
	case l.conns <- c:
		return true
	case <-l.closed:
		return false
	}
}

func (n *Node) serveHybrid(ln net.Listener) {
	wsListener := newChanListener(ln.Addr())
	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin:     env.CheckOrigin,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/"+strings.TrimPrefix(env.WSPath, "/"), func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Println(fmt.Sprintf("Hybrid WebSocket upgrade failed, URI=%s, Error=%s", r.RequestURI, err.Error()))
			return
		}
		n.handler.handleWS(conn, r.Header.Values("X-Forwarded-For"))
	})

	httpSrv := &http.Server{Handler: mux}
	go func() {
		if err := httpSrv.Serve(wsListener); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
			log.Println("Hybrid HTTP server stopped:", err.Error())
		}
	}()

	defer func() {
		_ = wsListener.Close()
		_ = httpSrv.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			log.Println(err.Error())
			continue
		}

		go n.dispatchHybridConn(conn, wsListener)
	}
}

func (n *Node) dispatchHybridConn(conn net.Conn, wsListener *chanListener) {
	sniffTimeout := env.HandshakeTimeout
	if sniffTimeout <= 0 {
		sniffTimeout = hybridSniffTimeout
	}
	_ = conn.SetReadDeadline(time.Now().Add(sniffTimeout))

	br := bufio.NewReader(conn)
	head, err := br.Peek(4)
	if err != nil {
		_ = conn.Close()
		return
	}
	_ = conn.SetReadDeadline(time.Time{})

	pc := &peekConn{Conn: conn, r: br}
	if isHTTPPrefix(head) {
		if !wsListener.enqueue(pc) {
			_ = pc.Close()
		}
		return
	}

	n.handler.handle(pc)
}

func (n *Node) listenAndServeHybrid() {
	listener, err := n.listenTCP()
	if err != nil {
		log.Fatal(err.Error())
	}
	n.setClientListener(listener)
	defer func() {
		_ = listener.Close()
	}()
	n.serveHybrid(listener)
}
