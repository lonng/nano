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

// Package io provides a lightweight TCP Nano client connector and I/O
// benchmark harness.
package io

import (
	"log"
	"net"
	"sync"

	"github.com/nano-ecosystem/nano/internal/framing"
	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/internal/packet"
	"google.golang.org/protobuf/proto"
)

var (
	hsd []byte // handshake packet
	had []byte // handshake ack packet
)

func init() {
	var err error
	hsd, err = framing.Encode(packet.Handshake, nil)
	if err != nil {
		panic(err)
	}

	had, err = framing.Encode(packet.HandshakeAck, nil)
	if err != nil {
		panic(err)
	}
}

type (
	// Callback handles incoming server push events or request responses.
	Callback func(data any)

	// Connector is a lightweight TCP client speaking Nano's wire protocol.
	Connector struct {
		conn      net.Conn
		codec     *framing.Decoder
		die       chan struct{}
		closeOnce sync.Once
		chSend    chan []byte
		mid       uint64

		muEvents sync.RWMutex
		events   map[string]Callback

		muResponses sync.RWMutex
		responses   map[uint64]Callback

		connectedCallback func()
	}
)

// NewConnector creates and returns a new Connector.
func NewConnector() *Connector {
	return &Connector{
		die:       make(chan struct{}),
		codec:     framing.NewDecoder(),
		chSend:    make(chan []byte, 64),
		mid:       1,
		events:    make(map[string]Callback),
		responses: make(map[uint64]Callback),
	}
}

// Start dials addr over TCP, performs the Nano handshake, and starts read and
// write loops.
func (c *Connector) Start(addr string) error {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return err
	}

	c.conn = conn

	go c.write()

	c.send(hsd)

	go c.read()

	return nil
}

// OnConnected registers a callback invoked after the handshake succeeds.
func (c *Connector) OnConnected(callback func()) {
	c.connectedCallback = callback
}

// Request sends a protobuf request on route and registers callback for the
// corresponding server response.
func (c *Connector) Request(route string, v proto.Message, callback Callback) error {
	data, err := serialize(v)
	if err != nil {
		return err
	}

	msg := &message.Message{
		Type:  message.Request,
		Route: route,
		ID:    c.mid,
		Data:  data,
	}

	c.setResponseHandler(c.mid, callback)
	if err := c.sendMessage(msg); err != nil {
		c.setResponseHandler(c.mid, nil)
		return err
	}

	return nil
}

// Notify sends a fire-and-forget protobuf notification on route.
func (c *Connector) Notify(route string, v proto.Message) error {
	data, err := serialize(v)
	if err != nil {
		return err
	}

	msg := &message.Message{
		Type:  message.Notify,
		Route: route,
		Data:  data,
	}
	return c.sendMessage(msg)
}

// On registers callback to handle server push messages sent on event.
func (c *Connector) On(event string, callback Callback) {
	c.muEvents.Lock()
	defer c.muEvents.Unlock()

	c.events[event] = callback
}

// Close terminates the underlying TCP connection and stops the Connector.
// Close is safe to call more than once.
func (c *Connector) Close() {
	c.closeOnce.Do(func() {
		if c.conn != nil {
			_ = c.conn.Close()
		}
		close(c.die)
	})
}

func (c *Connector) eventHandler(event string) (Callback, bool) {
	c.muEvents.RLock()
	defer c.muEvents.RUnlock()

	cb, ok := c.events[event]
	return cb, ok
}

func (c *Connector) responseHandler(mid uint64) (Callback, bool) {
	c.muResponses.RLock()
	defer c.muResponses.RUnlock()

	cb, ok := c.responses[mid]
	return cb, ok
}

func (c *Connector) setResponseHandler(mid uint64, cb Callback) {
	c.muResponses.Lock()
	defer c.muResponses.Unlock()

	if cb == nil {
		delete(c.responses, mid)
	} else {
		c.responses[mid] = cb
	}
}

func (c *Connector) sendMessage(msg *message.Message) error {
	data, err := msg.Encode()
	if err != nil {
		return err
	}

	payload, err := framing.Encode(packet.Data, data)
	if err != nil {
		return err
	}

	c.mid++
	c.send(payload)

	return nil
}

func (c *Connector) write() {
	for {
		select {
		case data := <-c.chSend:
			if _, err := c.conn.Write(data); err != nil {
				log.Println(err.Error())
				c.Close()
				return
			}

		case <-c.die:
			return
		}
	}
}

func (c *Connector) send(data []byte) {
	select {
	case c.chSend <- data:
	case <-c.die:
	}
}

func (c *Connector) read() {
	buf := make([]byte, 2048)

	for {
		n, err := c.conn.Read(buf)
		if err != nil {
			log.Println(err.Error())
			c.Close()
			return
		}

		packets, err := c.codec.Decode(buf[:n])
		if err != nil {
			log.Println(err.Error())
			c.Close()
			return
		}

		for i := range packets {
			c.processPacket(packets[i])
		}
	}
}

func (c *Connector) processPacket(p *packet.Packet) {
	switch p.Type {
	case packet.Handshake:
		c.send(had)
		if c.connectedCallback != nil {
			c.connectedCallback()
		}
	case packet.Data:
		msg, err := message.Decode(p.Data)
		if err != nil {
			log.Println(err.Error())
			return
		}
		c.processMessage(msg)

	case packet.Kick:
		c.Close()
	}
}

func (c *Connector) processMessage(msg *message.Message) {
	switch msg.Type {
	case message.Push:
		cb, ok := c.eventHandler(msg.Route)
		if !ok {
			log.Println("event handler not found:", msg.Route)
			return
		}

		cb(msg.Data)

	case message.Response:
		cb, ok := c.responseHandler(msg.ID)
		if !ok {
			log.Println("response handler not found:", msg.ID)
			return
		}

		cb(msg.Data)
		c.setResponseHandler(msg.ID, nil)
	}
}

func serialize(v proto.Message) ([]byte, error) {
	return proto.Marshal(v)
}
