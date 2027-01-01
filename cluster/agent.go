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
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/internal/framing"
	"github.com/nano-ecosystem/nano/internal/log"
	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/internal/packet"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
)

const (
	defaultAgentWriteBacklog = 16
	kickWriteTimeout         = 2 * time.Second
	maxCoalesceBytes         = 64 * 1024
)

var (
	// ErrBrokenPipe is returned when writing to a closed connection or agent.
	ErrBrokenPipe = errors.New("cluster: broken low-level pipe")
	// ErrSendBufferFull is returned when an agent's outbound send queue is full.
	ErrSendBufferFull = errors.New("cluster: session send buffer full")
)

type (
	// agent implements session.NetworkEntity and session.Kicker for a directly
	// connected client.
	agent struct {
		session  *session.Session
		conn     net.Conn
		writeMu  sync.Mutex
		lastMid  uint64
		state    int32
		chDie    chan struct{}
		chSend   chan pendingMessage
		backlog  int
		lastAt   int64
		decoder  *framing.Decoder
		pipeline pipeline.Pipeline

		rpcHandler  rpcHandler
		callHandler callHandler
		srv         reflect.Value
	}

	kickPayload struct {
		Reason string `json:"reason"`
	}

	pendingMessage struct {
		typ     message.Type
		route   string
		mid     uint64
		payload any
	}
)

func newAgent(conn net.Conn, p pipeline.Pipeline, rpcHandler rpcHandler, callHandler callHandler) *agent {
	backlog := env.WriteBacklog
	if backlog <= 0 {
		backlog = defaultAgentWriteBacklog
	}
	a := &agent{
		conn:        conn,
		state:       statusStart,
		chDie:       make(chan struct{}),
		lastAt:      time.Now().Unix(),
		chSend:      make(chan pendingMessage, backlog),
		backlog:     backlog,
		decoder:     framing.NewDecoder(),
		pipeline:    p,
		rpcHandler:  rpcHandler,
		callHandler: callHandler,
	}

	s := session.New(a)
	a.session = s
	a.srv = reflect.ValueOf(s)

	return a
}

func (a *agent) send(m pendingMessage) (err error) {
	defer func() {
		if e := recover(); e != nil {
			err = ErrBrokenPipe
		}
	}()
	a.chSend <- m
	return nil
}

// LastMID implements session.NetworkEntity.
func (a *agent) LastMID() uint64 {
	return a.lastMid
}

// Push implements session.NetworkEntity.
func (a *agent) Push(route string, v any) error {
	if a.status() == statusClosed {
		return ErrBrokenPipe
	}

	if len(a.chSend) >= a.backlog {
		return ErrSendBufferFull
	}

	if env.Debug {
		switch d := v.(type) {
		case []byte:
			log.Println(fmt.Sprintf("Type=Push, ID=%d, UID=%d, Route=%s, Data=%dbytes",
				a.session.ID(), a.session.UID(), route, len(d)))
		default:
			log.Println(fmt.Sprintf("Type=Push, ID=%d, UID=%d, Route=%s, Data=%+v",
				a.session.ID(), a.session.UID(), route, v))
		}
	}

	return a.send(pendingMessage{typ: message.Push, route: route, payload: v})
}

// Notify implements session.NetworkEntity.
func (a *agent) Notify(route string, v any) error {
	if a.status() == statusClosed {
		return ErrBrokenPipe
	}

	data, err := message.Serialize(v)
	if err != nil {
		return err
	}
	msg := &message.Message{
		Type:  message.Notify,
		Route: route,
		Data:  data,
	}
	if a.rpcHandler == nil {
		return ErrBrokenPipe
	}
	return a.rpcHandler(a.session, msg, true)
}

// Call implements session.Caller for synchronous session-scoped RPC calls.
func (a *agent) Call(ctx context.Context, route string, req, resp any) error {
	if a.status() == statusClosed {
		return ErrBrokenPipe
	}
	if a.callHandler == nil {
		return session.ErrCallUnsupported
	}
	return a.callHandler(ctx, a.session, route, req, resp)
}

// Respond implements session.NetworkEntity.
func (a *agent) Respond(v any) error {
	return a.RespondMID(a.lastMid, v)
}

// RespondMID implements session.NetworkEntity.
func (a *agent) RespondMID(mid uint64, v any) error {
	if a.status() == statusClosed {
		return ErrBrokenPipe
	}

	if mid == 0 {
		return ErrSessionOnNotify
	}

	if len(a.chSend) >= a.backlog {
		return ErrSendBufferFull
	}

	if env.Debug {
		switch d := v.(type) {
		case []byte:
			log.Println(fmt.Sprintf("Type=Response, ID=%d, UID=%d, MID=%d, Data=%dbytes",
				a.session.ID(), a.session.UID(), mid, len(d)))
		default:
			log.Println(fmt.Sprintf("Type=Response, ID=%d, UID=%d, MID=%d, Data=%+v",
				a.session.ID(), a.session.UID(), mid, v))
		}
	}

	return a.send(pendingMessage{typ: message.Response, mid: mid, payload: v})
}

func (a *agent) writeConn(data []byte) error {
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	_, err := a.conn.Write(data)
	return err
}

func encodeKickPacket(reason string) ([]byte, error) {
	var payload []byte
	if reason != "" {
		var err error
		payload, err = json.Marshal(kickPayload{Reason: reason})
		if err != nil {
			return nil, err
		}
	}
	return framing.Encode(packet.Kick, payload)
}

