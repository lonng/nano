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
	"github.com/nano-ecosystem/nano/internal/codec"
	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/internal/log"
	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/internal/packet"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/service"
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

// CustomerRemoteServiceRoute selects which remote cluster member handles a
// request for service on behalf of session. Returning nil drops the request.
type CustomerRemoteServiceRoute func(service string, session *session.Session, members []*clusterpb.MemberInfo) *clusterpb.MemberInfo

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
	return codec.Encode(packet.Handshake, data)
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
	return codec.Encode(packet.Handshake, data)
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

	hbd, err = codec.Encode(packet.Heartbeat, nil)
	if err != nil {
		panic(err)
	}
}

// LocalHandler dispatches incoming client connections and packets to local
// component handlers or forwards them to remote cluster nodes.
type LocalHandler struct {
	localServices map[string]*component.Service
	localHandlers map[string]*component.Handler

	mu             sync.RWMutex
	remoteServices map[string][]*clusterpb.MemberInfo

	pipeline    pipeline.Pipeline
	middlewares []pipeline.Middleware
	metrics     Metrics
	currentNode *Node
}

// NewHandler creates a LocalHandler bound to currentNode and an optional
// message interceptor pipeline.
func NewHandler(currentNode *Node, p pipeline.Pipeline) *LocalHandler {
	return &LocalHandler{
		localServices:  make(map[string]*component.Service),
		localHandlers:  make(map[string]*component.Handler),
		remoteServices: make(map[string][]*clusterpb.MemberInfo),
		pipeline:       p,
		currentNode:    currentNode,
	}
}

func (h *LocalHandler) register(comp component.Component, opts []component.Option) error {
	s := component.NewService(comp, opts)

	if _, ok := h.localServices[s.Name]; ok {
		return fmt.Errorf("cluster: service already defined: %s", s.Name)
	}

	if err := s.ExtractHandler(); err != nil {
		return err
	}

	h.localServices[s.Name] = s
	for name, handler := range s.Handlers {
		n := fmt.Sprintf("%s.%s", s.Name, name)
		log.Println("Register local handler:", n)
		h.localHandlers[n] = handler
	}
	return nil
}

func (h *LocalHandler) initRemoteService(members []*clusterpb.MemberInfo) {
	for _, m := range members {
		h.addRemoteService(m)
	}
}

