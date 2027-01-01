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

// Package client provides a reusable, multi-transport Go client speaking
// Nano's binary wire protocol over TCP, TCP+TLS, WebSocket (WS), and WSS for
// end-to-end testing and reference usage.
package client

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/internal/framing"
	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/internal/packet"
)

// ErrClosed is returned when operating on a closed Client.
var ErrClosed = errors.New("client: connection closed")

// HandshakeResult captures the decoded server handshake response.
type HandshakeResult struct {
	Code        int               `json:"code"`
	Message     string            `json:"message,omitempty"`
	Heartbeat   float64           `json:"-"`
	DictVersion string            `json:"-"`
	Dict        map[string]uint16 `json:"-"`
	User        json.RawMessage   `json:"user,omitempty"`
	Raw         []byte            `json:"-"`
}

// HandshakeRejectedError is returned by Dial* when the server responds to the
// handshake with a non-200 status code (for example, 500 or 501).
type HandshakeRejectedError struct {
	Result *HandshakeResult
}

func (e *HandshakeRejectedError) Error() string {
	if e.Result == nil {
		return "client: handshake rejected"
	}
	if e.Result.Message != "" {
		return fmt.Sprintf("client: handshake rejected (code=%d): %s", e.Result.Code, e.Result.Message)
	}
	return fmt.Sprintf("client: handshake rejected (code=%d)", e.Result.Code)
}

type options struct {
	serializer       codec.Codec
	handshakePayload []byte
	tlsConfig        *tls.Config
	enableHeartbeat  bool
	skipHandshake    bool
	dict             map[string]uint16
}

// Option customizes a Client created via DialTCP, DialTCPTLS, or DialWS.
type Option func(*options)

// WithCodec sets the payload codec used for Request/Notify/Response.
// Defaults to Nano's JSON codec.
func WithCodec(s codec.Codec) Option {
	return func(o *options) {
		if s != nil {
			o.serializer = s
		}
	}
}

// WithHandshakePayload sets the JSON bytes sent in the client's initial
// packet.Handshake frame (default `{"sys":{}}`).
func WithHandshakePayload(payload []byte) Option {
	return func(o *options) {
		o.handshakePayload = append([]byte(nil), payload...)
	}
}

// WithTLSConfig sets custom TLS configuration for TCP+TLS or WSS connections.
func WithTLSConfig(cfg *tls.Config) Option {
	return func(o *options) {
		o.tlsConfig = cfg
	}
}

// WithHeartbeat enables or disables automatic heartbeat replies (default true).
func WithHeartbeat(enable bool) Option {
	return func(o *options) {
		o.enableHeartbeat = enable
	}
}

// WithSkipHandshake skips sending the initial handshake frame on connect
// (useful for testing idle HandshakeTimeout behavior).
func WithSkipHandshake() Option {
	return func(o *options) {
		o.skipHandshake = true
	}
}

// WithDict pre-populates the client's route compression dictionary (useful
// when reconnecting with a cached dictVersion where the server omits sys.dict).
func WithDict(dict map[string]uint16) Option {
	return func(o *options) {
		if len(dict) == 0 {
			return
		}
		o.dict = make(map[string]uint16, len(dict))
		for k, v := range dict {
			o.dict[k] = v
		}
	}
}

type frameTransport interface {
	readChunk(buf []byte) ([]byte, error)
	writeFrame(data []byte) error
	close() error
}

type tcpTransport struct {
	conn    net.Conn
	writeMu sync.Mutex
}

func (t *tcpTransport) readChunk(buf []byte) ([]byte, error) {
	n, err := t.conn.Read(buf)
	if err != nil {
		return nil, err
	}
	return buf[:n], nil
}

func (t *tcpTransport) writeFrame(data []byte) error {
	t.writeMu.Lock()
	defer t.writeMu.Unlock()
	_, err := t.conn.Write(data)
	return err
}

func (t *tcpTransport) close() error {
	return t.conn.Close()
}

type wsTransport struct {
	conn    *websocket.Conn
	writeMu sync.Mutex
}

