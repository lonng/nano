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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"reflect"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/internal/framing"
	"github.com/nano-ecosystem/nano/internal/log"
	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/internal/packet"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
)

var (
	hrd         []byte // cached handshake response packet (with dictionary)
	hrdNoDict   []byte // cached handshake response packet (without dictionary)
	dictVersion string // deterministic hash of route dictionary, empty if no dict
	hbd         []byte // cached heartbeat packet
)

type rpcHandler func(session *session.Session, msg *message.Message, noCopy bool) error

type callHandler func(ctx context.Context, s *session.Session, route string, req, resp any) error

// RemoteServiceRoute selects which remote cluster member handles a
// request for service on behalf of session. Returning nil drops the request.
type RemoteServiceRoute func(service string, session *session.Session, members []*clusterpb.MemberInfo) *clusterpb.MemberInfo

func computeDictVersion(dict map[string]uint16) string {
	keys := make([]string, 0, len(dict))
	for k := range dict {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	h := sha256.New()
	for _, k := range keys {
		_, _ = fmt.Fprintf(h, "%s=%d;", k, dict[k])
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func buildHandshakeResponse(includeDict bool, user any) ([]byte, error) {
	sys := map[string]any{
		"heartbeat":  env.Heartbeat.Seconds(),
		"servertime": time.Now().UTC().Unix(),
	}
	if dict, ok := message.GetDictionary(); ok {
		sys["dictVersion"] = dictVersion
		if includeDict {
			sys["dict"] = dict
		}
	}

	hrdata := map[string]any{
		"code": HandshakeCodeOK,
		"sys":  sys,
	}
	if user != nil {
		hrdata["user"] = user
	}

	data, err := json.Marshal(hrdata)
	if err != nil {
		return nil, err
	}
	return framing.Encode(packet.Handshake, data)
}

func encodeHandshakeError(err error) ([]byte, error) {
	code := HandshakeCodeError
	var hsErr *HandshakeError
	if errors.As(err, &hsErr) && hsErr.Code != 0 {
		code = hsErr.Code
	}
	res := map[string]any{"code": code}
	if hsErr != nil && hsErr.Message != "" {
		res["message"] = hsErr.Message
	}
	data, marshalErr := json.Marshal(res)
	if marshalErr != nil {
		return nil, marshalErr
	}
	return framing.Encode(packet.Handshake, data)
}

func extractClientDictVersion(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	var req struct {
		Sys struct {
			DictVersion string `json:"dictVersion"`
		} `json:"sys"`
	}
	if err := json.Unmarshal(data, &req); err != nil {
		return ""
	}
	return req.Sys.DictVersion
}

func cache() {
	if dict, ok := message.GetDictionary(); ok {
		dictVersion = computeDictVersion(dict)
	} else {
		dictVersion = ""
	}

	var err error
	hrd, err = buildHandshakeResponse(true, nil)
	if err != nil {
		panic(err)
	}

	hrdNoDict, err = buildHandshakeResponse(false, nil)
	if err != nil {
		panic(err)
	}

	hbd, err = framing.Encode(packet.Heartbeat, nil)
	if err != nil {
		panic(err)
	}
}

// Handler dispatches incoming client connections and packets to local
// component handlers or forwards them to remote cluster nodes.
type Handler struct {
	localServices map[string]*component.Service
	serviceOrder  []*component.Service
	localHandlers map[string]*component.Handler

	mu             sync.RWMutex
	remoteServices map[string][]*clusterpb.MemberInfo

	pipeline    pipeline.Pipeline
	middlewares []pipeline.Middleware
	metrics     Metrics
	currentNode *Node
	serverDone  <-chan struct{}
}

// NewHandler creates a Handler bound to currentNode and an optional
// message interceptor pipeline.
func NewHandler(currentNode *Node, p pipeline.Pipeline) *Handler {
	return &Handler{
		localServices:  make(map[string]*component.Service),
		localHandlers:  make(map[string]*component.Handler),
		remoteServices: make(map[string][]*clusterpb.MemberInfo),
		pipeline:       p,
		currentNode:    currentNode,
		serverDone:     env.Done(),
	}
}

func (h *Handler) register(comp component.Component, opts []component.Option) error {
	s := component.NewService(comp, opts)

	if _, ok := h.localServices[s.Name]; ok {
		s.CloseScheduler()
		return fmt.Errorf("cluster: service already defined: %s", s.Name)
	}

	if err := s.ExtractHandler(); err != nil {
		s.CloseScheduler()
		return err
	}

	h.localServices[s.Name] = s
	h.serviceOrder = append(h.serviceOrder, s)
	for name, handler := range s.Handlers {
		n := fmt.Sprintf("%s.%s", s.Name, name)
		log.Println("Register local handler:", n)
		h.localHandlers[n] = handler
	}
	return nil
}

func (h *Handler) closeSchedulers() {
	for i := len(h.serviceOrder) - 1; i >= 0; i-- {
		h.serviceOrder[i].CloseScheduler()
	}
}

func (h *Handler) dispatchSessionClosed(s *session.Session) {
	if s == nil {
		return
	}
	for _, svc := range h.serviceOrder {
		closer, ok := svc.Component.(component.SessionCloser)
		if !ok {
			continue
		}
		if svc.SchedMode == component.SchedulerGlobal {
			closer.OnSessionClosed(s)
			continue
		}
		sched := svc.ResolveScheduler(s)
		c := closer
		sched.Schedule(func() {
			c.OnSessionClosed(s)
		})
	}
}

func (h *Handler) initRemoteService(members []*clusterpb.MemberInfo) {
	for _, m := range members {
		h.addRemoteService(m)
	}
}

func (h *Handler) addRemoteService(member *clusterpb.MemberInfo) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for _, s := range member.Services {
		log.Println("Register remote service:", s)
		existing := h.remoteServices[s]
		replaced := false
		for i, m := range existing {
			if m.ServiceAddr == member.ServiceAddr {
				existing[i] = member
				replaced = true
				break
			}
		}
		if !replaced {
			h.remoteServices[s] = append(existing, member)
		}
	}
}

func (h *Handler) delMember(addr string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for name, members := range h.remoteServices {
		filtered := members[:0]
		for _, m := range members {
			if m.ServiceAddr != addr {
				filtered = append(filtered, m)
			}
		}
		if len(filtered) == 0 {
			delete(h.remoteServices, name)
		} else {
			h.remoteServices[name] = filtered
		}
	}
}

// LocalService returns the sorted names of all services registered locally on
// this node.
func (h *Handler) LocalService() []string {
	result := make([]string, 0, len(h.localServices))
	for service := range h.localServices {
		result = append(result, service)
	}
	sort.Strings(result)
	return result
}

// RemoteService returns the sorted names of all services hosted by remote
// cluster peers.
func (h *Handler) RemoteService() []string {
	h.mu.RLock()
	defer h.mu.RUnlock()

	result := make([]string, 0, len(h.remoteServices))
	for service := range h.remoteServices {
		result = append(result, service)
	}
	sort.Strings(result)
	return result
}

func (h *Handler) handle(conn net.Conn) {
	if filter := env.IPFilter; filter != nil && !filter(conn.RemoteAddr()) {
		if env.Debug {
			log.Println(fmt.Sprintf("Rejected connection by IP filter: %s", conn.RemoteAddr()))
		}
		_ = conn.Close()
		return
	}

	session.Connections.Increment()
	defer session.Connections.Decrement()

	if maxConns := env.MaxConnections; maxConns > 0 && session.Connections.Count() > maxConns {
		log.Println(fmt.Sprintf("Max connections limit (%d) reached; rejecting %s", maxConns, conn.RemoteAddr()))
		_ = conn.Close()
		return
	}

	if h.metrics != nil {
		h.metrics.OnConnectionOpened()
		defer h.metrics.OnConnectionClosed()
	}

	if env.HandshakeTimeout > 0 {
		_ = conn.SetReadDeadline(time.Now().Add(env.HandshakeTimeout))
	}

	a := newAgent(conn, h.pipeline, h.remoteProcess, h.callProcess)
	h.currentNode.storeSession(a.session)

	go a.write(h.serverDone)

	if env.Debug {
		log.Println(fmt.Sprintf("New session established: %s", a.String()))
	}

	defer func() {
		if h.currentNode != nil && h.currentNode.rpcClient != nil {
			routedAddrs := a.session.Router().Addresses()
			if len(routedAddrs) > 0 {
				request := &clusterpb.SessionClosedRequest{
					SessionId: a.session.ID(),
				}
				for _, remote := range routedAddrs {
					log.Println("Notify remote server:", remote)
					pool, err := h.currentNode.rpcClient.getConnPool(remote)
					if err != nil {
						log.Println("Cannot retrieve connection pool for address:", remote, err)
						continue
					}
					client := clusterpb.NewMemberClient(pool.Get())
					ctx, cancel := rpcContext()
					_, err = client.SessionClosed(ctx, request)
					cancel()
					if err != nil {
						log.Println("Failed to close session on remote server:", remote, err)
						continue
					}
					if env.Debug {
						log.Println("Notified remote server:", remote)
					}
				}
			}
		}

		if h.currentNode != nil {
			h.currentNode.deleteSession(a.session.ID())
		}

		_ = a.Close()
		if env.Debug {
			log.Println(fmt.Sprintf("Session read goroutine exited, SessionID=%d, UID=%d", a.session.ID(), a.session.UID()))
		}
	}()

	buf := make([]byte, 2048)
	for {
		n, err := conn.Read(buf)
		if err != nil {
			log.Println(fmt.Sprintf("Read message error: %s; closing session", err.Error()))
			return
		}

		packets, err := a.decoder.Decode(buf[:n])
		if err != nil {
			log.Println(err.Error())
			for _, p := range packets {
				if pErr := h.processPacket(a, p); pErr != nil {
					log.Println(pErr.Error())
					return
				}
			}
			return
		}

		for _, p := range packets {
			if pErr := h.processPacket(a, p); pErr != nil {
				log.Println(pErr.Error())
				return
			}
		}
	}
}

func (h *Handler) processPacket(a *agent, p *packet.Packet) error {
	switch p.Type {
	case packet.Handshake:
		if err := env.HandshakeValidator(a.session, p.Data); err != nil {
			if errPkt, encErr := encodeHandshakeError(err); encErr == nil {
				_ = a.writeConn(errPkt)
			}
			return err
		}

		var userPayload any
		if handler := env.HandshakeHandler; handler != nil {
			var err error
			userPayload, err = handler(a.session, p.Data)
			if err != nil {
				if errPkt, encErr := encodeHandshakeError(err); encErr == nil {
					_ = a.writeConn(errPkt)
				}
				return err
			}
		}

		clientDictVer := extractClientDictVersion(p.Data)
		includeDict := dictVersion == "" || clientDictVer != dictVersion

		var respPkt []byte
		if userPayload != nil {
			var err error
			respPkt, err = buildHandshakeResponse(includeDict, userPayload)
			if err != nil {
				return err
			}
		} else if !includeDict && len(hrdNoDict) > 0 {
			respPkt = hrdNoDict
		} else {
			respPkt = hrd
		}

		if err := a.writeConn(respPkt); err != nil {
			return err
		}

		a.setStatus(statusHandshake)
		if env.Debug {
			log.Println(fmt.Sprintf("Session handshake, ID=%d, Remote=%s", a.session.ID(), a.conn.RemoteAddr()))
		}

	case packet.HandshakeAck:
		a.setStatus(statusWorking)
		if env.HandshakeTimeout > 0 {
			_ = a.conn.SetReadDeadline(time.Time{})
		}
		if env.Debug {
			log.Println(fmt.Sprintf("Received handshake ACK, ID=%d, Remote=%s", a.session.ID(), a.conn.RemoteAddr()))
		}

	case packet.Data:
		if a.status() < statusWorking {
			return fmt.Errorf("cluster: received data before handshake ACK, closing session (remote=%s)",
				a.conn.RemoteAddr().String())
		}

		msg, err := message.Decode(p.Data)
		if err != nil {
			return err
		}
		h.processMessage(a, msg)

	case packet.Heartbeat:
		// Heartbeat updates lastAt below.
	}

	a.setLastAt(time.Now().Unix())
	return nil
}

func (h *Handler) findMembers(service string) []*clusterpb.MemberInfo {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.remoteServices[service]
}

func (h *Handler) selectRemoteAddr(s *session.Session, route string) (string, error) {
	index := strings.LastIndex(route, ".")
	if index < 0 {
		return "", fmt.Errorf("cluster: invalid route %s", route)
	}

	service := route[:index]
	members := h.findMembers(service)
	if len(members) == 0 {
		return "", fmt.Errorf("cluster: service for route %s not found", route)
	}

	if addr, found := s.Router().Find(service); found {
		return addr, nil
	}
	if h.currentNode.RemoteServiceRoute != nil {
		member := h.currentNode.RemoteServiceRoute(service, s, members)
		if member == nil {
			return "", fmt.Errorf("cluster: custom remote service route returned nil for %s", route)
		}
		s.Router().Bind(service, member.ServiceAddr)
		return member.ServiceAddr, nil
	}
	addr := members[rand.IntN(len(members))].ServiceAddr
	s.Router().Bind(service, addr)
	return addr, nil
}

func (h *Handler) remoteProcess(s *session.Session, msg *message.Message, noCopy bool) error {
	remoteAddr, err := h.selectRemoteAddr(s, msg.Route)
	if err != nil {
		log.Println(err.Error())
		return err
	}

	pool, err := h.currentNode.rpcClient.getConnPool(remoteAddr)
	if err != nil {
		log.Println(err)
		return err
	}

	data := msg.Data
	if !noCopy && len(msg.Data) > 0 {
		data = make([]byte, len(msg.Data))
		copy(data, msg.Data)
	}

	edgeAddr := h.currentNode.ServiceAddr
	sessionID := s.ID()
	if v, ok := s.NetworkEntity().(*acceptor); ok {
		edgeAddr = v.edgeAddr
		sessionID = v.sid
	}

	var clientAddr string
	if addr := s.RemoteAddr(); addr != nil {
		clientAddr = addr.String()
	}

	client := clusterpb.NewMemberClient(pool.Get())
	ctx, cancel := rpcContext()
	defer cancel()
	start := time.Now()
	switch msg.Type {
	case message.Request:
		request := &clusterpb.RequestMessage{
			EdgeAddr:   edgeAddr,
			SessionId:  sessionID,
			Id:         msg.ID,
			Route:      msg.Route,
			Data:       data,
			Uid:        s.UID(),
			RemoteAddr: clientAddr,
		}
		_, err = client.HandleRequest(ctx, request)
	case message.Notify:
		request := &clusterpb.NotifyMessage{
			EdgeAddr:   edgeAddr,
			SessionId:  sessionID,
			Route:      msg.Route,
			Data:       data,
			Uid:        s.UID(),
			RemoteAddr: clientAddr,
		}
		_, err = client.HandleNotify(ctx, request)
	}
	if h.metrics != nil {
		h.metrics.OnRPCCallCompleted(msg.Route, time.Since(start), err)
	}
	if err != nil {
		log.Println(fmt.Sprintf("Process remote message (%d:%s) failed: %+v", msg.ID, msg.Route, err))
		return err
	}
	return nil
}

func isNilResponse(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Interface, reflect.Map:
		return rv.IsNil()
	default:
		return false
	}
}

func extractHandlerResult(handler *component.Handler, results []reflect.Value) (any, error) {
	if handler.HasResponse {
		var resp any
		if len(results) > 0 {
			resp = results[0].Interface()
		}
		if len(results) > 1 {
			if errVal := results[1].Interface(); errVal != nil {
				if err, ok := errVal.(error); ok {
					return nil, err
				}
				return nil, fmt.Errorf("%v", errVal)
			}
		}
		return resp, nil
	}

	if len(results) > 0 {
		if errVal := results[0].Interface(); errVal != nil {
			if err, ok := errVal.(error); ok {
				return nil, err
			}
			return nil, fmt.Errorf("%v", errVal)
		}
	}
	return nil, nil
}

func decodeCallReply(data []byte, resp any) error {
	if resp == nil || len(data) == 0 {
		return nil
	}
	if rawOut, ok := resp.(*[]byte); ok {
		cp := make([]byte, len(data))
		copy(cp, data)
		*rawOut = cp
		return nil
	}
	return env.Codec.Unmarshal(data, resp)
}

func asyncErrorHandler(cbCtx context.Context, sess *session.Session, route string, err error) {
	if errHandler := env.ErrorHandler; errHandler != nil {
		errHandler(cbCtx, sess, route, err)
	} else {
		log.Println(fmt.Sprintf("Service %s async error: %+v", route, err))
	}
}

func callAsyncErrorHandler(cbCtx context.Context, sess *session.Session, route string, err error) {
	if errHandler := env.ErrorHandler; errHandler != nil {
		errHandler(cbCtx, sess, route, err)
	}
}

func (h *Handler) invokeLocalCall(ctx context.Context, targetSched scheduler.Scheduler, handler *component.Handler, s *session.Session, msg *message.Message) ([]byte, error) {
	if pipe := h.pipeline; pipe != nil {
		if err := pipe.Inbound().Process(ctx, s, msg); err != nil {
			return nil, err
		}
	}

	var dataVal reflect.Value
	if handler.IsRawArg {
		dataVal = reflect.ValueOf(msg.Data)
	} else {
		dataVal = reflect.New(handler.Type.Elem())
		if err := env.Codec.Unmarshal(msg.Data, dataVal.Interface()); err != nil {
			return nil, err
		}
	}

	var capturedReply []byte
	parentCtx := ctx
	if parentCtx == nil {
		parentCtx = s.Context()
	}
	var errCb session.ErrorHandler
	if env.ErrorHandler != nil {
		errCb = callAsyncErrorHandler
	}
	reqCtx := session.WithCallContext(parentCtx, s, msg.Route, targetSched, errCb, func(v any) error {
		encoded, encErr := message.Serialize(v)
		if encErr != nil {
			return encErr
		}
		capturedReply = encoded
		return nil
	})

	args := [4]reflect.Value{handler.Receiver, reflect.ValueOf(reqCtx), reflect.ValueOf(s), dataVal}

	var (
		returnedResp any
		callErr      error
	)
	func() {
		defer func() {
			if r := recover(); r != nil {
				log.Println(fmt.Sprintf("Service %s panicked during Call: %+v\n%s", msg.Route, r, debug.Stack()))
				callErr = fmt.Errorf("cluster: service %s panicked: %v", msg.Route, r)
			}
		}()

		if mws := h.middlewares; len(mws) == 0 {
			returnedResp, callErr = extractHandlerResult(handler, handler.Method.Func.Call(args[:]))
			return
		}

		invoke := func(c context.Context, sess *session.Session, m *message.Message) error {
			respVal, err := extractHandlerResult(handler, handler.Method.Func.Call(args[:]))
			returnedResp = respVal
			return err
		}
		for i := len(h.middlewares) - 1; i >= 0; i-- {
			invoke = h.middlewares[i](invoke)
		}
		callErr = invoke(reqCtx, s, msg)
	}()

	if syncErr := s.SyncIfDirty(); syncErr != nil && env.Debug {
		log.Println(fmt.Sprintf("Session auto-sync failed for Call route %s: %v", msg.Route, syncErr))
	}

	if callErr != nil {
		return nil, callErr
	}
	if !isNilResponse(returnedResp) {
		encoded, err := message.Serialize(returnedResp)
		if err != nil {
			return nil, err
		}
		return encoded, nil
	}
	return capturedReply, nil
}

func (h *Handler) callProcess(ctx context.Context, s *session.Session, route string, req, resp any) error {
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = rpcContext()
		defer cancel()
	} else if _, hasDeadline := ctx.Deadline(); !hasDeadline && env.RPCTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, env.RPCTimeout)
		defer cancel()
	}

	reqBytes, err := message.Serialize(req)
	if err != nil {
		return err
	}

	// Execute location-transparently in-process when the target route is local.
	// Dispatch onto the target component's configured lane when it differs from
	// the caller's lane so local calls preserve the exact same serial isolation
	// as remote gRPC HandleCall, while running inline on same-lane calls to
	// avoid self-deadlocks.
	if handler, found := h.localHandlers[route]; found {
		msg := &message.Message{
			Type:  message.Request,
			ID:    1,
			Route: route,
			Data:  reqBytes,
		}

		var targetSched scheduler.Scheduler = scheduler.Global()
		if idx := strings.LastIndex(route, "."); idx > 0 {
			if svc, ok := h.localServices[route[:idx]]; ok {
				targetSched = svc.ResolveScheduler(s)
			}
		}

		targetLane := scheduler.LaneID(targetSched)
		callerLane := scheduler.LaneIDFromContext(ctx)

		var (
			replyBytes []byte
			callErr    error
		)
		if targetLane == "" || targetLane == callerLane {
			replyBytes, callErr = h.invokeLocalCall(ctx, targetSched, handler, s, msg)
		} else {
			type callResult struct {
				data []byte
				err  error
			}
			resCh := make(chan callResult, 1)
			targetSched.Schedule(func() {
				data, err := h.invokeLocalCall(ctx, targetSched, handler, s, msg)
				resCh <- callResult{data: data, err: err}
			})
			select {
			case res := <-resCh:
				replyBytes, callErr = res.data, res.err
			case <-ctx.Done():
				return ctx.Err()
			}
		}

		if callErr != nil {
			return callErr
		}
		return decodeCallReply(replyBytes, resp)
	}

	remoteAddr, err := h.selectRemoteAddr(s, route)
	if err != nil {
		return err
	}
	if h.currentNode == nil || h.currentNode.rpcClient == nil {
		return ErrBrokenPipe
	}
	pool, err := h.currentNode.rpcClient.getConnPool(remoteAddr)
	if err != nil {
		return err
	}

	edgeAddr := h.currentNode.ServiceAddr
	sessionID := s.ID()
	if v, ok := s.NetworkEntity().(*acceptor); ok {
		edgeAddr = v.edgeAddr
		sessionID = v.sid
	}

	var clientAddr string
	if addr := s.RemoteAddr(); addr != nil {
		clientAddr = addr.String()
	}

	client := clusterpb.NewMemberClient(pool.Get())
	start := time.Now()
	reply, err := client.HandleCall(ctx, &clusterpb.RequestMessage{
		EdgeAddr:   edgeAddr,
		SessionId:  sessionID,
		Id:         1,
		Route:      route,
		Data:       reqBytes,
		Uid:        s.UID(),
		RemoteAddr: clientAddr,
	})
	var callErr error
	if err != nil {
		callErr = err
	} else if reply.Error != "" {
		callErr = errors.New(reply.Error)
	}
	if h.metrics != nil {
		h.metrics.OnRPCCallCompleted(route, time.Since(start), callErr)
	}
	if callErr != nil {
		return callErr
	}
	return decodeCallReply(reply.Data, resp)
}

