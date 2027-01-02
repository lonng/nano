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

package nano

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"time"

	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/internal/log"
	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
	"google.golang.org/grpc"
)

// Logger defines the logging interface accepted by WithLogger.
// Any logger implementing these three methods (such as *log.Logger from the
// standard library) can be passed directly without importing internal packages.
type Logger interface {
	Println(v ...any)
	Fatal(v ...any)
	Fatalf(format string, v ...any)
}

// Option configures a Nano node passed to Listen.
type Option func(*cluster.Options)

// WithPipeline attaches an inbound and outbound message interceptor pipeline.
func WithPipeline(p pipeline.Pipeline) Option {
	return func(opt *cluster.Options) {
		opt.Pipeline = p
	}
}

// WithRemoteServiceRoute registers a custom routing function used to select
// a remote cluster member for a given service and session.
func WithRemoteServiceRoute(route cluster.RemoteServiceRoute) Option {
	return func(opt *cluster.Options) {
		opt.RemoteServiceRoute = route
	}
}

// WithSeedAddr configures the seed node address that an edge or domain node
// registers with. An optional retryInterval overrides the default 3-second
// registration retry delay.
func WithSeedAddr(addr string, retryInterval ...time.Duration) Option {
	return func(opt *cluster.Options) {
		opt.SeedAddr = addr
		if len(retryInterval) > 0 {
			opt.RetryInterval = retryInterval[0]
		}
	}
}

// WithClientAddr sets the network address on which a unified or edge node
// accepts client TCP, TLS, WebSocket, or Hybrid connections.
func WithClientAddr(addr string) Option {
	return func(opt *cluster.Options) {
		opt.ClientAddr = addr
	}
}

// WithSeed configures the node to run the built-in cluster seed control plane
// responsible for member registration, heartbeats, and topology broadcasts.
func WithSeed() Option {
	return func(opt *cluster.Options) {
		opt.IsSeed = true
	}
}

// WithGRPCOptions appends additional gRPC dial options used for inter-node
// cluster communication. It cannot be combined with WithClusterMTLS.
func WithGRPCOptions(opts ...grpc.DialOption) Option {
	return func(opt *cluster.Options) {
		opt.GRPCOptions = append(opt.GRPCOptions, opts...)
	}
}

// WithClusterMTLS requires TLS 1.3 mutual authentication for all inter-node
// gRPC traffic, independently of WithTLS. Use a dedicated PEM CA bundle and
// a key pair valid for both server and client authentication. The leaf must
// cover this node's service host. Restart the node to reload credentials.
func WithClusterMTLS(caFile, certFile, keyFile string) Option {
	return func(opt *cluster.Options) { opt.SetClusterMTLS(caFile, certFile, keyFile) }
}

// WithComponent registers a single Component and its options directly on the
// node without requiring callers to construct a component.Registry manually.
func WithComponent(comp component.Component, opts ...component.Option) Option {
	return func(opt *cluster.Options) {
		if opt.Components == nil {
			opt.Components = component.NewRegistry()
		}
		opt.Components.Register(comp, opts...)
	}
}

// WithRegistry registers a pre-built component.Registry served by the node.
func WithRegistry(reg *component.Registry) Option {
	return func(opt *cluster.Options) {
		opt.Components = reg
	}
}

// WithHeartbeatInterval sets the heartbeat interval used for client connections
// and cluster member keepalive checks.
func WithHeartbeatInterval(d time.Duration) Option {
	return func(_ *cluster.Options) {
		env.Heartbeat = d
	}
}

// WithRPCTimeout sets the timeout applied to inter-node cluster gRPC calls.
// Passing a duration <= 0 disables the deadline.
func WithRPCTimeout(d time.Duration) Option {
	return func(_ *cluster.Options) {
		env.RPCTimeout = d
	}
}

// WithCheckOrigin sets the WebSocket origin validation callback.
func WithCheckOrigin(fn func(*http.Request) bool) Option {
	return func(_ *cluster.Options) {
		env.CheckOrigin = fn
	}
}

