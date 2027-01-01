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
	"errors"
	"reflect"
	"testing"

	"github.com/nano-ecosystem/nano/internal/packet"
)

func TestPack(t *testing.T) {
	data := []byte("hello world")
	p1 := &packet.Packet{Type: packet.Handshake, Data: data, Length: len(data)}
	pp1, err := Encode(packet.Handshake, data)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}

	d1 := NewDecoder()
	packets, err := d1.Decode(pp1)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if len(packets) < 1 {
		t.Fatal("expected at least one decoded packet")
	}
	if !reflect.DeepEqual(p1, packets[0]) {
		t.Fatalf("got %+v, want %+v", packets[0], p1)
	}

	p2 := &packet.Packet{Type: packet.Kick, Data: data, Length: len(data)}
	pp2, err := Encode(packet.Kick, data)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}

	d2 := NewDecoder()
	upp2, err := d2.Decode(pp2)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if len(upp2) < 1 {
		t.Fatal("expected at least one decoded packet")
	}
	if !reflect.DeepEqual(p2, upp2[0]) {
		t.Fatalf("got %+v, want %+v", upp2[0], p2)
	}

	if _, err := Encode(packet.Type(0), data); !errors.Is(err, packet.ErrWrongPacketType) {
		t.Fatalf("expected ErrWrongPacketType for type 0, got %v", err)
	}

	if _, err := Encode(packet.Type(6), data); !errors.Is(err, packet.ErrWrongPacketType) {
		t.Fatalf("expected ErrWrongPacketType for type 6, got %v", err)
	}

	p5 := &packet.Packet{Type: packet.Kick, Data: data, Length: len(data)}
	pp5, err := Encode(packet.Kick, data)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	d3 := NewDecoder()
	upp5, err := d3.Decode(append(pp5, 0x01, 0x00, 0x00, 0x00))
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if len(upp5) < 1 {
		t.Fatal("expected at least one decoded packet")
	}
	if !reflect.DeepEqual(p5, upp5[0]) {
		t.Fatalf("got %+v, want %+v", upp5[0], p5)
	}
}

func TestDecodeFragmentedShortPayload(t *testing.T) {
	data := []byte("{}")
	encoded, err := Encode(packet.Handshake, data)
	if err != nil {
		t.Fatal(err)
	}

	decoder := NewDecoder()
	packets, err := decoder.Decode(encoded[:HeadLength+1])
	if err != nil || len(packets) != 0 {
		t.Fatalf("incomplete packet: got %d packets, error %v; want no packets or error", len(packets), err)
	}

	packets, err = decoder.Decode(encoded[HeadLength+1:])
	if err != nil || len(packets) != 1 {
		t.Fatalf("complete packet: got %d packets, error %v; want one packet and no error", len(packets), err)
	}
	want := &packet.Packet{Type: packet.Handshake, Length: len(data), Data: data}
	if !reflect.DeepEqual(packets[0], want) {
		t.Fatalf("got %+v; want %+v", packets[0], want)
	}
}

func TestDecodeOversizedPacket(t *testing.T) {
	header := []byte{byte(packet.Data), 0x02, 0x00, 0x00} // 131072 > MaxPacketSize
	d := NewDecoder()
	if _, err := d.Decode(header); !errors.Is(err, ErrPacketSizeExceeded) {
		t.Fatalf("expected ErrPacketSizeExceeded, got %v", err)
	}
}

func BenchmarkDecoderDecode(b *testing.B) {
	data := []byte("hello world")
	pp1, err := Encode(packet.Handshake, data)
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	d1 := NewDecoder()
	for b.Loop() {
		packets, err := d1.Decode(pp1)
		if err != nil {
			b.Fatal(err)
		}
		if len(packets) != 1 {
			b.Fatal("unexpected packet count")
		}
	}
}
