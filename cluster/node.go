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
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/internal/log"
	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

func rpcContext() (context.Context, context.CancelFunc) {
	if env.RPCTimeout > 0 {
		return context.WithTimeout(context.Background(), env.RPCTimeout)
	}
	return context.Background(), func() {}
}

// Canonical node role identifiers under Nano's Unified Node Architecture.
const (
	RoleUnified = "unified"
	RoleSeed    = "seed"
	RoleEdge    = "edge"
	RoleDomain  = "domain"
)

// Options holds the configuration parameters for a cluster Node.
type Options struct {
	Pipeline                pipeline.Pipeline
	Middlewares             []pipeline.Middleware
	IsSeed                  bool
	SeedAddr                string
	RetryInterval           time.Duration
	ClientAddr              string
	Components              *component.Registry
	Label                   string
	IsWebSocket             bool
	IsHybrid                bool
	Transport               Transport
	TLSCertificate          string
	TLSKey                  string
	OnMemberRemoved         func(Member)
	RemoteServiceRoute      RemoteServiceRoute
	SingleSession           bool
	SingleSessionKickReason string
	Metrics                 Metrics
	HealthAddr              string
	Discovery               Discovery
	GRPCOptions             []grpc.DialOption
	mtls                    *tlsFiles
	TrustedWebSocketProxies []netip.Prefix
}

// Node represents a single runtime instance under Nano's Unified Node
// Architecture (Unified, Seed, Edge, or Domain). It hosts local components,
// accepts optional client connections, and forwards requests to remote cluster
// members over gRPC.
type Node struct {
	clusterpb.UnimplementedMemberServer
	Options
	ServiceAddr string // gRPC service listen address

	cluster   *cluster
	handler   *Handler
	server    *grpc.Server
	rpcClient *rpcClient

	mu          sync.RWMutex
	sessions    map[int64]*session.Session
	uidSessions map[int64]map[int64]*session.Session

	listenerMu     sync.Mutex
	clientListener net.Listener
	clientHTTP     *http.Server
	healthServer   *http.Server
	ready          atomic.Bool

	once            sync.Once
	bindHookOnce    sync.Once
	closeHookCancel func()
	keepaliveExit   chan struct{}
}

// Startup registers components, initializes cluster membership and gRPC
// transport, runs component Init/AfterInit hooks, and starts the client
// listener when ClientAddr is configured.
func (n *Node) Startup() error {
	if n.ServiceAddr == "" {
		return errors.New("cluster: service address cannot be empty")
	}
	cfg, err := n.clusterTLS()
	if err != nil {
		return err
	}
	n.sessions = make(map[int64]*session.Session)
	n.uidSessions = make(map[int64]map[int64]*session.Session)
	n.ensureBindHook()
	n.cluster = newCluster(n)
	n.handler = NewHandler(n, n.Pipeline)
	n.handler.middlewares = append(n.handler.middlewares, n.Middlewares...)
	n.handler.metrics = n.Metrics

	components := n.Components.List()
	for _, c := range components {
		if err := n.handler.register(c.Comp, c.Opts); err != nil {
			n.cluster.stop()
			n.handler.closeSchedulers()
			return err
		}
	}
	n.closeHookCancel = session.Lifetime.OnClosedCancel(n.handler.dispatchSessionClosed)

	cache()
	if err := n.initNode(cfg); err != nil {
		// Component Init has not run. Do not call shutdown hooks or unregister
		// a peer whose admission never completed.
		n.cluster.stop()
		if n.Discovery != nil {
			_ = n.Discovery.Close()
		}
		if n.rpcClient != nil {
			n.rpcClient.closePool()
		}
		n.closeHookCancel()
		n.closeHookCancel = nil
		n.handler.closeSchedulers()
		return err
	}

	for _, c := range components {
		c.Comp.Init()
	}
	for _, c := range components {
		c.Comp.AfterInit()
	}

	// A ready node must already own the port. In particular, the startup
	// log is used by clients as a signal to connect immediately.
	if n.ClientAddr != "" {
		if err := n.startClient(); err != nil {
			// Components, membership and the RPC server are already live.
			n.Shutdown()
			return fmt.Errorf("cluster: start client listener: %w", err)
		}
	}
	n.ready.Store(true)

	if n.HealthAddr != "" {
		srv := &http.Server{
			Addr:              n.HealthAddr,
			Handler:           n.HealthHandler(),
			ReadHeaderTimeout: 5 * time.Second,
		}
		n.listenerMu.Lock()
		n.healthServer = srv
		n.listenerMu.Unlock()
		go func() {
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Println("Health server stopped:", err.Error())
			}
		}()
	}

	return nil
}

