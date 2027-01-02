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

// Command e2e-server is a configurable Nano node binary used across unified,
// clustered, sharded, chaos, and concurrency E2E test topologies.
package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
)

type config struct {
	role               string
	listen             string
	seed               string
	clientAddr         string
	healthAddr         string
	label              string
	nodeID             uint64
	transport          string
	tlsSelfSigned      bool
	heartbeat          time.Duration
	handshakeTimeout   time.Duration
	rpcTimeout         time.Duration
	maxConnections     int64
	singleSession      bool
	writeBacklog       int
	writeFlushInterval time.Duration
	useDict            bool
	minClientVersion   string
	rejectIPPrefix     string
	customSharding     bool
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envBool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		b, err := strconv.ParseBool(v)
		if err == nil {
			return b
		}
	}
	return def
}

func envInt64(key string, def int64) int64 {
	if v := os.Getenv(key); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err == nil {
			return n
		}
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		d, err := time.ParseDuration(v)
		if err == nil {
			return d
		}
	}
	return def
}

func parseConfig() config {
	var c config
	flag.StringVar(&c.role, "role", envOr("NANO_ROLE", "unified"), "node role: unified, seed, edge, room, chat")
	flag.StringVar(&c.listen, "listen", envOr("NANO_LISTEN", ":34567"), "service listen address")
	flag.StringVar(&c.seed, "seed", envOr("NANO_SEED", ""), "seed service address")
	flag.StringVar(&c.clientAddr, "client-addr", envOr("NANO_CLIENT_ADDR", ""), "client listen address")
	flag.StringVar(&c.healthAddr, "health-addr", envOr("NANO_HEALTH_ADDR", ":18080"), "health/stats HTTP listen address")
	flag.StringVar(&c.label, "label", envOr("NANO_LABEL", "node"), "node label")
	flag.Uint64Var(&c.nodeID, "node-id", uint64(envInt64("NANO_NODE_ID", 1)), "Snowflake node ID")
	flag.StringVar(&c.transport, "transport", envOr("NANO_TRANSPORT", "tcp"), "client transport: tcp, ws, hybrid")
	flag.BoolVar(&c.tlsSelfSigned, "tls-self-signed", envBool("NANO_TLS_SELF_SIGNED", false), "generate ephemeral self-signed TLS cert")
	flag.DurationVar(&c.heartbeat, "heartbeat", envDuration("NANO_HEARTBEAT", 5*time.Second), "heartbeat interval")
	flag.DurationVar(&c.handshakeTimeout, "handshake-timeout", envDuration("NANO_HANDSHAKE_TIMEOUT", 0), "handshake timeout")
	flag.DurationVar(&c.rpcTimeout, "rpc-timeout", envDuration("NANO_RPC_TIMEOUT", 3*time.Second), "inter-node gRPC timeout")
	flag.Int64Var(&c.maxConnections, "max-connections", envInt64("NANO_MAX_CONNECTIONS", 0), "max concurrent client connections")
	flag.BoolVar(&c.singleSession, "single-session", envBool("NANO_SINGLE_SESSION", false), "kick older session on duplicate UID bind")
	flag.IntVar(&c.writeBacklog, "write-backlog", int(envInt64("NANO_WRITE_BACKLOG", 64)), "per-session write queue capacity")
	flag.DurationVar(&c.writeFlushInterval, "write-flush-interval", envDuration("NANO_WRITE_FLUSH_INTERVAL", 0), "TCP write coalescing flush interval")
	flag.BoolVar(&c.useDict, "use-dict", envBool("NANO_USE_DICT", false), "enable route dictionary compression")
	flag.StringVar(&c.minClientVersion, "min-client-version", envOr("NANO_MIN_CLIENT_VERSION", ""), "minimum client version required in handshake")
	flag.StringVar(&c.rejectIPPrefix, "reject-ip-prefix", envOr("NANO_REJECT_IP_PREFIX", ""), "reject client remote addresses with this prefix")
	flag.BoolVar(&c.customSharding, "custom-sharding", envBool("NANO_CUSTOM_SHARDING", false), "enable deterministic UID-modulo sharding on edge")
	flag.Parse()
	return c
}

