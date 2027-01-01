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

package framing

import (
	"bytes"
	"errors"
	"testing"

	"github.com/nano-ecosystem/nano/internal/packet"
)

func TestFramingEdgeCases(t *testing.T) {
	// Invalid packet types are rejected on Encode and Decode.
	if _, err := Encode(packet.Type(0), []byte("hi")); !errors.Is(err, packet.ErrWrongPacketType) {
		t.Fatalf("Encode invalid type err = %v, want ErrWrongPacketType", err)
	}
	if _, err := Encode(packet.Type(99), []byte("hi")); !errors.Is(err, packet.ErrWrongPacketType) {
		t.Fatalf("Encode invalid type 99 err = %v, want ErrWrongPacketType", err)
	}

	dec := NewDecoder()
	if _, err := dec.Decode([]byte{0x00, 0x00, 0x00, 0x01, 0xaa}); !errors.Is(err, packet.ErrWrongPacketType) {
		t.Fatalf("Decode invalid type err = %v, want ErrWrongPacketType", err)
	}

	// Oversized packet header returns ErrPacketSizeExceeded.
	oversized := []byte{byte(packet.Data), 0x01, 0x00, 0x01} // 65537 > MaxPacketSize (65536)
	if _, err := NewDecoder().Decode(oversized); !errors.Is(err, ErrPacketSizeExceeded) {
		t.Fatalf("Decode oversized err = %v, want ErrPacketSizeExceeded", err)
	}

	// Byte-by-byte fragmented stream decodes cleanly across multiple packets.
	p1, err := Encode(packet.Handshake, []byte(`{"sys":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	p2, err := Encode(packet.Data, []byte("payload-two"))
	if err != nil {
		t.Fatal(err)
	}
	stream := append(p1, p2...)

	fragDec := NewDecoder()
	var decoded []*packet.Packet
	for _, b := range stream {
		pkts, dErr := fragDec.Decode([]byte{b})
		if dErr != nil {
			t.Fatalf("fragmented Decode error: %v", dErr)
		}
		for _, p := range pkts {
			cp := make([]byte, len(p.Data))
			copy(cp, p.Data)
			p.Data = cp
			decoded = append(decoded, p)
		}
	}
	if len(decoded) != 2 {
		t.Fatalf("decoded %d packets, want 2", len(decoded))
	}
	if decoded[0].Type != packet.Handshake || !bytes.Equal(decoded[0].Data, []byte(`{"sys":{}}`)) {
		t.Fatalf("unexpected pkt[0]: %+v", decoded[0])
	}
	if decoded[1].Type != packet.Data || !bytes.Equal(decoded[1].Data, []byte("payload-two")) {
		t.Fatalf("unexpected pkt[1]: %+v", decoded[1])
	}
}

func FuzzDecoderDecode(f *testing.F) {
	if pkt, err := Encode(packet.Data, []byte("hello")); err == nil {
		f.Add(pkt)
	}
	if pkt, err := Encode(packet.Handshake, []byte(`{"sys":{}}`)); err == nil {
		f.Add(pkt)
	}
	f.Add([]byte{})
	f.Add([]byte{byte(packet.Heartbeat), 0, 0, 0})
	f.Add([]byte{byte(packet.Kick), 0, 0, 4, 'k', 'i', 'c', 'k'})
	f.Add([]byte{0xff, 0xff, 0xff, 0xff})

	f.Fuzz(func(t *testing.T, raw []byte) {
		dec := NewDecoder()
		pkts, err := dec.Decode(raw)
		for _, p := range pkts {
			if p.Length != len(p.Data) {
				t.Fatalf("length mismatch: Length=%d len(Data)=%d", p.Length, len(p.Data))
			}
			if p.Length > MaxPacketSize {
				t.Fatalf("decoded packet exceeds MaxPacketSize: %d", p.Length)
			}
		}
		if err != nil {
			return
		}

		// Also verify split-chunk decoding never panics.
		if len(raw) > 1 {
			mid := len(raw) / 2
			splitDec := NewDecoder()
			_, _ = splitDec.Decode(raw[:mid])
			_, _ = splitDec.Decode(raw[mid:])
		}
	})
}