// Role returns the node's canonical role under Nano's Unified Node Architecture:
// "unified", "seed", "edge", or "domain".
func (n *Node) Role() string {
	if !n.IsSeed && n.SeedAddr == "" && n.Discovery == nil {
		return RoleUnified
	}
	if n.IsSeed && n.Discovery == nil {
		if n.ClientAddr != "" {
			return RoleUnified
		}
		return RoleSeed
	}
	if n.ClientAddr != "" {
		return RoleEdge
	}
	return RoleDomain
}

// Handler returns the node's Handler.
func (n *Node) Handler() *Handler {
	return n.handler
}

func (n *Node) initNode(cfg *tls.Config) (err error) {
	// Run in unified mode without gRPC when neither seed, seed address, nor
	// external discovery is configured.
	if !n.IsSeed && n.SeedAddr == "" && n.Discovery == nil {
		return nil
	}

	listener, err := net.Listen("tcp", n.ServiceAddr)
	if err != nil {
		return err
	}

	if cfg != nil {
		n.server = grpc.NewServer(grpc.Creds(credentials.NewTLS(cfg)), grpc.UnaryInterceptor(n.verifyMembership))
		n.rpcClient = &rpcClient{
			secure:  true,
			pools:   make(map[string]*connPool),
			options: []grpc.DialOption{grpc.WithTransportCredentials(credentials.NewTLS(cfg))},
		}
	} else {
		n.server = grpc.NewServer()
		n.rpcClient = newRPCClient(n.GRPCOptions...)
	}
	defer func() {
		if err != nil {
			n.server.Stop()
			// Serve may not have taken ownership of the listener yet.
			_ = listener.Close()
		}
	}()
	clusterpb.RegisterMemberServer(n.server, n)

	selfInfo := &clusterpb.MemberInfo{
		Label:       n.Label,
		ServiceAddr: n.ServiceAddr,
		Services:    n.handler.LocalService(),
	}

	if n.IsSeed && n.Discovery == nil {
		clusterpb.RegisterSeedServer(n.server, n.cluster)
		member := &Member{
			isSeed:     true,
			memberInfo: selfInfo,
		}
		n.cluster.mu.Lock()
		n.cluster.members = append(n.cluster.members, member)
		n.cluster.mu.Unlock()
		n.cluster.setRPCClient(n.rpcClient)
	}

	go func() {
		if err := n.server.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			log.Fatalf("Failed to start gRPC server: %v", err)
		}
	}()

	if n.Discovery != nil {
		n.Discovery.Watch(
			func(m *clusterpb.MemberInfo) {
				if m == nil || m.ServiceAddr == n.ServiceAddr {
					return
				}
				n.handler.addRemoteService(m)
				n.cluster.addMember(m)
			},
			func(serviceAddr string) {
				if serviceAddr == "" || serviceAddr == n.ServiceAddr {
					return
				}
				_, _ = n.DelMember(context.Background(), &clusterpb.DelMemberRequest{
					ServiceAddr: serviceAddr,
				})
			},
		)

		ctx, cancel := rpcContext()
		peers, err := n.Discovery.Register(ctx, selfInfo)
		cancel()
		if err != nil {
			return err
		}
		var remotePeers []*clusterpb.MemberInfo
		for _, m := range peers {
			if m != nil && m.ServiceAddr != n.ServiceAddr {
				remotePeers = append(remotePeers, m)
			}
		}
		n.handler.initRemoteService(remotePeers)
		n.cluster.initMembers(remotePeers)
		return nil
	}

	if !n.IsSeed {
		pool, err := n.rpcClient.getConnPool(n.SeedAddr)
		if err != nil {
			return err
		}
		client := clusterpb.NewSeedClient(pool.Get())
		request := &clusterpb.RegisterRequest{
			MemberInfo: selfInfo,
		}
		for {
			ctx, cancel := rpcContext()
			resp, err := client.Register(ctx, request)
			cancel()
			if err == nil {
				n.handler.initRemoteService(resp.Members)
				n.cluster.initMembers(resp.Members)
				break
			}
			log.Println("Failed to register node with seed:", err, "retrying in", n.RetryInterval.String())
			time.Sleep(n.RetryInterval)
		}
		n.once.Do(n.keepalive)
	}
	return nil
}