// --- Shared Request / Response DTOs ---

type (
	LoginReq struct {
		UID int64  `json:"uid"`
		Tag string `json:"tag"`
	}
	IdentityResp struct {
		SID        int64  `json:"sid"`
		UID        int64  `json:"uid"`
		Node       string `json:"node"`
		RemoteAddr string `json:"remoteAddr"`
		Tag        string `json:"tag,omitempty"`
	}
	EchoReq struct {
		Text string `json:"text"`
	}
	EchoResp struct {
		Reply         string `json:"reply"`
		Node          string `json:"node"`
		MiddlewareTag string `json:"middlewareTag,omitempty"`
	}
	ErrorResp struct {
		Error string `json:"error"`
	}
	KickReq struct {
		Reason string `json:"reason"`
	}
	JoinReq struct {
		Room string `json:"room"`
		UID  int64  `json:"uid"`
		Tag  string `json:"tag"`
	}
	JoinResp struct {
		SID        int64   `json:"sid"`
		UID        int64   `json:"uid"`
		Node       string  `json:"node"`
		RemoteAddr string  `json:"remoteAddr"`
		Members    []int64 `json:"members"`
	}
	BroadcastReq struct {
		Room string `json:"room"`
		Text string `json:"text"`
	}
	BroadcastPush struct {
		Room string `json:"room"`
		From int64  `json:"from"`
		Text string `json:"text"`
		Node string `json:"node"`
	}
	BroadcastResp struct {
		Count int    `json:"count"`
		Node  string `json:"node"`
	}
	ComputeResp struct {
		Reply      string `json:"reply"`
		SID        int64  `json:"sid"`
		UID        int64  `json:"uid"`
		Node       string `json:"node"`
		RemoteAddr string `json:"remoteAddr"`
	}
	SerialIncReq struct {
		Key     string `json:"key"`
		DelayMs int    `json:"delayMs"`
	}
	SerialIncResp struct {
		Seq  int64  `json:"seq"`
		Node string `json:"node"`
	}
)

// --- Gate Service ---

type GateService struct {
	component.Base
	node string
}

func (g *GateService) Login(_ context.Context, s *session.Session, req *LoginReq) (*IdentityResp, error) {
	if req.UID > 0 {
		if err := s.Bind(req.UID); err != nil {
			return nil, err
		}
	}
	if req.Tag != "" {
		s.Set("tag", req.Tag)
	}
	return &IdentityResp{
		SID:        s.ID(),
		UID:        s.UID(),
		Node:       g.node,
		RemoteAddr: s.RemoteAddr().String(),
		Tag:        s.String("tag"),
	}, nil
}

func (g *GateService) WhoAmI(_ context.Context, s *session.Session, _ []byte) (*IdentityResp, error) {
	return &IdentityResp{
		SID:        s.ID(),
		UID:        s.UID(),
		Node:       g.node,
		RemoteAddr: s.RemoteAddr().String(),
		Tag:        s.String("tag"),
	}, nil
}

func (g *GateService) Echo(_ context.Context, s *session.Session, req *EchoReq) (*EchoResp, error) {
	return &EchoResp{
		Reply:         "echo:" + req.Text,
		Node:          g.node,
		MiddlewareTag: s.String("mw"),
	}, nil
}

func (g *GateService) Fail(_ context.Context, _ *session.Session, _ []byte) error {
	return errors.New("simulated handler failure")
}

func (g *GateService) Panic(_ context.Context, _ *session.Session, _ []byte) error {
	panic("simulated handler panic")
}

func (g *GateService) KickSelf(_ context.Context, s *session.Session, req *KickReq) error {
	return s.Kick(req.Reason)
}

