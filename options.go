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
	"net"
	"net/http"
	"time"

	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/internal/log"
	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/serialize"
	"github.com/nano-ecosystem/nano/service"
	"github.com/nano-ecosystem/nano/session"
	"google.golang.org/grpc"
)

// Option configures a Nano node passed to Listen.
type Option func(*cluster.Options)

// WithPipeline attaches an inbound and outbound message interceptor pipeline.
func WithPipeline(p pipeline.Pipeline) Option {
	return func(opt *cluster.Options) {
		opt.Pipeline = p
	}
}

// WithCustomerRemoteServiceRoute registers a custom routing function used to
// select a remote cluster member for a given service and session.
func WithCustomerRemoteServiceRoute(route cluster.CustomerRemoteServiceRoute) Option {
	return func(opt *cluster.Options) {
		opt.RemoteServiceRoute = route
	}
}

// WithAdvertiseAddr configures the master node address that a non-master node
// registers with. An optional retryInterval overrides the default 3-second
// registration retry delay.
func WithAdvertiseAddr(addr string, retryInterval ...time.Duration) Option {
	return func(opt *cluster.Options) {
		opt.AdvertiseAddr = addr
		if len(retryInterval) > 0 {
			opt.RetryInterval = retryInterval[0]
		}
	}
}

// WithClientAddr sets the network address on which the node accepts client
// TCP or WebSocket connections.
func WithClientAddr(addr string) Option {
	return func(opt *cluster.Options) {
		opt.ClientAddr = addr
	}
}

// WithMaster configures the node to act as the cluster master.
func WithMaster() Option {
	return func(opt *cluster.Options) {
		opt.IsMaster = true
	}
}

// WithGrpcOptions appends additional gRPC dial options used for inter-node
// cluster communication.
func WithGrpcOptions(opts ...grpc.DialOption) Option {
	return func(_ *cluster.Options) {
		env.GrpcOptions = append(env.GrpcOptions, opts...)
	}
}

// WithComponents registers the component set served by the node.
func WithComponents(components *component.Components) Option {
	return func(opt *cluster.Options) {
		opt.Components = components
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

// WithCheckOriginFunc sets the WebSocket origin validation callback.
func WithCheckOriginFunc(fn func(*http.Request) bool) Option {
	return func(_ *cluster.Options) {
		env.CheckOrigin = fn
	}
}

// WithDebugMode enables verbose diagnostic logging.
func WithDebugMode() Option {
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
		env.TimerPrecision = precision
	}
}

// WithSerializer overrides the default payload serializer used to marshal and
// unmarshal handler arguments and responses.
func WithSerializer(serializer serialize.Serializer) Option {
	return func(_ *cluster.Options) {
		env.Serializer = serializer
	}
}

// WithLabel assigns a human-readable label to the node in cluster metadata.
func WithLabel(label string) Option {
	return func(opt *cluster.Options) {
		opt.Label = label
	}
}

// WithIsWebsocket enables or disables WebSocket transport for client
// connections.
func WithIsWebsocket(enableWS bool) Option {
	return func(opt *cluster.Options) {
		opt.IsWebsocket = enableWS
	}
}

// WithHybridTransport enables single-port TCP and WebSocket multiplexing.
// Incoming connections are inspected on their first bytes and routed
// automatically to either the raw TCP handler or the WebSocket upgrader.
func WithHybridTransport(enable bool) Option {
	return func(opt *cluster.Options) {
		opt.IsHybrid = enable
	}
}

// WithTransport injects a custom cluster.Transport listener (for example,
// KCP, QUIC, or Unix domain sockets) for accepting client connections.
func WithTransport(t cluster.Transport) Option {
	return func(opt *cluster.Options) {
		opt.Transport = t
	}
}

// WithTSLConfig sets the TLS certificate and private key file paths for both
// native TCP TLS and WSS (WebSocket over TLS) listeners.
//
// Kept under its historical name for backward compatibility; see also
// WithTLSConfig.
func WithTSLConfig(certificate, key string) Option {
	return func(opt *cluster.Options) {
		opt.TSLCertificate = certificate
		opt.TSLKey = key
	}
}

// WithTLSConfig sets the TLS certificate and private key file paths for both
// native TCP TLS and WSS (WebSocket over TLS) listeners.
func WithTLSConfig(certificate, key string) Option {
	return WithTSLConfig(certificate, key)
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
func WithLogger(l log.Logger) Option {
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
// returns a non-nil error or panics during execution. The callback runs on the
// handler's scheduler goroutine so it may safely inspect the session or send an
// error response via s.Response.
func WithErrorHandler(fn func(s *session.Session, route string, err error)) Option {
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
// membership updates instead of Nano's built-in Master node.
func WithDiscovery(d cluster.Discovery) Option {
	return func(opt *cluster.Options) {
		opt.Discovery = d
	}
}

// WithNodeId configures the Snowflake node ID used to generate unique session
// IDs across multiple gate nodes. By default, the OS process ID is used.
func WithNodeId(nodeID uint64) Option {
	return func(_ *cluster.Options) {
		service.ResetNodeId(nodeID)
	}
}

// WithUnregisterCallback registers a hook invoked on the master node whenever a
// cluster member unregisters or times out.
func WithUnregisterCallback(fn func(member cluster.Member)) Option {
	return func(opt *cluster.Options) {
		opt.UnregisterCallback = fn
	}
}