func (t *wsTransport) readChunk(_ []byte) ([]byte, error) {
	_, data, err := t.conn.ReadMessage()
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (t *wsTransport) writeFrame(data []byte) error {
	t.writeMu.Lock()
	defer t.writeMu.Unlock()
	return t.conn.WriteMessage(websocket.BinaryMessage, data)
}

func (t *wsTransport) close() error {
	return t.conn.Close()
}

// Client is a thread-safe Nano wire-protocol client for E2E testing.
type Client struct {
	opts      options
	transport frameTransport
	decoder   *framing.Decoder
	wire      *wireCodec

	mid       atomic.Uint64
	die       chan struct{}
	closeOnce sync.Once

	hsCh     chan *HandshakeResult
	hsResult *HandshakeResult

	kickOnce   sync.Once
	kickCh     chan string
	kickReason string

	respMu    sync.Mutex
	responses map[uint64]chan []byte

	pushMu      sync.RWMutex
	pushChans   map[string]chan []byte
	pushHandler map[string]func([]byte)

	hbStartOnce sync.Once
}

func defaultOptions(opts []Option) options {
	o := options{
		serializer:       codec.JSON(),
		handshakePayload: []byte(`{"sys":{}}`),
		enableHeartbeat:  true,
	}
	for _, fn := range opts {
		fn(&o)
	}
	return o
}

// DialTCP dials addr over raw TCP and completes the Nano handshake unless
// WithSkipHandshake is supplied.
func DialTCP(ctx context.Context, addr string, opts ...Option) (*Client, error) {
	o := defaultOptions(opts)
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	return newClient(ctx, &tcpTransport{conn: conn}, o)
}

// DialTCPTLS dials addr over TLS and completes the Nano handshake unless
// WithSkipHandshake is supplied.
func DialTCPTLS(ctx context.Context, addr string, opts ...Option) (*Client, error) {
	o := defaultOptions(opts)
	tlsCfg := o.tlsConfig
	if tlsCfg == nil {
		tlsCfg = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	d := &tls.Dialer{Config: tlsCfg}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	return newClient(ctx, &tcpTransport{conn: conn}, o)
}

// DialWS dials wsURL (ws:// or wss://) and completes the Nano handshake unless
// WithSkipHandshake is supplied.
func DialWS(ctx context.Context, wsURL string, opts ...Option) (*Client, error) {
	o := defaultOptions(opts)
	dialer := websocket.Dialer{
		HandshakeTimeout: 5 * time.Second,
		TLSClientConfig:  o.tlsConfig,
	}
	conn, _, err := dialer.DialContext(ctx, wsURL, nil)
	if err != nil {
		return nil, err
	}
	return newClient(ctx, &wsTransport{conn: conn}, o)
}

func newClient(ctx context.Context, tr frameTransport, o options) (*Client, error) {
	c := &Client{
		opts:        o,
		transport:   tr,
		decoder:     framing.NewDecoder(),
		wire:        newWireCodec(),
		die:         make(chan struct{}),
		hsCh:        make(chan *HandshakeResult, 1),
		kickCh:      make(chan string, 1),
		responses:   make(map[uint64]chan []byte),
		pushChans:   make(map[string]chan []byte),
		pushHandler: make(map[string]func([]byte)),
	}
	if len(o.dict) > 0 {
		c.wire.setDict(o.dict)
	}

	go c.readLoop()

	if o.skipHandshake {
		return c, nil
	}

	hsPkt, err := framing.Encode(packet.Handshake, o.handshakePayload)
	if err != nil {
		_ = c.Close()
		return nil, err
	}
	if err := c.transport.writeFrame(hsPkt); err != nil {
		_ = c.Close()
		return nil, err
	}

	select {
	case res := <-c.hsCh:
		c.hsResult = res
		if res.Code != 200 {
			_ = c.Close()
			return nil, &HandshakeRejectedError{Result: res}
		}
		if len(res.Dict) > 0 {
			c.wire.setDict(res.Dict)
		}
		ackPkt, err := framing.Encode(packet.HandshakeAck, nil)
		if err != nil {
			_ = c.Close()
			return nil, err
		}
		if err := c.transport.writeFrame(ackPkt); err != nil {
			_ = c.Close()
			return nil, err
		}
		if o.enableHeartbeat && res.Heartbeat > 0 {
			c.startHeartbeat(time.Duration(res.Heartbeat * float64(time.Second)))
		}
		return c, nil
	case <-c.die:
		// Prefer a handshake result that arrived immediately before the server
		// closed the connection (for example, a 501 handshake rejection).
		select {
		case res := <-c.hsCh:
			c.hsResult = res
			if res.Code != 200 {
				return nil, &HandshakeRejectedError{Result: res}
			}
		default:
		}
		return nil, ErrClosed
	case <-ctx.Done():
		_ = c.Close()
		return nil, ctx.Err()
	}
}

func (c *Client) startHeartbeat(interval time.Duration) {
	c.hbStartOnce.Do(func() {
		hbPkt, err := framing.Encode(packet.Heartbeat, nil)
		if err != nil {
			return
		}
		go func() {
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					if err := c.transport.writeFrame(hbPkt); err != nil {
						_ = c.Close()
						return
					}
				case <-c.die:
					return
				}
			}
		}()
	})
}

