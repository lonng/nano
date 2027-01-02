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
	"io"
	"net"
	"net/netip"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// wsConn adapts a *websocket.Conn to the net.Conn interface so WebSocket
// clients share the same packet framing loop as raw TCP clients.
type wsConn struct {
	conn   *websocket.Conn
	typ    int
	reader io.Reader
	remote net.Addr
}

func newWSConn(conn *websocket.Conn, remote net.Addr) (*wsConn, error) {
	c := &wsConn{conn: conn, remote: remote}

	t, r, err := conn.NextReader()
	if err != nil {
		return nil, err
	}

	c.typ = t
	c.reader = r

	return c, nil
}

// Read implements net.Conn by streaming consecutive WebSocket message frames.
func (c *wsConn) Read(b []byte) (int, error) {
	n, err := c.reader.Read(b)
	if err != nil && err != io.EOF {
		return n, err
	}
	if err == io.EOF {
		_, r, nextErr := c.conn.NextReader()
		if nextErr != nil {
			return 0, nextErr
		}
		c.reader = r
	}

	return n, nil
}

// Write implements net.Conn by sending b as a binary WebSocket message.
func (c *wsConn) Write(b []byte) (int, error) {
	if err := c.conn.WriteMessage(websocket.BinaryMessage, b); err != nil {
		return 0, err
	}
	return len(b), nil
}

// Close implements net.Conn.
func (c *wsConn) Close() error {
	return c.conn.Close()
}

// LocalAddr implements net.Conn.
func (c *wsConn) LocalAddr() net.Addr {
	return c.conn.LocalAddr()
}

// RemoteAddr implements net.Conn.
func (c *wsConn) RemoteAddr() net.Addr {
	return c.remote
}

// SetDeadline implements net.Conn.
func (c *wsConn) SetDeadline(t time.Time) error {
	if err := c.conn.SetReadDeadline(t); err != nil {
		return err
	}
	return c.conn.SetWriteDeadline(t)
}

// SetReadDeadline implements net.Conn.
func (c *wsConn) SetReadDeadline(t time.Time) error {
	return c.conn.SetReadDeadline(t)
}

// SetWriteDeadline implements net.Conn.
func (c *wsConn) SetWriteDeadline(t time.Time) error {
	return c.conn.SetWriteDeadline(t)
}

// webSocketRemoteAddr follows X-Forwarded-For from the socket towards the
// client. Never interpret anything to the left of the first untrusted hop.
func webSocketRemoteAddr(peer net.Addr, forwarded []string, trusted []netip.Prefix) net.Addr {
	if len(trusted) == 0 || len(forwarded) == 0 {
		return peer
	}
	isProxy := func(ip netip.Addr) bool {
		for _, prefix := range trusted {
			if prefix.Contains(ip) {
				return true
			}
		}
		return false
	}
	tcp, ok := peer.(*net.TCPAddr)
	if !ok || !isProxy(tcp.AddrPort().Addr().Unmap()) {
		return peer
	}

	const maxHops = 32
	hops := 0
	for i := len(forwarded) - 1; i >= 0; i-- {
		line := forwarded[i]
		for {
			hops++
			if hops > maxHops {
				return peer
			}
			comma := strings.LastIndexByte(line, ',')
			ip, err := netip.ParseAddr(strings.Trim(line[comma+1:], " \t"))
			if err != nil || ip.Zone() != "" {
				return peer
			}
			ip = ip.Unmap()
			if !isProxy(ip) {
				// X-Forwarded-For carries no verified client port.
				return &net.TCPAddr{IP: ip.AsSlice()}
			}
			if comma < 0 {
				break
			}
			line = line[:comma]
		}
	}
	return peer
}