// Shutdown invokes component BeforeShutdown and Shutdown hooks in reverse
// registration order, unregisters from the cluster seed or discovery backend
// if applicable, and stops internal goroutines, RPC pools, and the gRPC server.
func (n *Node) Shutdown() {
	n.ready.Store(false)

	components := n.Components.List()
	for i := len(components) - 1; i >= 0; i-- {
		components[i].Comp.BeforeShutdown()
	}
	for i := len(components) - 1; i >= 0; i-- {
		components[i].Comp.Shutdown()
	}

	if n.keepaliveExit != nil {
		close(n.keepaliveExit)
	}
	if n.cluster != nil {
		n.cluster.stop()
	}

	// Gracefully close active client sessions and notify visited domain nodes
	// before unregistering and tearing down the outbound RPC pool.
	if n.ClientAddr != "" {
		n.mu.Lock()
		active := make([]*session.Session, 0, len(n.sessions))
		for _, s := range n.sessions {
			active = append(active, s)
		}
		n.sessions = make(map[int64]*session.Session)
		n.uidSessions = make(map[int64]map[int64]*session.Session)
		n.mu.Unlock()

		for _, s := range active {
			if n.rpcClient != nil {
				req := &clusterpb.SessionClosedRequest{SessionId: s.ID()}
				for _, remote := range s.Router().Addresses() {
					if remote == "" || remote == n.ServiceAddr {
						continue
					}
					pool, err := n.rpcClient.getConnPool(remote)
					if err != nil {
						continue
					}
					cli := clusterpb.NewMemberClient(pool.Get())
					ctx, cancel := rpcContext()
					_, _ = cli.SessionClosed(ctx, req)
					cancel()
				}
			}
			s.Close()
		}
	}

	if n.Discovery != nil {
		ctx, cancel := rpcContext()
		if err := n.Discovery.Unregister(ctx, n.ServiceAddr); err != nil {
			log.Println("Failed to unregister node from discovery:", err)
		}
		cancel()
		if err := n.Discovery.Close(); err != nil {
			log.Println("Failed to close discovery:", err)
		}
	} else if !n.IsSeed && n.SeedAddr != "" && n.rpcClient != nil {
		pool, err := n.rpcClient.getConnPool(n.SeedAddr)
		if err != nil {
			log.Println("Failed to retrieve seed connection pool:", err)
		} else {
			client := clusterpb.NewSeedClient(pool.Get())
			request := &clusterpb.UnregisterRequest{
				ServiceAddr: n.ServiceAddr,
			}
			ctx, cancel := rpcContext()
			_, err = client.Unregister(ctx, request)
			cancel()
			if err != nil {
				log.Println("Failed to unregister node from seed:", err)
			}
		}
	}

	if n.rpcClient != nil {
		n.rpcClient.closePool()
	}
	n.listenerMu.Lock()
	if n.clientListener != nil {
		_ = n.clientListener.Close()
		n.clientListener = nil
	}
	clientHTTP := n.clientHTTP
	n.clientHTTP = nil
	healthSrv := n.healthServer
	n.healthServer = nil
	n.listenerMu.Unlock()
	if clientHTTP != nil {
		_ = clientHTTP.Close()
	}
	if healthSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = healthSrv.Shutdown(ctx)
		cancel()
	}
	if n.server != nil {
		n.server.GracefulStop()
	}
	if n.closeHookCancel != nil {
		n.closeHookCancel()
		n.closeHookCancel = nil
	}
	if n.handler != nil {
		n.handler.closeSchedulers()
	}
}

