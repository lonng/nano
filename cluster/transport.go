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
	"net"
)

// Transport creates a net.Listener accepting incoming client connections for a
// Nano node. Implement Transport to plug in custom stream protocols such as
// KCP, QUIC, or Unix domain sockets without modifying core node code.
type Transport interface {
	Listen(addr string) (net.Listener, error)
}

// TransportFunc adapts a plain function to the Transport interface.
type TransportFunc func(addr string) (net.Listener, error)

// Listen implements Transport.
func (f TransportFunc) Listen(addr string) (net.Listener, error) {
	return f(addr)
}

// TCPTransport is Nano's default Transport backed by net.Listen or tls.Listen
// when CertFile and KeyFile are configured.
type TCPTransport struct {
	CertFile string
	KeyFile  string
}

// Listen implements Transport.
func (t TCPTransport) Listen(addr string) (net.Listener, error) {
	if t.CertFile != "" && t.KeyFile != "" {
		cert, err := tls.LoadX509KeyPair(t.CertFile, t.KeyFile)
		if err != nil {
			return nil, err
		}
		cfg := &tls.Config{
			Certificates: []tls.Certificate{cert},
			MinVersion:   tls.VersionTLS12,
		}
		return tls.Listen("tcp", addr, cfg)
	}
	return net.Listen("tcp", addr)
}