// Handshake returns the decoded server handshake response.
func (c *Client) Handshake() *HandshakeResult {
	return c.hsResult
}

// SendRaw writes raw bytes directly onto the underlying transport (for framing
// and malformed-packet testing).
func (c *Client) SendRaw(data []byte) error {
	select {
	case <-c.die:
		return ErrClosed
	default:
	}
	return c.transport.writeFrame(data)
}

func (c *Client) marshalPayload(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	if raw, ok := v.([]byte); ok {
		return raw, nil
	}
	return c.opts.serializer.Marshal(v)
}

// Request sends a Nano Request on route and waits for the correlated Response
// or ctx cancellation.
func (c *Client) Request(ctx context.Context, route string, req, resp any) error {
	payload, err := c.marshalPayload(req)
	if err != nil {
		return err
	}

	mid := c.mid.Add(1)
	replyCh := make(chan []byte, 1)

	c.respMu.Lock()
	select {
	case <-c.die:
		c.respMu.Unlock()
		return ErrClosed
	default:
		c.responses[mid] = replyCh
	}
	c.respMu.Unlock()

	cleanup := func() {
		c.respMu.Lock()
		delete(c.responses, mid)
		c.respMu.Unlock()
	}

	rawMsg, err := c.wire.encode(&message.Message{
		Type:  message.Request,
		ID:    mid,
		Route: route,
		Data:  payload,
	})
	if err != nil {
		cleanup()
		return err
	}
	pkt, err := framing.Encode(packet.Data, rawMsg)
	if err != nil {
		cleanup()
		return err
	}
	if err := c.transport.writeFrame(pkt); err != nil {
		cleanup()
		return err
	}

	select {
	case data := <-replyCh:
		if resp == nil || len(data) == 0 {
			return nil
		}
		if rawOut, ok := resp.(*[]byte); ok {
			*rawOut = append([]byte(nil), data...)
			return nil
		}
		return c.opts.serializer.Unmarshal(data, resp)
	case <-c.die:
		cleanup()
		return ErrClosed
	case <-ctx.Done():
		cleanup()
		return ctx.Err()
	}
}

// Notify sends a fire-and-forget Nano Notify on route.
func (c *Client) Notify(route string, req any) error {
	payload, err := c.marshalPayload(req)
	if err != nil {
		return err
	}
	rawMsg, err := c.wire.encode(&message.Message{
		Type:  message.Notify,
		Route: route,
		Data:  payload,
	})
	if err != nil {
		return err
	}
	pkt, err := framing.Encode(packet.Data, rawMsg)
	if err != nil {
		return err
	}
	return c.transport.writeFrame(pkt)
}

func (c *Client) getOrCreatePushChan(route string) chan []byte {
	c.pushMu.Lock()
	defer c.pushMu.Unlock()
	ch, ok := c.pushChans[route]
	if !ok {
		ch = make(chan []byte, 64)
		c.pushChans[route] = ch
	}
	return ch
}