func (n *Node) listenTCP() (net.Listener, error) {
	if n.Transport != nil {
		return n.Transport.Listen(n.ClientAddr)
	}
	return TCPTransport{
		CertFile: n.TLSCertificate,
		KeyFile:  n.TLSKey,
	}.Listen(n.ClientAddr)
}

func (n *Node) setClientListener(ln net.Listener) {
	n.listenerMu.Lock()
	n.clientListener = ln
	n.listenerMu.Unlock()
}

func (n *Node) startClient() error {
	if n.IsWebSocket && !n.IsHybrid {
		var cert *tls.Certificate
		if n.TLSCertificate != "" || n.TLSKey != "" {
			pair, err := tls.LoadX509KeyPair(n.TLSCertificate, n.TLSKey)
			if err != nil {
				return err
			}
			cert = &pair
		}
		ln, err := net.Listen("tcp", n.ClientAddr)
		if err != nil {
			return err
		}
		n.setClientListener(ln)
		if cert == nil {
			n.startWS(ln)
		} else {
			n.startWSTLS(ln, *cert)
		}
		return nil
	}

	ln, err := n.listenTCP()
	if err != nil {
		return err
	}
	n.setClientListener(ln)
	if n.IsHybrid {
		go n.serveHybrid(ln)
	} else {
		go n.serveTCP(ln)
	}
	return nil
}

func (n *Node) serveTCP(listener net.Listener) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			log.Println(err.Error())
			continue
		}

		go n.handler.handle(conn)
	}
}

// Keep the upgrade route local to this listener. The demos register static
// routes on the default mux; a root WebSocket route must not hide them.
func webSocketMux(upgrade http.HandlerFunc) http.Handler {
	path := "/" + strings.TrimPrefix(env.WSPath, "/")
	fallback := http.DefaultServeMux
	mux := http.NewServeMux()
	if path != "/" {
		mux.HandleFunc(path, upgrade)
		mux.Handle("/", fallback)
	} else {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if _, pattern := fallback.Handler(r); pattern != "" {
				fallback.ServeHTTP(w, r)
				return
			}
			upgrade(w, r)
		})
	}
	return mux
}

func (n *Node) startWS(ln net.Listener) {
	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin:     env.CheckOrigin,
	}

	mux := webSocketMux(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Println(fmt.Sprintf("WebSocket upgrade failed, URI=%s, Error=%s", r.RequestURI, err.Error()))
			return
		}

		n.handler.handleWS(conn, r.Header.Values("X-Forwarded-For"))
	})

	n.serveClientHTTP(ln, &http.Server{Handler: mux})
}

func (n *Node) startWSTLS(ln net.Listener, cert tls.Certificate) {
	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin:     env.CheckOrigin,
	}

	mux := webSocketMux(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Println(fmt.Sprintf("WebSocket TLS upgrade failed, URI=%s, Error=%s", r.RequestURI, err.Error()))
			return
		}

		n.handler.handleWS(conn, r.Header.Values("X-Forwarded-For"))
	})

	n.serveClientHTTP(ln, &http.Server{
		Handler:   mux,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12},
	})
}

