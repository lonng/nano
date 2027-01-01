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

// Package message implements Nano's binary message layer encoding, decoding,
// and dictionary-based route compression.
package message

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"

	"github.com/nano-ecosystem/nano/internal/log"
)

// Type identifies one of the four Nano message types: Request, Notify,
// Response, or Push.
type Type byte

// Message types encoded in bits 1..3 of the message flag byte.
const (
	Request  Type = 0x00
	Notify   Type = 0x01
	Response Type = 0x02
	Push     Type = 0x03
)

const (
	msgRouteCompressMask = 0x01
	msgTypeMask          = 0x07
	msgHeadLength        = 0x02
)

var types = map[Type]string{
	Request:  "Request",
	Notify:   "Notify",
	Response: "Response",
	Push:     "Push",
}

// String returns the human-readable name of the message type.
func (t Type) String() string {
	return types[t]
}

var (
	routes = make(map[string]uint16) // route name -> compressed code
	codes  = make(map[uint16]string) // compressed code -> route name
)

// Sentinel errors returned during message encoding and decoding.
var (
	ErrWrongMessageType  = errors.New("message: wrong message type")
	ErrInvalidMessage    = errors.New("message: invalid message")
	ErrRouteInfoNotFound = errors.New("message: route info not found in dictionary")
	ErrWrongMessage      = errors.New("message: malformed message")
)

// Message represents a decoded or outbound application message.
type Message struct {
	Type       Type   // message kind
	ID         uint64 // request/response correlation ID (0 for Notify and Push)
	Route      string // service route (for Request, Notify, and Push)
	Data       []byte // serialized payload bytes
	compressed bool   // whether the route is dictionary-compressed
}

// New returns an empty Message.
func New() *Message {
	return &Message{}
}

// String implements fmt.Stringer.
func (m *Message) String() string {
	return fmt.Sprintf("%s %s (%dbytes)", types[m.Type], m.Route, len(m.Data))
}

// Encode marshals the message into Nano's binary wire format.
func (m *Message) Encode() ([]byte, error) {
	return Encode(m)
}

func routable(t Type) bool {
	return t == Request || t == Notify || t == Push
}

func invalidType(t Type) bool {
	return t < Request || t > Push
}

// Encode marshals m into Nano's binary wire format. Bits 1..3 of the flag byte
// identify the message type and bit 0 indicates route compression:
//
//	------------------------------------------
//	|   type   |  flag  |       header       |
//	|----------|--------|--------------------|
//	| request  |----000-|<message id>|<route>|
//	| notify   |----001-|<route>             |
//	| response |----010-|<message id>        |
//	| push     |----011-|<route>             |
//	------------------------------------------
//
// See https://github.com/nano-ecosystem/nano/blob/main/docs/communication_protocol.md.
func Encode(m *Message) ([]byte, error) {
	if invalidType(m.Type) {
		return nil, ErrWrongMessageType
	}

	buf := make([]byte, 0, len(m.Data)+len(m.Route)+16)
	flag := byte(m.Type) << 1

	code, compressed := routes[m.Route]
	if compressed {
		flag |= msgRouteCompressMask
	}
	buf = append(buf, flag)

	if m.Type == Request || m.Type == Response {
		n := m.ID
		// Base-128 little-endian varint encoding.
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

	if routable(m.Type) {
		if compressed {
			buf = append(buf, byte((code>>8)&0xFF))
			buf = append(buf, byte(code&0xFF))
		} else {
			buf = append(buf, byte(len(m.Route)))
			buf = append(buf, []byte(m.Route)...)
		}
	}

	buf = append(buf, m.Data...)
	return buf, nil
}

// Decode unmarshals a binary wire message into a Message.
// See https://github.com/nano-ecosystem/nano/blob/main/docs/communication_protocol.md.
func Decode(data []byte) (*Message, error) {
	if len(data) < msgHeadLength {
		return nil, ErrInvalidMessage
	}
	m := New()
	flag := data[0]
	offset := 1
	m.Type = Type((flag >> 1) & msgTypeMask)

	if invalidType(m.Type) {
		return nil, ErrWrongMessageType
	}

	if m.Type == Request || m.Type == Response {
		var id uint64
		terminated := false
		for i := offset; i < len(data); i++ {
			b := data[i]
			id += uint64(b&0x7F) << uint64(7*(i-offset))
			if b < 128 {
				offset = i + 1
				terminated = true
				break
			}
		}
		if !terminated {
			return nil, ErrWrongMessage
		}
		m.ID = id
	}

	if offset >= len(data) {
		return nil, ErrWrongMessage
	}

	if routable(m.Type) {
		if flag&msgRouteCompressMask == 1 {
			m.compressed = true
			if offset+2 > len(data) {
				return nil, ErrWrongMessage
			}
			code := binary.BigEndian.Uint16(data[offset : offset+2])
			route, ok := codes[code]
			if !ok {
				return nil, ErrRouteInfoNotFound
			}
			m.Route = route
			offset += 2
		} else {
			m.compressed = false
			rl := int(data[offset])
			offset++
			if offset+rl > len(data) {
				return nil, ErrWrongMessage
			}
			m.Route = string(data[offset : offset+rl])
			offset += rl
		}
	}

	if offset > len(data) {
		return nil, ErrWrongMessage
	}
	m.Data = data[offset:]
	return m, nil
}

// SetDictionary registers a route-to-code mapping used for route compression.
// It must be called during server initialization before serving traffic.
func SetDictionary(dict map[string]uint16) {
	for route, code := range dict {
		r := strings.TrimSpace(route)

		if _, ok := routes[r]; ok {
			log.Println(fmt.Sprintf("Duplicate route in dictionary (route: %s, code: %d)", r, code))
		}
		if _, ok := codes[code]; ok {
			log.Println(fmt.Sprintf("Duplicate code in dictionary (route: %s, code: %d)", r, code))
		}

		routes[r] = code
		codes[code] = r
	}
}

// GetDictionary returns the configured route compression dictionary and reports
// whether any routes have been registered.
func GetDictionary() (map[string]uint16, bool) {
	if len(routes) == 0 {
		return nil, false
	}
	return routes, true
}
