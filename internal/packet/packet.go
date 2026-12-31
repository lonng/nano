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

// Package packet defines the wire packet types and structures used by Nano's
// framing layer.
package packet

import (
	"errors"
	"fmt"
)

// Type identifies the kind of control or data packet on the wire.
type Type byte

const (
	_ Type = iota

	// Handshake carries a client handshake request or a server handshake response.
	Handshake = 0x01

	// HandshakeAck acknowledges a server handshake response from the client.
	HandshakeAck = 0x02

	// Heartbeat keeps a connection alive and checks peer liveness.
	Heartbeat = 0x03

	// Data carries an encoded application message.
	Data = 0x04

	// Kick notifies a client that the server is closing the connection.
	Kick = 0x05
)

// ErrWrongPacketType is returned when an unknown packet type byte is encoded
// or decoded.
var ErrWrongPacketType = errors.New("packet: wrong packet type")

// Packet represents a decoded network packet.
type Packet struct {
	Type   Type
	Length int
	Data   []byte
}

// New returns an empty Packet.
func New() *Packet {
	return &Packet{}
}

// String implements fmt.Stringer.
func (p *Packet) String() string {
	return fmt.Sprintf("Type: %d, Length: %d, Data: %s", p.Type, p.Length, string(p.Data))
}