func (n *Node) serveClientHTTP(ln net.Listener, srv *http.Server) {
	n.listenerMu.Lock()
	n.clientHTTP = srv
	n.listenerMu.Unlock()
	go func() {
		var err error
		if srv.TLSConfig == nil {
			err = srv.Serve(ln)
		} else {
			err = srv.ServeTLS(ln, "", "")
		}
		if err != nil && !errors.Is(err, net.ErrClosed) && !errors.Is(err, http.ErrServerClosed) {
			n.ready.Store(false)
			log.Println("WebSocket server stopped:", err.Error())
		}
	}()
}

func (n *Node) ensureBindHook() {
	n.bindHookOnce.Do(func() {
		session.Lifetime.OnBound(n.onSessionBound)
	})
}

func (n *Node) onSessionBound(s *session.Session, oldUID, newUID int64) {
	n.mu.Lock()
	if n.sessions[s.ID()] != s {
		n.mu.Unlock()
		return
	}
	if n.uidSessions == nil {
		n.uidSessions = make(map[int64]map[int64]*session.Session)
	}
	if oldUID > 0 {
		if set := n.uidSessions[oldUID]; set != nil {
			delete(set, s.ID())
			if len(set) == 0 {
				delete(n.uidSessions, oldUID)
			}
		}
	}
	var toKick []*session.Session
	if newUID > 0 {
		if n.SingleSession {
			for sid, existing := range n.uidSessions[newUID] {
				if sid != s.ID() {
					toKick = append(toKick, existing)
					delete(n.uidSessions[newUID], sid)
				}
			}
		}
		if n.uidSessions[newUID] == nil {
			n.uidSessions[newUID] = make(map[int64]*session.Session)
		}
		n.uidSessions[newUID][s.ID()] = s
	}
	reason := n.SingleSessionKickReason
	if reason == "" {
		reason = "duplicate login"
	}
	n.mu.Unlock()

	for _, old := range toKick {
		_ = old.Kick(reason)
	}
}

// SessionsByUID returns a snapshot of all active sessions on this node bound
// to uid.
func (n *Node) SessionsByUID(uid int64) []*session.Session {
	n.mu.RLock()
	defer n.mu.RUnlock()
	set := n.uidSessions[uid]
	if len(set) == 0 {
		return nil
	}
	out := make([]*session.Session, 0, len(set))
	for _, s := range set {
		out = append(out, s)
	}
	return out
}