// On registers a callback invoked asynchronously whenever a server Push on
// route arrives.
func (c *Client) On(route string, fn func([]byte)) {
	c.pushMu.Lock()
	c.pushHandler[route] = fn
	c.pushMu.Unlock()
}

// WaitPush blocks until the next server Push on route arrives, ctx expires, or
// the client closes.
func (c *Client) WaitPush(ctx context.Context, route string) ([]byte, error) {
	ch := c.getOrCreatePushChan(route)
	select {
	case data := <-ch:
		return data, nil
	case <-c.die:
		select {
		case data := <-ch:
			return data, nil
		default:
			return nil, ErrClosed
		}
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// WaitKick blocks until a protocol-level packet.Kick frame is received or ctx
// expires, returning the server-supplied kick reason.
func (c *Client) WaitKick(ctx context.Context) (string, error) {
	select {
	case reason := <-c.kickCh:
		return reason, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// WaitClosed blocks until the client connection closes or ctx expires.
func (c *Client) WaitClosed(ctx context.Context) error {
	select {
	case <-c.die:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Close closes the underlying transport and stops background goroutines.
func (c *Client) Close() error {
	var err error
	c.closeOnce.Do(func() {
		close(c.die)
		err = c.transport.close()
	})
	return err
}

func (c *Client) readLoop() {
	defer func() { _ = c.Close() }()

	buf := make([]byte, 4096)
	for {
		chunk, err := c.transport.readChunk(buf)
		if err != nil {
			if !errors.Is(err, io.EOF) {
				return
			}
			return
		}

		pkts, err := c.decoder.Decode(chunk)
		if err != nil {
			return
		}
		for _, p := range pkts {
			c.handlePacket(p)
		}
	}
}

func (c *Client) handlePacket(p *packet.Packet) {
	switch p.Type {
	case packet.Handshake:
		res := parseHandshake(p.Data)
		select {
		case c.hsCh <- res:
		default:
		}

	case packet.Heartbeat:
		// Server heartbeat ack / ping; reply immediately if heartbeats enabled.
		if c.opts.enableHeartbeat {
			if hb, err := framing.Encode(packet.Heartbeat, nil); err == nil {
				_ = c.transport.writeFrame(hb)
			}
		}

	case packet.Kick:
		var reason string
		if len(p.Data) > 0 {
			var payload struct {
				Reason string `json:"reason"`
			}
			if err := json.Unmarshal(p.Data, &payload); err == nil {
				reason = payload.Reason
			}
		}
		c.kickOnce.Do(func() {
			c.kickReason = reason
			c.kickCh <- reason
		})

	case packet.Data:
		msg, err := c.wire.decode(p.Data)
		if err != nil {
			return
		}
		switch msg.Type {
		case message.Response:
			c.respMu.Lock()
			ch, ok := c.responses[msg.ID]
			if ok {
				delete(c.responses, msg.ID)
			}
			c.respMu.Unlock()
			if ok {
				ch <- msg.Data
			}
		case message.Push:
			c.pushMu.RLock()
			fn := c.pushHandler[msg.Route]
			c.pushMu.RUnlock()
			if fn != nil {
				fn(msg.Data)
			}
			ch := c.getOrCreatePushChan(msg.Route)
			select {
			case ch <- msg.Data:
			default:
			}
		}
	}
}

func parseHandshake(data []byte) *HandshakeResult {
	res := &HandshakeResult{
		Raw: append([]byte(nil), data...),
	}
	var raw struct {
		Code    int             `json:"code"`
		Message string          `json:"message"`
		User    json.RawMessage `json:"user"`
		Sys     struct {
			Heartbeat   float64           `json:"heartbeat"`
			DictVersion string            `json:"dictVersion"`
			Dict        map[string]uint16 `json:"dict"`
		} `json:"sys"`
	}
	if err := json.Unmarshal(data, &raw); err == nil {
		res.Code = raw.Code
		res.Message = raw.Message
		res.User = raw.User
		res.Heartbeat = raw.Sys.Heartbeat
		res.DictVersion = raw.Sys.DictVersion
		res.Dict = raw.Sys.Dict
	}
	return res
}