func (g *GateService) CallRoom(ctx context.Context, s *session.Session, req *EchoReq) (*ComputeResp, error) {
	var resp ComputeResp
	if err := s.Call(ctx, "room.Compute", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (g *GateService) CallRoomFail(ctx context.Context, s *session.Session, _ []byte) (*ErrorResp, error) {
	err := s.Call(ctx, "room.Fail", &EchoReq{}, nil)
	if err != nil {
		return &ErrorResp{Error: err.Error()}, nil
	}
	return &ErrorResp{}, nil
}

func (g *GateService) RPCSurfaceErr(_ context.Context, s *session.Session, _ []byte) (*ErrorResp, error) {
	err := s.Notify("nonexistent.Method", &EchoReq{Text: "x"})
	if err != nil {
		return &ErrorResp{Error: err.Error()}, nil
	}
	return &ErrorResp{}, nil
}

// --- Room Service ---

type RoomService struct {
	component.Base
	node   string
	mu     sync.Mutex
	groups map[string]*nano.Group

	queue     *scheduler.KeyedQueue[string]
	seqMu     sync.Mutex
	sequences map[string]int64
}

func newRoomService(node string) *RoomService {
	return &RoomService{
		node:      node,
		groups:    make(map[string]*nano.Group),
		queue:     scheduler.NewKeyedQueue[string](),
		sequences: make(map[string]int64),
	}
}

func (r *RoomService) AfterInit() {
	session.Lifetime.OnClosed(func(s *session.Session) {
		r.mu.Lock()
		defer r.mu.Unlock()
		for _, g := range r.groups {
			_ = g.Leave(s)
		}
	})
}

func (r *RoomService) Shutdown() {
	r.queue.Close()
}

func (r *RoomService) getGroup(name string) *nano.Group {
	r.mu.Lock()
	defer r.mu.Unlock()
	g, ok := r.groups[name]
	if !ok {
		g = nano.NewGroup(name)
		r.groups[name] = g
	}
	return g
}

func (r *RoomService) Join(_ context.Context, s *session.Session, req *JoinReq) (*JoinResp, error) {
	if req.UID > 0 {
		if err := s.Bind(req.UID); err != nil {
			return nil, err
		}
	}
	if req.Tag != "" {
		s.Set("tag", req.Tag)
	}
	if err := s.Sync(); err != nil {
		return nil, err
	}
	roomName := req.Room
	if roomName == "" {
		roomName = "default"
	}
	g := r.getGroup(roomName)
	if err := g.Add(s); err != nil && !errors.Is(err, nano.ErrSessionDuplication) {
		return nil, err
	}
	return &JoinResp{
		SID:        s.ID(),
		UID:        s.UID(),
		Node:       r.node,
		RemoteAddr: s.RemoteAddr().String(),
		Members:    g.Members(),
	}, nil
}

func (r *RoomService) Broadcast(_ context.Context, s *session.Session, req *BroadcastReq) (*BroadcastResp, error) {
	roomName := req.Room
	if roomName == "" {
		roomName = "default"
	}
	g := r.getGroup(roomName)
	if err := g.Broadcast("onRoomMsg", &BroadcastPush{
		Room: roomName,
		From: s.UID(),
		Text: req.Text,
		Node: r.node,
	}); err != nil {
		return nil, err
	}
	return &BroadcastResp{
		Count: g.Count(),
		Node:  r.node,
	}, nil
}

func (r *RoomService) Compute(_ context.Context, s *session.Session, req *EchoReq) (*ComputeResp, error) {
	return &ComputeResp{
		Reply:      "computed:" + req.Text,
		SID:        s.ID(),
		UID:        s.UID(),
		Node:       r.node,
		RemoteAddr: s.RemoteAddr().String(),
	}, nil
}

func (r *RoomService) Fail(_ context.Context, _ *session.Session, _ []byte) error {
	return errors.New("room business failure")
}

func (r *RoomService) KickFromBackend(_ context.Context, s *session.Session, req *KickReq) error {
	return s.Kick(req.Reason)
}

func (r *RoomService) SerialInc(ctx context.Context, s *session.Session, req *SerialIncReq) error {
	key := req.Key
	if key == "" {
		key = fmt.Sprintf("uid:%d", s.UID())
	}
	delay := time.Duration(req.DelayMs) * time.Millisecond

	return r.queue.Enqueue(key, func() {
		if delay > 0 {
			time.Sleep(delay)
		}
		r.seqMu.Lock()
		r.sequences[key]++
		seq := r.sequences[key]
		r.seqMu.Unlock()

		scheduler.PostContext(ctx, func() {
			_ = s.Respond(ctx, &SerialIncResp{
				Seq:  seq,
				Node: r.node,
			})
		})
	})
}

// --- Chat Service ---

type ChatService struct {
	component.Base
	node string
}

func (c *ChatService) Info(_ context.Context, s *session.Session, _ []byte) (*IdentityResp, error) {
	return &IdentityResp{
		SID:        s.ID(),
		UID:        s.UID(),
		Node:       c.node,
		RemoteAddr: s.RemoteAddr().String(),
		Tag:        s.String("tag"),
	}, nil
}

func (c *ChatService) CallRoom(ctx context.Context, s *session.Session, req *EchoReq) (*ComputeResp, error) {
	var resp ComputeResp
	if err := s.Call(ctx, "room.Compute", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func generateSelfSignedCert() (string, string, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", err
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "nano-e2e"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		DNSNames:     []string{"localhost", "standalone-tls", "standalone-hybrid", "gate", "gate-1", "gate-2"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return "", "", err
	}
	keyBytes, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return "", "", err
	}
	dir, err := os.MkdirTemp("", "nano-e2e-tls-*")
	if err != nil {
		return "", "", err
	}
	certFile := filepath.Join(dir, "cert.pem")
	keyFile := filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		return "", "", err
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes}), 0o600); err != nil {
		return "", "", err
	}
	return certFile, keyFile, nil
}