func (h *Handler) processMessage(a *agent, msg *message.Message) {
	var lastMid uint64
	switch msg.Type {
	case message.Request:
		lastMid = msg.ID
	case message.Notify:
		lastMid = 0
	default:
		log.Println("Invalid message type:", msg.Type.String())
		return
	}

	handler, found := h.localHandlers[msg.Route]
	if !found {
		_ = h.remoteProcess(a.session, msg, false)
	} else {
		h.localProcess(handler, lastMid, a.session, msg)
	}
}

func (h *Handler) handleWS(conn *websocket.Conn, forwarded []string) {
	remote := webSocketRemoteAddr(conn.RemoteAddr(), forwarded, h.currentNode.TrustedWebSocketProxies)
	c, err := newWSConn(conn, remote)
	if err != nil {
		log.Println(err)
		return
	}
	go h.handle(c)
}

func (h *Handler) localProcess(handler *component.Handler, lastMid uint64, s *session.Session, msg *message.Message) {
	index := strings.LastIndexByte(msg.Route, '.')
	if index < 0 {
		log.Println(fmt.Sprintf("nano/handler: invalid route %s", msg.Route))
		return
	}

	service := msg.Route[:index]
	var targetSched scheduler.Scheduler = scheduler.Global()
	if svc, found := h.localServices[service]; found {
		targetSched = svc.ResolveScheduler(s)
	}

	reqCtx := session.WithRequestContext(s.Context(), s, lastMid, msg.Route, targetSched, asyncErrorHandler)

	if pipe := h.pipeline; pipe != nil {
		if err := pipe.Inbound().Process(reqCtx, s, msg); err != nil {
			log.Println("Inbound pipeline failed:", err.Error())
			return
		}
	}

	payload := msg.Data
	var (
		dataVal reflect.Value
		data    any
	)
	if handler.IsRawArg {
		data = payload
		dataVal = reflect.ValueOf(payload)
	} else {
		dataVal = reflect.New(handler.Type.Elem())
		data = dataVal.Interface()
		if err := env.Codec.Unmarshal(payload, data); err != nil {
			log.Println(fmt.Sprintf("Failed to deserialize into %T: %+v (%v)", data, err, payload))
			return
		}
	}

	if env.Debug {
		log.Println(fmt.Sprintf("UID=%d, Message={%s}, Data=%+v", s.UID(), msg.String(), data))
	}

	args := [4]reflect.Value{handler.Receiver, reflect.ValueOf(reqCtx), reflect.ValueOf(s), dataVal}
	task := func() {
		var (
			returnedResp any
			callErr      error
			start        time.Time
		)
		panicked := false
		if h.metrics != nil {
			start = time.Now()
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					panicked = true
					log.Println(fmt.Sprintf("Service %s panicked: %+v\n%s", msg.Route, r, debug.Stack()))
					callErr = fmt.Errorf("cluster: service %s panicked: %v", msg.Route, r)
				}
			}()

			if mws := h.middlewares; len(mws) == 0 {
				returnedResp, callErr = extractHandlerResult(handler, handler.Method.Func.Call(args[:]))
				return
			}

			invoke := func(c context.Context, sess *session.Session, m *message.Message) error {
				respVal, err := extractHandlerResult(handler, handler.Method.Func.Call(args[:]))
				returnedResp = respVal
				return err
			}
			for i := len(h.middlewares) - 1; i >= 0; i-- {
				invoke = h.middlewares[i](invoke)
			}
			callErr = invoke(reqCtx, s, msg)
		}()

		if callErr == nil && lastMid != 0 && !isNilResponse(returnedResp) {
			if respErr := s.Respond(reqCtx, returnedResp); respErr != nil && !errors.Is(respErr, session.ErrReplyAlreadySent) {
				callErr = respErr
			}
		}

		if syncErr := s.SyncIfDirty(); syncErr != nil && env.Debug {
			log.Println(fmt.Sprintf("Session auto-sync failed for route %s: %v", msg.Route, syncErr))
		}

		if h.metrics != nil {
			h.metrics.OnHandlerCompleted(msg.Route, time.Since(start), callErr)
		}

		if callErr != nil {
			if errHandler := env.ErrorHandler; errHandler != nil {
				errHandler(reqCtx, s, msg.Route, callErr)
			} else if !panicked {
				log.Println(fmt.Sprintf("Service %s returned error: %+v", msg.Route, callErr))
			}
		}
	}

	targetSched.Schedule(task)
}