// Kick implements session.Kicker. It marks the agent closed, delivers a
// best-effort protocol-level kick packet with an optional reason, schedules
// session lifetime close callbacks, and closes the underlying connection.
func (a *agent) Kick(reason string) error {
	if atomic.SwapInt32(&a.state, statusClosed) == statusClosed {
		return ErrSessionClosed
	}

	if env.Debug {
		log.Println(fmt.Sprintf("Session kicked, ID=%d, UID=%d, IP=%s, Reason=%q",
			a.session.ID(), a.session.UID(), a.conn.RemoteAddr(), reason))
	}

	select {
	case <-a.chDie:
	default:
		close(a.chDie)
	}

	if pkt, err := encodeKickPacket(reason); err != nil {
		log.Println("Encode kick packet failed:", err.Error())
	} else {
		a.writeMu.Lock()
		_ = a.conn.SetWriteDeadline(time.Now().Add(kickWriteTimeout))
		if _, err := a.conn.Write(pkt); err != nil && env.Debug {
			log.Println("Write kick packet failed:", err.Error())
		}
		a.writeMu.Unlock()
	}

	scheduler.Post(func() { session.Lifetime.Close(a.session) })

	return a.conn.Close()
}

// Close implements session.NetworkEntity. It marks the agent closed, schedules
// session lifetime close callbacks, and closes the underlying connection.
func (a *agent) Close() error {
	if atomic.SwapInt32(&a.state, statusClosed) == statusClosed {
		return ErrSessionClosed
	}

	if env.Debug {
		log.Println(fmt.Sprintf("Session closed, ID=%d, UID=%d, IP=%s",
			a.session.ID(), a.session.UID(), a.conn.RemoteAddr()))
	}

	select {
	case <-a.chDie:
	default:
		close(a.chDie)
		scheduler.Post(func() { session.Lifetime.Close(a.session) })
	}

	return a.conn.Close()
}

// RemoteAddr implements session.NetworkEntity.
func (a *agent) RemoteAddr() net.Addr {
	return a.conn.RemoteAddr()
}

// String implements fmt.Stringer.
func (a *agent) String() string {
	return fmt.Sprintf("Remote=%s, LastTime=%d", a.conn.RemoteAddr().String(), atomic.LoadInt64(&a.lastAt))
}

func (a *agent) status() int32 {
	return atomic.LoadInt32(&a.state)
}

func (a *agent) setStatus(state int32) {
	atomic.StoreInt32(&a.state, state)
}

func (a *agent) setLastAt(ts int64) {
	atomic.StoreInt64(&a.lastAt, ts)
}

func (a *agent) write() {
	ticker := time.NewTicker(env.Heartbeat)
	chWrite := make(chan []byte, a.backlog)

	_, isWS := a.conn.(*wsConn)
	flushInterval := env.WriteFlushInterval
	coalesce := !isWS && flushInterval > 0
	var (
		flushTicker *time.Ticker
		flushC      <-chan time.Time
		pendingBuf  []byte
	)
	if coalesce {
		flushTicker = time.NewTicker(flushInterval)
		flushC = flushTicker.C
	}

	flushPending := func() error {
		if len(pendingBuf) == 0 {
			return nil
		}
		err := a.writeConn(pendingBuf)
		pendingBuf = pendingBuf[:0]
		return err
	}

	defer func() {
		ticker.Stop()
		if flushTicker != nil {
			flushTicker.Stop()
		}
		close(a.chSend)
		close(chWrite)
		_ = a.Close()
		if env.Debug {
			log.Println(fmt.Sprintf("Session write goroutine exited, SessionID=%d, UID=%d", a.session.ID(), a.session.UID()))
		}
	}()

	for {
		select {
		case <-ticker.C:
			deadline := time.Now().Add(-2 * env.Heartbeat).Unix()
			if atomic.LoadInt64(&a.lastAt) < deadline {
				log.Println(fmt.Sprintf("Session heartbeat timed out, LastTime=%d, Deadline=%d", atomic.LoadInt64(&a.lastAt), deadline))
				return
			}
			chWrite <- hbd

		case <-flushC:
			if err := flushPending(); err != nil {
				log.Println(err.Error())
				return
			}

		case data := <-chWrite:
			if coalesce {
				pendingBuf = append(pendingBuf, data...)
				if len(pendingBuf) >= maxCoalesceBytes {
					if err := flushPending(); err != nil {
						log.Println(err.Error())
						return
					}
				}
			} else if err := a.writeConn(data); err != nil {
				log.Println(err.Error())
				return
			}

		case data := <-a.chSend:
			payload, err := message.Serialize(data.payload)
			if err != nil {
				switch data.typ {
				case message.Push:
					log.Println(fmt.Sprintf("Push %s failed: %s", data.route, err.Error()))
				case message.Response:
					log.Println(fmt.Sprintf("Response message (id=%d) failed: %s", data.mid, err.Error()))
				}
				break
			}

			m := &message.Message{
				Type:  data.typ,
				Data:  payload,
				Route: data.route,
				ID:    data.mid,
			}
			if pipe := a.pipeline; pipe != nil {
				if err := pipe.Outbound().Process(context.Background(), a.session, m); err != nil {
					log.Println("Outbound pipeline error:", err.Error())
					break
				}
			}

			em, err := m.Encode()
			if err != nil {
				log.Println(err.Error())
				break
			}

			p, err := framing.Encode(packet.Data, em)
			if err != nil {
				log.Println(err)
				break
			}
			chWrite <- p

		case <-a.chDie:
			return

		case <-env.Die:
			return
		}
	}
}