// KickByUID kicks every active session bound to uid on this node with reason.
func (n *Node) KickByUID(uid int64, reason string) error {
	sessions := n.SessionsByUID(uid)
	var errs []error
	for _, s := range sessions {
		if err := s.Kick(reason); err != nil && !errors.Is(err, ErrSessionClosed) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (n *Node) storeSession(s *session.Session) {
	n.ensureBindHook()
	n.mu.Lock()
	if n.sessions == nil {
		n.sessions = make(map[int64]*session.Session)
	}
	if n.uidSessions == nil {
		n.uidSessions = make(map[int64]map[int64]*session.Session)
	}
	n.sessions[s.ID()] = s
	if uid := s.UID(); uid > 0 {
		if n.uidSessions[uid] == nil {
			n.uidSessions[uid] = make(map[int64]*session.Session)
		}
		n.uidSessions[uid][s.ID()] = s
	}
	n.mu.Unlock()
}

func (n *Node) findSession(sid int64) *session.Session {
	n.mu.RLock()
	s := n.sessions[sid]
	n.mu.RUnlock()
	return s
}

func (n *Node) deleteSession(sid int64) {
	n.mu.Lock()
	if s, ok := n.sessions[sid]; ok {
		delete(n.sessions, sid)
		if uid := s.UID(); uid > 0 {
			if set := n.uidSessions[uid]; set != nil {
				delete(set, sid)
				if len(set) == 0 {
					delete(n.uidSessions, uid)
				}
			}
		}
	}
	n.mu.Unlock()
}

func (n *Node) findOrCreateSession(sid int64, edgeAddr string, uid int64, clientAddr string) (*session.Session, error) {
	n.mu.RLock()
	s, found := n.sessions[sid]
	n.mu.RUnlock()
	if !found {
		conns, err := n.rpcClient.getConnPool(edgeAddr)
		if err != nil {
			return nil, err
		}
		ac := &acceptor{
			sid:         sid,
			edgeClient:  clusterpb.NewMemberClient(conns.Get()),
			rpcHandler:  n.handler.remoteProcess,
			callHandler: n.handler.callProcess,
			edgeAddr:    edgeAddr,
			remoteAddr:  clientAddr,
		}
		s = session.NewWithID(sid, ac)
		ac.session = s
		n.mu.Lock()
		if existing, exists := n.sessions[sid]; exists {
			s = existing
		} else {
			n.sessions[sid] = s
		}
		n.mu.Unlock()
	}
	if uid > 0 && s.UID() != uid {
		_ = s.Bind(uid)
		s.MarkClean()
	}
	return s, nil
}

// HandleRequest implements clusterpb.MemberServer.
func (n *Node) HandleRequest(_ context.Context, req *clusterpb.RequestMessage) (*clusterpb.MemberHandleResponse, error) {
	handler, found := n.handler.localHandlers[req.Route]
	if !found {
		return nil, fmt.Errorf("cluster: service not found on current node: %s", req.Route)
	}
	s, err := n.findOrCreateSession(req.SessionId, req.EdgeAddr, req.Uid, req.RemoteAddr)
	if err != nil {
		return nil, err
	}
	msg := &message.Message{
		Type:  message.Request,
		ID:    req.Id,
		Route: req.Route,
		Data:  req.Data,
	}
	n.handler.localProcess(handler, req.Id, s, msg)
	return &clusterpb.MemberHandleResponse{}, nil
}

// HandleNotify implements clusterpb.MemberServer.
func (n *Node) HandleNotify(_ context.Context, req *clusterpb.NotifyMessage) (*clusterpb.MemberHandleResponse, error) {
	handler, found := n.handler.localHandlers[req.Route]
	if !found {
		return nil, fmt.Errorf("cluster: service not found on current node: %s", req.Route)
	}
	s, err := n.findOrCreateSession(req.SessionId, req.EdgeAddr, req.Uid, req.RemoteAddr)
	if err != nil {
		return nil, err
	}
	msg := &message.Message{
		Type:  message.Notify,
		Route: req.Route,
		Data:  req.Data,
	}
	n.handler.localProcess(handler, 0, s, msg)
	return &clusterpb.MemberHandleResponse{}, nil
}

// HandleCall implements clusterpb.MemberServer by dispatching a synchronous
// session-scoped request-response RPC on this node's scheduler and returning
// the serialized response bytes or error string.
func (n *Node) HandleCall(ctx context.Context, req *clusterpb.RequestMessage) (*clusterpb.CallResponse, error) {
	handler, found := n.handler.localHandlers[req.Route]
	if !found {
		return &clusterpb.CallResponse{
			Error: fmt.Sprintf("cluster: service not found on current node: %s", req.Route),
		}, nil
	}
	s, err := n.findOrCreateSession(req.SessionId, req.EdgeAddr, req.Uid, req.RemoteAddr)
	if err != nil {
		return nil, err
	}
	msg := &message.Message{
		Type:  message.Request,
		ID:    req.Id,
		Route: req.Route,
		Data:  req.Data,
	}

	index := strings.LastIndex(req.Route, ".")
	if index < 0 {
		return &clusterpb.CallResponse{
			Error: fmt.Sprintf("cluster: invalid route %s", req.Route),
		}, nil
	}
	service := req.Route[:index]
	var targetSched scheduler.Scheduler = scheduler.Global()
	if svc, ok := n.handler.localServices[service]; ok {
		targetSched = svc.ResolveScheduler(s)
	}

	type callResult struct {
		data []byte
		err  error
	}
	resCh := make(chan callResult, 1)
	targetSched.Schedule(func() {
		data, callErr := n.handler.invokeLocalCall(ctx, targetSched, handler, s, msg)
		resCh <- callResult{data: data, err: callErr}
	})

	select {
	case res := <-resCh:
		if res.err != nil {
			return &clusterpb.CallResponse{Error: res.err.Error()}, nil
		}
		return &clusterpb.CallResponse{Data: res.data}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// HandlePush implements clusterpb.MemberServer.
func (n *Node) HandlePush(_ context.Context, req *clusterpb.PushMessage) (*clusterpb.MemberHandleResponse, error) {
	s := n.findSession(req.SessionId)
	if s == nil {
		return &clusterpb.MemberHandleResponse{}, fmt.Errorf("cluster: session not found: %d", req.SessionId)
	}
	return &clusterpb.MemberHandleResponse{}, s.Push(req.Route, req.Data)
}

// HandleBatchPush implements clusterpb.MemberServer by fanning out a single
// pre-serialized payload to multiple local sessions on this edge node.
func (n *Node) HandleBatchPush(_ context.Context, req *clusterpb.BatchPushMessage) (*clusterpb.BatchPushResponse, error) {
	resp := &clusterpb.BatchPushResponse{}
	for _, sid := range req.SessionIds {
		s := n.findSession(sid)
		if s == nil {
			resp.FailedSessionIds = append(resp.FailedSessionIds, sid)
			continue
		}
		if err := s.Push(req.Route, req.Data); err != nil {
			resp.FailedSessionIds = append(resp.FailedSessionIds, sid)
		}
	}
	return resp, nil
}

// HandleResponse implements clusterpb.MemberServer.
func (n *Node) HandleResponse(_ context.Context, req *clusterpb.ResponseMessage) (*clusterpb.MemberHandleResponse, error) {
	s := n.findSession(req.SessionId)
	if s == nil {
		return &clusterpb.MemberHandleResponse{}, fmt.Errorf("cluster: session not found: %d", req.SessionId)
	}
	return &clusterpb.MemberHandleResponse{}, s.NetworkEntity().RespondMID(req.Id, req.Data)
}

// NewMember implements clusterpb.MemberServer.
func (n *Node) NewMember(_ context.Context, req *clusterpb.NewMemberRequest) (*clusterpb.NewMemberResponse, error) {
	n.handler.addRemoteService(req.MemberInfo)
	n.cluster.addMember(req.MemberInfo)
	return &clusterpb.NewMemberResponse{}, nil
}

// DelMember implements clusterpb.MemberServer.
func (n *Node) DelMember(_ context.Context, req *clusterpb.DelMemberRequest) (*clusterpb.DelMemberResponse, error) {
	log.Println("Remove cluster member:", req.String())
	if n.handler != nil {
		n.handler.delMember(req.ServiceAddr)
	}
	if n.cluster != nil {
		n.cluster.delMember(req.ServiceAddr)
	}
	// Invalidate sticky routes pointing at the removed member across active sessions.
	n.mu.RLock()
	for _, s := range n.sessions {
		s.Router().DeleteAddress(req.ServiceAddr)
	}
	n.mu.RUnlock()
	return &clusterpb.DelMemberResponse{}, nil
}

// SessionClosed implements clusterpb.MemberServer.
func (n *Node) SessionClosed(_ context.Context, req *clusterpb.SessionClosedRequest) (*clusterpb.SessionClosedResponse, error) {
	n.mu.Lock()
	s, found := n.sessions[req.SessionId]
	delete(n.sessions, req.SessionId)
	n.mu.Unlock()
	if found {
		if n.rpcClient != nil {
			for _, remote := range s.Router().Addresses() {
				if remote == "" || remote == n.ServiceAddr {
					continue
				}
				pool, err := n.rpcClient.getConnPool(remote)
				if err != nil {
					continue
				}
				cli := clusterpb.NewMemberClient(pool.Get())
				ctx, cancel := rpcContext()
				_, _ = cli.SessionClosed(ctx, req)
				cancel()
			}
		}
		scheduler.Post(func() { session.Lifetime.Close(s) })
	}
	return &clusterpb.SessionClosedResponse{}, nil
}

// CloseSession implements clusterpb.MemberServer.
func (n *Node) CloseSession(_ context.Context, req *clusterpb.CloseSessionRequest) (*clusterpb.CloseSessionResponse, error) {
	n.mu.Lock()
	s, found := n.sessions[req.SessionId]
	delete(n.sessions, req.SessionId)
	n.mu.Unlock()
	if found {
		if req.Kick || req.Reason != "" {
			_ = s.Kick(req.Reason)
		} else {
			s.Close()
		}
	}
	return &clusterpb.CloseSessionResponse{}, nil
}

// SyncSession implements clusterpb.MemberServer by updating the bound UID and
// state of the target edge session.
func (n *Node) SyncSession(_ context.Context, req *clusterpb.SyncSessionRequest) (*clusterpb.SyncSessionResponse, error) {
	s := n.findSession(req.SessionId)
	if s == nil {
		return &clusterpb.SyncSessionResponse{}, fmt.Errorf("cluster: session not found: %d", req.SessionId)
	}
	// Decode and validate the entire operation before firing any bind hooks.
	delta := len(req.Upserts) != 0 || len(req.DeletedKeys) != 0
	var data map[string]any
	if len(req.State) != 0 {
		if delta {
			return nil, errors.New("cluster: session snapshot and delta cannot be combined")
		}
		if err := json.Unmarshal(req.State, &data); err != nil {
			return nil, err
		}
	} else if len(req.Upserts) > 0 {
		data = make(map[string]any, len(req.Upserts))
		for key, raw := range req.Upserts {
			var value any
			if err := json.Unmarshal(raw, &value); err != nil {
				return nil, err
			}
			data[key] = value
		}
	}
	for _, key := range req.DeletedKeys {
		if _, present := data[key]; present {
			return nil, errors.New("cluster: session key cannot be both updated and deleted")
		}
	}
	if req.Uid > 0 {
		if err := s.Bind(req.Uid); err != nil {
			return nil, err
		}
	}
	if delta {
		// Per-key writes avoid overwriting concurrent updates to unrelated keys.
		for key, value := range data {
			s.Set(key, value)
		}
		for _, key := range req.DeletedKeys {
			s.Delete(key)
		}
	} else if len(req.State) > 0 {
		s.Restore(data)
	}
	return &clusterpb.SyncSessionResponse{DeltaApplied: delta}, nil
}

func (n *Node) keepalive() {
	if n.keepaliveExit == nil {
		n.keepaliveExit = make(chan struct{})
	}
	if n.SeedAddr == "" || n.IsSeed {
		return
	}
	heartbeat := func() {
		pool, err := n.rpcClient.getConnPool(n.SeedAddr)
		if err != nil {
			log.Println("Failed to get seed RPC connection pool:", err)
			return
		}
		seedCli := clusterpb.NewSeedClient(pool.Get())
		ctx, cancel := rpcContext()
		_, err = seedCli.Heartbeat(ctx, &clusterpb.HeartbeatRequest{
			MemberInfo: &clusterpb.MemberInfo{
				Label:       n.Label,
				ServiceAddr: n.ServiceAddr,
				Services:    n.handler.LocalService(),
			},
		})
		cancel()
		if err != nil {
			log.Println("Failed to send member heartbeat:", err)
		}
	}
	go func() {
		ticker := time.NewTicker(env.Heartbeat)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				heartbeat()
			case <-n.keepaliveExit:
				log.Println("Stopped member node heartbeat")
				return
			}
		}
	}()
}
