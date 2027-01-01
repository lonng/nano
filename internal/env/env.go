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

// Package env holds process-wide runtime configuration shared across Nano's
// internal packages.
package env

import (
	"net"
	"net/http"
	"time"

	"github.com/nano-ecosystem/nano/serialize"
	"github.com/nano-ecosystem/nano/serialize/protobuf"
	"github.com/nano-ecosystem/nano/session"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var (
	// Wd is the absolute working directory captured at server startup.
	Wd string

	// Die is closed to trigger graceful server shutdown.
	Die chan bool

	// Heartbeat is the interval for client heartbeats and cluster keepalives.
	Heartbeat time.Duration

	// CheckOrigin validates the Origin header of incoming WebSocket requests.
	CheckOrigin func(*http.Request) bool

	// Debug toggles verbose internal logging.
	Debug bool

	// WSPath is the HTTP route path registered for WebSocket upgrades.
	WSPath string

	// HandshakeValidator validates custom payloads received during the client
	// handshake phase.
	HandshakeValidator func(*session.Session, []byte) error

	// HandshakeHandler optionally validates client handshake payloads and
	// returns a custom "user" object to embed in the handshake response.
	HandshakeHandler func(*session.Session, []byte) (any, error)

	// ErrorHandler handles non-nil errors returned by component handlers and
	// recovered handler panics. When nil, handler errors are logged.
	ErrorHandler func(*session.Session, string, error)

	// WriteBacklog sets the per-session outbound message queue capacity.
	WriteBacklog = 16

	// WriteFlushInterval enables buffered TCP write coalescing per session
	// when greater than zero. Zero (default) writes each packet immediately.
	WriteFlushInterval time.Duration

	// TimerPrecision controls the tick interval of the global scheduler timer.
	TimerPrecision = time.Second

	// RPCTimeout bounds inter-node cluster gRPC calls. A non-positive value
	// disables the deadline.
	RPCTimeout = 10 * time.Second

	// MaxConnections caps the number of concurrent client connections accepted
	// by a node. A non-positive value disables the limit.
	MaxConnections int64

	// HandshakeTimeout bounds how long a newly accepted client connection has
	// to complete the handshake (through HandshakeAck). A non-positive value
	// disables the timeout.
	HandshakeTimeout time.Duration

	// IPFilter optionally filters incoming client connections by remote
	// address. Returning false immediately rejects and closes the connection.
	IPFilter func(net.Addr) bool

	// Serializer encodes and decodes handler message payloads.
	Serializer serialize.Serializer

	// GrpcOptions holds the dial options used for inter-node gRPC connections.
	GrpcOptions = []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}
)

func init() {
	Die = make(chan bool)
	Heartbeat = 30 * time.Second
	Debug = false
	CheckOrigin = func(_ *http.Request) bool { return true }
	HandshakeValidator = func(_ *session.Session, _ []byte) error { return nil }
	Serializer = protobuf.NewSerializer()
}