// WithDebug enables verbose diagnostic logging.
func WithDebug() Option {
	return func(_ *cluster.Options) {
		env.Debug = true
	}
}

// WithDictionary configures the route-compression dictionary mapping route
// names to 16-bit integer codes.
func WithDictionary(dict map[string]uint16) Option {
	return func(_ *cluster.Options) {
		message.SetDictionary(dict)
	}
}

// WithWSPath sets the HTTP path for WebSocket upgrade requests (for example,
// "/ws" or "/nano").
func WithWSPath(path string) Option {
	return func(_ *cluster.Options) {
		env.WSPath = path
	}
}

// WithTimerPrecision sets the scheduler timer tick precision.
// It panics if precision is less than time.Millisecond.
func WithTimerPrecision(precision time.Duration) Option {
	if precision < time.Millisecond {
		panic("nano: timer precision cannot be less than 1ms")
	}
	return func(_ *cluster.Options) {
		scheduler.SetTimerPrecision(precision)
	}
}

// WithCodec overrides the default payload Codec (Protobuf) used to marshal and
// unmarshal handler arguments and responses.
func WithCodec(c codec.Codec) Option {
	return func(_ *cluster.Options) {
		if c != nil {
			env.Codec = c
		}
	}
}

// WithLabel assigns a human-readable label to the node in cluster metadata.
func WithLabel(label string) Option {
	return func(opt *cluster.Options) {
		opt.Label = label
	}
}

// WithWebSocket enables WebSocket transport for client connections.
func WithWebSocket() Option {
	return func(opt *cluster.Options) {
		opt.IsWebSocket = true
	}
}

// WithTrustedWebSocketProxies trusts X-Forwarded-For only from the specified
// proxy networks on WS, WSS and hybrid WebSocket upgrades. Each trusted proxy
// must append the actual peer IP or replace the header with a verified chain.
// By default no proxies are trusted. Raw TCP connections are unaffected.
func WithTrustedWebSocketProxies(prefixes ...netip.Prefix) Option {
	trusted := slices.Clone(prefixes)
	return func(opt *cluster.Options) {
		opt.TrustedWebSocketProxies = slices.Clone(trusted)
	}
}

// WithHybridTransport enables single-port TCP and WebSocket multiplexing.
// Incoming connections are inspected on their first bytes and routed
// automatically to either the raw TCP handler or the WebSocket upgrader.
func WithHybridTransport() Option {
	return func(opt *cluster.Options) {
		opt.IsHybrid = true
	}
}

// WithTransport injects a custom cluster.Transport listener (for example,
// KCP, QUIC, or Unix domain sockets) for accepting client connections.
func WithTransport(t cluster.Transport) Option {
	return func(opt *cluster.Options) {
		opt.Transport = t
	}
}

// WithTLS sets the TLS certificate and private key file paths for both native
// TCP TLS and WSS (WebSocket over TLS) listeners.
func WithTLS(certFile, keyFile string) Option {
	return func(opt *cluster.Options) {
		opt.TLSCertificate = certFile
		opt.TLSKey = keyFile
	}
}

// WithMaxConnections limits the maximum number of concurrent client connections
// accepted by the node. A value <= 0 disables the limit.
func WithMaxConnections(maxConns int64) Option {
	return func(_ *cluster.Options) {
		env.MaxConnections = maxConns
	}
}

// WithHandshakeTimeout sets the read deadline applied to newly accepted client
// connections until HandshakeAck is received. A duration <= 0 disables the
// timeout.
func WithHandshakeTimeout(d time.Duration) Option {
	return func(_ *cluster.Options) {
		env.HandshakeTimeout = d
	}
}

// WithIPFilter registers a predicate called for each incoming client
// connection. Connections for which fn returns false are rejected immediately.
func WithIPFilter(fn func(net.Addr) bool) Option {
	return func(_ *cluster.Options) {
		env.IPFilter = fn
	}
}

// WithLogger overrides the default logger used internally by Nano.
func WithLogger(l Logger) Option {
	return func(_ *cluster.Options) {
		log.SetLogger(l)
	}
}

