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

package client

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sync"

	"github.com/nano-ecosystem/nano/internal/message"
)

const (
	routeCompressMask = 0x01
	typeMask          = 0x07
)

// wireCodec provides per-client message encoding and decoding with isolated
// route-compression dictionaries so concurrent test clients do not share
// process-wide dictionary state.
type wireCodec struct {
	mu          sync.RWMutex
	routeToCode map[string]uint16
	codeToRoute map[uint16]string
}

func newWireCodec() *wireCodec {
	return &wireCodec{
		routeToCode: make(map[string]uint16),
		codeToRoute: make(map[uint16]string),
	}
}

func (c *wireCodec) setDict(dict map[string]uint16) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.routeToCode = make(map[string]uint16, len(dict))
	c.codeToRoute = make(map[uint16]string, len(dict))
	for route, code := range dict {
		c.routeToCode[route] = code
		c.codeToRoute[code] = route
	}
}

func (c *wireCodec) encode(msg *message.Message) ([]byte, error) {
	buf := make([]byte, 0, 16+len(msg.Route)+len(msg.Data))
	flag := byte(msg.Type) << 1

	c.mu.RLock()
	code, compressed := c.routeToCode[msg.Route]
	c.mu.RUnlock()

	if compressed && (msg.Type == message.Request || msg.Type == message.Notify || msg.Type == message.Push) {
		flag |= routeCompressMask
	}
	buf = append(buf, flag)

	if msg.Type == message.Request || msg.Type == message.Response {
		n := msg.ID
		for {
			b := byte(n % 128)
			n >>= 7
			if n != 0 {
				buf = append(buf, b+128)
			} else {
				buf = append(buf, b)
				break
			}
		}
	}

	if msg.Type == message.Request || msg.Type == message.Notify || msg.Type == message.Push {
		if compressed {
			buf = append(buf, byte((code>>8)&0xFF), byte(code&0xFF))
		} else {
			buf = append(buf, byte(len(msg.Route)))
			buf = append(buf, msg.Route...)
		}
	}

	buf = append(buf, msg.Data...)
	return buf, nil
}

func (c *wireCodec) decode(data []byte) (*message.Message, error) {
	if len(data) < 2 {
		return nil, errors.New("client: malformed message frame")
	}

	flag := data[0]
	offset := 1
	msg := &message.Message{
		Type: message.Type((flag >> 1) & typeMask),
	}

	if msg.Type == message.Request || msg.Type == message.Response {
		var id uint64
		for i := offset; i < len(data); i++ {
			b := data[i]
			id += uint64(b&0x7F) << uint(7*(i-offset))
			if b < 128 {
				offset = i + 1
				break
			}
		}
		msg.ID = id
	}

	if msg.Type == message.Request || msg.Type == message.Notify || msg.Type == message.Push {
		if flag&routeCompressMask == routeCompressMask {
			if offset+2 > len(data) {
				return nil, errors.New("client: truncated compressed route")
			}
			code := binary.BigEndian.Uint16(data[offset : offset+2])
			c.mu.RLock()
			route, ok := c.codeToRoute[code]
			c.mu.RUnlock()
			if !ok {
				return nil, fmt.Errorf("client: unknown compressed route code %d", code)
			}
			msg.Route = route
			offset += 2
		} else {
			if offset >= len(data) {
				return nil, errors.New("client: missing route length")
			}
			rl := int(data[offset])
			offset++
			if offset+rl > len(data) {
				return nil, errors.New("client: truncated route")
			}
			msg.Route = string(data[offset : offset+rl])
			offset += rl
		}
	}

	if offset > len(data) {
		return nil, errors.New("client: invalid message offset")
	}
	msg.Data = append([]byte(nil), data[offset:]...)
	return msg, nil
}