func (h *LocalHandler) addRemoteService(member *clusterpb.MemberInfo) {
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

func (h *LocalHandler) delMember(addr string) {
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
func (h *LocalHandler) LocalService() []string {
	result := make([]string, 0, len(h.localServices))
	for service := range h.localServices {
		result = append(result, service)
	}
	sort.Strings(result)
	return result
}

// RemoteService returns the sorted names of all services hosted by remote
// cluster peers.
func (h *LocalHandler) RemoteService() []string {
	h.mu.RLock()
	defer h.mu.RUnlock()

	result := make([]string, 0, len(h.remoteServices))
	for service := range h.remoteServices {
		result = append(result, service)
	}
	sort.Strings(result)
	return result
}

func (h *LocalHandler) handle(conn net.Conn) {
	if filter := env.IPFilter; filter != nil && !filter(conn.RemoteAddr()) {
		if env.Debug {
			log.Println(fmt.Sprintf("Rejected connection by IP filter: %s", conn.RemoteAddr()))
		}
		_ = conn.Close()
		return
	}

	service.Connections.Increment()
	defer service.Connections.Decrement()

	if maxConns := env.MaxConnections; maxConns > 0 && service.Connections.Count() > maxConns {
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

	go a.write()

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

func (h *LocalHandler) processPacket(a *agent, p *packet.Packet) error {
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

func (h *LocalHandler) findMembers(service string) []*clusterpb.MemberInfo {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.remoteServices[service]
}

func (h *LocalHandler) selectRemoteAddr(s *session.Session, route string) (string, error) {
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

func (h *LocalHandler) remoteProcess(s *session.Session, msg *message.Message, noCopy bool) error {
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

	gateAddr := h.currentNode.ServiceAddr
	sessionID := s.ID()
	if v, ok := s.NetworkEntity().(*acceptor); ok {
		gateAddr = v.gateAddr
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
			GateAddr:   gateAddr,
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
			GateAddr:   gateAddr,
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

// callCaptureEntity wraps a session's NetworkEntity during synchronous Call
// execution so that Response/ResponseMid capture serialized reply bytes instead
// of writing directly to the client socket.
type callCaptureEntity struct {
	session.NetworkEntity
	reply []byte
}

func (c *callCaptureEntity) LastMid() uint64 { return 1 }

func (c *callCaptureEntity) Response(v any) error {
	return c.ResponseMid(1, v)
}

func (c *callCaptureEntity) ResponseMid(_ uint64, v any) error {
	data, err := message.Serialize(v)
	if err != nil {
		return err
	}
	c.reply = data
	return nil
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
	return env.Serializer.Unmarshal(data, resp)
}

func (h *LocalHandler) invokeLocalCall(handler *component.Handler, s *session.Session, msg *message.Message) ([]byte, error) {
	if pipe := h.pipeline; pipe != nil {
		if err := pipe.Inbound().Process(s, msg); err != nil {
			return nil, err
		}
	}

	var data any
	if handler.IsRawArg {
		data = msg.Data
	} else {
		data = reflect.New(handler.Type.Elem()).Interface()
		if err := env.Serializer.Unmarshal(msg.Data, data); err != nil {
			return nil, err
		}
	}

	capture := &callCaptureEntity{NetworkEntity: s.NetworkEntity()}
	callSess := session.NewWithID(s.ID(), capture)
	if uid := s.UID(); uid > 0 {
		_ = callSess.Bind(uid)
	}
	callSess.Restore(s.State())

	args := []reflect.Value{handler.Receiver, reflect.ValueOf(callSess), reflect.ValueOf(data)}

	var callErr error
	func() {
		defer func() {
			if r := recover(); r != nil {
				log.Println(fmt.Sprintf("Service %s panicked during Call: %+v\n%s", msg.Route, r, debug.Stack()))
				callErr = fmt.Errorf("cluster: service %s panicked: %v", msg.Route, r)
			}
		}()

		invoke := func(sess *session.Session, m *message.Message) error {
			result := handler.Method.Func.Call(args)
			if len(result) > 0 {
				if errVal := result[0].Interface(); errVal != nil {
					if err, ok := errVal.(error); ok {
						return err
					}
					return fmt.Errorf("%v", errVal)
				}
			}
			return nil
		}
		if mws := h.middlewares; len(mws) > 0 {
			for i := len(mws) - 1; i >= 0; i-- {
				invoke = mws[i](invoke)
			}
		}
		callErr = invoke(callSess, msg)
	}()

	if callErr != nil {
		return nil, callErr
	}
	return capture.reply, nil
}

func (h *LocalHandler) callProcess(ctx context.Context, s *session.Session, route string, req, resp any) error {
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

	// Execute synchronously in-process when the target route is local to avoid
	// self-deadlocking on the single logic scheduler goroutine.
	if handler, found := h.localHandlers[route]; found {
		msg := &message.Message{
			Type:  message.Request,
			ID:    1,
			Route: route,
			Data:  reqBytes,
		}
		replyBytes, callErr := h.invokeLocalCall(handler, s, msg)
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

	gateAddr := h.currentNode.ServiceAddr
	sessionID := s.ID()
	if v, ok := s.NetworkEntity().(*acceptor); ok {
		gateAddr = v.gateAddr
		sessionID = v.sid
	}

	var clientAddr string
	if addr := s.RemoteAddr(); addr != nil {
		clientAddr = addr.String()
	}

	client := clusterpb.NewMemberClient(pool.Get())
	start := time.Now()
	reply, err := client.HandleCall(ctx, &clusterpb.RequestMessage{
		GateAddr:   gateAddr,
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

func (h *LocalHandler) processMessage(a *agent, msg *message.Message) {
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

func (h *LocalHandler) handleWS(conn *websocket.Conn) {
	c, err := newWSConn(conn)
	if err != nil {
		log.Println(err)
		return
	}
	go h.handle(c)
}

func (h *LocalHandler) localProcess(handler *component.Handler, lastMid uint64, s *session.Session, msg *message.Message) {
	if pipe := h.pipeline; pipe != nil {
		if err := pipe.Inbound().Process(s, msg); err != nil {
			log.Println("Inbound pipeline failed:", err.Error())
			return
		}
	}

	payload := msg.Data
	var data any
	if handler.IsRawArg {
		data = payload
	} else {
		data = reflect.New(handler.Type.Elem()).Interface()
		if err := env.Serializer.Unmarshal(payload, data); err != nil {
			log.Println(fmt.Sprintf("Failed to deserialize into %T: %+v (%v)", data, err, payload))
			return
		}
	}

	if env.Debug {
		log.Println(fmt.Sprintf("UID=%d, Message={%s}, Data=%+v", s.UID(), msg.String(), data))
	}

	args := []reflect.Value{handler.Receiver, reflect.ValueOf(s), reflect.ValueOf(data)}
	task := func() {
		switch v := s.NetworkEntity().(type) {
		case *agent:
			v.lastMid = lastMid
		case *acceptor:
			v.lastMid = lastMid
		}

		var callErr error
		panicked := false
		start := time.Now()
		func() {
			defer func() {
				if r := recover(); r != nil {
					panicked = true
					log.Println(fmt.Sprintf("Service %s panicked: %+v\n%s", msg.Route, r, debug.Stack()))
					callErr = fmt.Errorf("cluster: service %s panicked: %v", msg.Route, r)
				}
			}()

			invoke := func(sess *session.Session, m *message.Message) error {
				result := handler.Method.Func.Call(args)
				if len(result) > 0 {
					if errVal := result[0].Interface(); errVal != nil {
						if err, ok := errVal.(error); ok {
							return err
						}
						return fmt.Errorf("%v", errVal)
					}
				}
				return nil
			}
			if mws := h.middlewares; len(mws) > 0 {
				for i := len(mws) - 1; i >= 0; i-- {
					invoke = mws[i](invoke)
				}
			}
			callErr = invoke(s, msg)
		}()

		if h.metrics != nil {
			h.metrics.OnHandlerCompleted(msg.Route, time.Since(start), callErr)
		}

		if callErr != nil {
			if errHandler := env.ErrorHandler; errHandler != nil {
				errHandler(s, msg.Route, callErr)
			} else if !panicked {
				log.Println(fmt.Sprintf("Service %s returned error: %+v", msg.Route, callErr))
			}
		}
	}

	index := strings.LastIndex(msg.Route, ".")
	if index < 0 {
		log.Println(fmt.Sprintf("nano/handler: invalid route %s", msg.Route))
		return
	}

	// Dispatch either to a component-configured LocalScheduler stored in the
	// session or to the global scheduler.
	service := msg.Route[:index]
	if svc, found := h.localServices[service]; found && svc.SchedName != "" {
		sched := s.Value(svc.SchedName)
		if sched == nil {
			log.Println(fmt.Sprintf("nano/handler: scheduler.LocalScheduler not found for key %s", svc.SchedName))
			return
		}

		local, ok := sched.(scheduler.LocalScheduler)
		if !ok {
			log.Println(fmt.Sprintf("nano/handler: type %T does not implement scheduler.LocalScheduler", sched))
			return
		}
		local.Schedule(task)
	} else {
		scheduler.PushTask(task)
	}
}