// WithHandshakeValidator sets a callback invoked to validate client handshake
// payloads before completing the handshake.
func WithHandshakeValidator(fn func(*session.Session, []byte) error) Option {
	return func(_ *cluster.Options) {
		env.HandshakeValidator = fn
	}
}

// WithHandshakeHandler sets a callback invoked during the client handshake
// phase. It may return a custom user payload to include under the "user" field
// of the handshake response, or an error (optionally *cluster.HandshakeError
// for custom status codes such as 501) to reject the handshake with a response
// packet before disconnecting.
func WithHandshakeHandler(fn func(*session.Session, []byte) (any, error)) Option {
	return func(_ *cluster.Options) {
		env.HandshakeHandler = fn
	}
}

// WithErrorHandler registers a callback invoked whenever a component handler
// or Result.Then continuation returns a non-nil error or panics. The callback
// runs on the handler's scheduler lane and may safely reply via s.Respond(ctx, ...).
func WithErrorHandler(fn func(ctx context.Context, s *session.Session, route string, err error)) Option {
	return func(_ *cluster.Options) {
		env.ErrorHandler = fn
	}
}

// WithMiddleware appends around-style middlewares executed around every local
// component handler invocation. Earlier middlewares wrap later ones.
func WithMiddleware(mw ...pipeline.Middleware) Option {
	return func(opt *cluster.Options) {
		opt.Middlewares = append(opt.Middlewares, mw...)
	}
}

// WithWriteBacklog configures the per-session outbound message queue capacity.
// Values <= 0 are ignored and keep the default capacity (16).
func WithWriteBacklog(size int) Option {
	return func(_ *cluster.Options) {
		if size > 0 {
			env.WriteBacklog = size
		}
	}
}

// WithWriteFlushInterval enables buffered TCP write coalescing per session.
// Outbound packets are buffered and flushed together at the given interval
// (or immediately once the buffer reaches 64 KiB). A duration <= 0 writes
// every packet immediately (default).
func WithWriteFlushInterval(d time.Duration) Option {
	return func(_ *cluster.Options) {
		env.WriteFlushInterval = d
	}
}

// WithSingleSession enforces at most one active session per bound UID on this
// node. When a new session binds to a UID that already has active sessions, the
// older sessions are kicked with the optional reason (default "duplicate login").
func WithSingleSession(reason ...string) Option {
	return func(opt *cluster.Options) {
		opt.SingleSession = true
		if len(reason) > 0 && reason[0] != "" {
			opt.SingleSessionKickReason = reason[0]
		}
	}
}

// WithMetrics attaches runtime metrics callbacks to observe connections,
// handler execution latencies, and cluster RPC calls.
func WithMetrics(m cluster.Metrics) Option {
	return func(opt *cluster.Options) {
		opt.Metrics = m
	}
}

// WithHealthAddr starts a lightweight HTTP diagnostics server on addr serving
// /healthz, /readyz, and /stats endpoints.
func WithHealthAddr(addr string) Option {
	return func(opt *cluster.Options) {
		opt.HealthAddr = addr
	}
}

// WithDiscovery configures a pluggable cluster.Discovery backend (such as etcd,
// Consul, NATS, or Kubernetes) for cluster service registration and peer
// membership updates instead of Nano's built-in Seed node.
func WithDiscovery(d cluster.Discovery) Option {
	return func(opt *cluster.Options) {
		opt.Discovery = d
	}
}

// WithNodeID configures the Snowflake node ID used to generate unique session
// IDs across multiple edge nodes. By default, the OS process ID is used.
func WithNodeID(nodeID uint64) Option {
	return func(_ *cluster.Options) {
		session.ResetNodeID(nodeID)
	}
}

// WithOnMemberRemoved registers a hook invoked on the seed node whenever a
// cluster member unregisters or times out.
func WithOnMemberRemoved(fn func(member cluster.Member)) Option {
	return func(opt *cluster.Options) {
		opt.OnMemberRemoved = fn
	}
}
