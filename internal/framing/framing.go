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

// Package framing implements the streaming binary packet encoder and decoder
// for Nano's Pomelo-compatible wire framing layer.
package framing

import (
	"bytes"
	"errors"

	"github.com/nano-ecosystem/nano/internal/packet"
)

// Packet framing constants.
const (
	HeadLength    = 4
	MaxPacketSize = 64 * 1024
)

// ErrPacketSizeExceeded is returned when an incoming packet header declares a
// payload length greater than MaxPacketSize.
var ErrPacketSizeExceeded = errors.New("framing: packet size exceeded")

// Decoder incrementally buffers incoming stream bytes and decodes complete
// packets from the wire.
type Decoder struct {
	buf  *bytes.Buffer
	size int  // expected payload length of the current packet, or -1 if awaiting header
	typ  byte // packet type of the current packet
}

// NewDecoder returns a new initialized Decoder.
func NewDecoder() *Decoder {
	return &Decoder{
		buf:  bytes.NewBuffer(nil),
		size: -1,
	}
}

func (c *Decoder) forward() error {
	header := c.buf.Next(HeadLength)
	c.typ = header[0]
	if c.typ < packet.Handshake || c.typ > packet.Kick {
		return packet.ErrWrongPacketType
	}
	c.size = bytesToInt(header[1:])

	if c.size > MaxPacketSize {
		return ErrPacketSizeExceeded
	}
	return nil
}

// Decode appends data to the internal buffer and returns all complete packets
// decoded so far. Callers should copy each packet's Data slice before the next
// Decode call if the data must outlive the current read iteration.
func (c *Decoder) Decode(data []byte) ([]*packet.Packet, error) {
	c.buf.Write(data)

	var (
		packets []*packet.Packet
		err     error
	)
	if c.size < 0 {
		if c.buf.Len() < HeadLength {
			return nil, nil
		}
		if err = c.forward(); err != nil {
			return nil, err
		}
	}

	// Fast path: single complete packet in the buffer (most common case on TCP/WS).
	if c.size == c.buf.Len() {
		p := &packet.Packet{Type: packet.Type(c.typ), Length: c.size, Data: c.buf.Next(c.size)}
		c.size = -1
		return []*packet.Packet{p}, nil
	}

	var (
		chunk   []packet.Packet
		chunkIx int
	)
	for c.size <= c.buf.Len() {
		if chunkIx >= len(chunk) {
			chunk = make([]packet.Packet, 16)
			chunkIx = 0
		}
		p := &chunk[chunkIx]
		chunkIx++
		p.Type = packet.Type(c.typ)
		p.Length = c.size
		p.Data = c.buf.Next(c.size)
		if packets == nil {
			packets = make([]*packet.Packet, 0, 16)
		}
		packets = append(packets, p)

		if c.buf.Len() < HeadLength {
			c.size = -1
			break
		}

		if err = c.forward(); err != nil {
			return packets, err
		}
	}

	return packets, nil
}

// Encode frames typ and data into Nano's wire packet format:
//
//	-<type>-|--------<length>--------|-<data>-
//	--------|------------------------|--------
//	1 byte packet type, 3-byte big-endian payload length, followed by data.
//
// See https://github.com/nano-ecosystem/nano/blob/main/docs/communication_protocol.md.
func Encode(typ packet.Type, data []byte) ([]byte, error) {
	if typ < packet.Handshake || typ > packet.Kick {
		return nil, packet.ErrWrongPacketType
	}

	length := len(data)
	buf := make([]byte, length+HeadLength)
	buf[0] = byte(typ)
	buf[1] = byte((length >> 16) & 0xFF)
	buf[2] = byte((length >> 8) & 0xFF)
	buf[3] = byte(length & 0xFF)
	copy(buf[HeadLength:], data)

	return buf, nil
}

// bytesToInt decodes a 3-byte big-endian slice into an int.
func bytesToInt(b []byte) int {
	if len(b) == 3 {
		return int(b[0])<<16 | int(b[1])<<8 | int(b[2])
	}
	result := 0
	for _, v := range b {
		result = result<<8 + int(v)
	}
	return result
}