func deterministicShardRoute(_ string, s *session.Session, members []*clusterpb.MemberInfo) *clusterpb.MemberInfo {
	if len(members) == 0 {
		return nil
	}
	sorted := make([]*clusterpb.MemberInfo, len(members))
	copy(sorted, members)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].ServiceAddr < sorted[j].ServiceAddr
	})
	key := s.UID()
	if key <= 0 {
		key = s.ID()
	}
	idx := key % int64(len(sorted))
	if idx < 0 {
		idx = -idx
	}
	return sorted[idx]
}

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	cfg := parseConfig()

	var handlerCount, rpcCount atomic.Int64
	metrics := &cluster.MetricsHooks{
		HandlerCompleted: func(_ string, _ time.Duration, _ error) { handlerCount.Add(1) },
		RPCCallCompleted: func(_ string, _ time.Duration, _ error) { rpcCount.Add(1) },
	}

	comps := component.NewRegistry()
	switch cfg.role {
	case "unified":
		comps.Register(&GateService{node: cfg.label}, component.WithName("gate"))
		comps.Register(newRoomService(cfg.label), component.WithName("room"))
		comps.Register(&ChatService{node: cfg.label}, component.WithName("chat"))
	case "seed":
		// Seed coordinates cluster membership.
	case "edge":
		comps.Register(&GateService{node: cfg.label}, component.WithName("gate"))
	case "room":
		comps.Register(newRoomService(cfg.label), component.WithName("room"))
	case "chat":
		comps.Register(&ChatService{node: cfg.label}, component.WithName("chat"))
	default:
		log.Fatalf("unknown role: %s", cfg.role)
	}

	opts := []nano.Option{
		nano.WithLabel(cfg.label),
		nano.WithRegistry(comps),
		nano.WithCodec(codec.JSON()),
		nano.WithHeartbeatInterval(cfg.heartbeat),
		nano.WithRPCTimeout(cfg.rpcTimeout),
		nano.WithWriteBacklog(cfg.writeBacklog),
		nano.WithNodeID(cfg.nodeID),
		nano.WithMetrics(metrics),
		nano.WithWSPath("/nano"),
		nano.WithCheckOrigin(func(_ *http.Request) bool { return true }),
		nano.WithMiddleware(func(next pipeline.HandlerFunc) pipeline.HandlerFunc {
			return func(ctx context.Context, s *session.Session, msg *pipeline.Message) error {
				s.Set("mw", "tagged:"+cfg.label)
				return next(ctx, s, msg)
			}
		}),
		nano.WithErrorHandler(func(ctx context.Context, s *session.Session, _ string, err error) {
			_ = s.Respond(ctx, &ErrorResp{Error: err.Error()})
		}),
	}

	if cfg.healthAddr != "" {
		opts = append(opts, nano.WithHealthAddr(cfg.healthAddr))
	}
	if cfg.handshakeTimeout > 0 {
		opts = append(opts, nano.WithHandshakeTimeout(cfg.handshakeTimeout))
	}
	if cfg.maxConnections > 0 {
		opts = append(opts, nano.WithMaxConnections(cfg.maxConnections))
	}
	if cfg.singleSession {
		opts = append(opts, nano.WithSingleSession("duplicate login"))
	}
	if cfg.writeFlushInterval > 0 {
		opts = append(opts, nano.WithWriteFlushInterval(cfg.writeFlushInterval))
	}
	if cfg.useDict {
		opts = append(opts, nano.WithDictionary(map[string]uint16{
			"gate.Login":       1,
			"gate.Echo":        2,
			"gate.WhoAmI":      3,
			"room.Join":        4,
			"room.Broadcast":   5,
			"onRoomMsg":        6,
			"room.Compute":     7,
			"room.SerialInc":   8,
			"chat.Info":        9,
			"gate.CallRoom":    10,
			"gate.KickSelf":    11,
			"room.KickBackend": 12,
		}))
	}
	if cfg.minClientVersion != "" {
		opts = append(opts, nano.WithHandshakeHandler(func(_ *session.Session, raw []byte) (any, error) {
			var req struct {
				Sys struct {
					Version string `json:"version"`
				} `json:"sys"`
			}
			_ = json.Unmarshal(raw, &req)
			if req.Sys.Version != "" && req.Sys.Version < cfg.minClientVersion {
				return nil, &cluster.HandshakeError{
					Code:    cluster.HandshakeCodeOldClient,
					Message: "client version too old",
				}
			}
			return map[string]string{
				"node": cfg.label,
				"role": cfg.role,
			}, nil
		}))
	}
	if cfg.rejectIPPrefix != "" {
		prefix := cfg.rejectIPPrefix
		opts = append(opts, nano.WithIPFilter(func(addr net.Addr) bool {
			if prefix == "*" {
				return false
			}
			return addr == nil || !strings.HasPrefix(addr.String(), prefix)
		}))
	}
	if cfg.tlsSelfSigned {
		certFile, keyFile, err := generateSelfSignedCert()
		if err != nil {
			log.Fatalf("generate self-signed cert failed: %v", err)
		}
		opts = append(opts, nano.WithTLS(certFile, keyFile))
	}
	if cfg.customSharding {
		opts = append(opts, nano.WithRemoteServiceRoute(deterministicShardRoute))
	}

	switch cfg.transport {
	case "ws":
		opts = append(opts, nano.WithWebSocket())
	case "hybrid":
		opts = append(opts, nano.WithHybridTransport())
	default:
		// TCP is the default transport.
	}

	switch cfg.role {
	case "unified":
		if cfg.clientAddr != "" {
			opts = append(opts, nano.WithClientAddr(cfg.clientAddr))
		}
	case "seed":
		opts = append(opts, nano.WithSeed())
	case "edge":
		opts = append(opts,
			nano.WithSeedAddr(cfg.seed, 500*time.Millisecond),
			nano.WithClientAddr(cfg.clientAddr),
		)
	case "room", "chat":
		opts = append(opts, nano.WithSeedAddr(cfg.seed, 500*time.Millisecond))
	}

	log.Printf("Starting e2e-server role=%s label=%s listen=%s client=%s seed=%s health=%s transport=%s",
		cfg.role, cfg.label, cfg.listen, cfg.clientAddr, cfg.seed, cfg.healthAddr, cfg.transport)
	if ca := os.Getenv("NANO_CLUSTER_CA_FILE"); ca != "" {
		opts = append(opts, nano.WithClusterMTLS(ca, os.Getenv("NANO_CLUSTER_CERT_FILE"), os.Getenv("NANO_CLUSTER_KEY_FILE")))
	}
	nano.Listen(cfg.listen, opts...)
}
