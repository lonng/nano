package framing

import (
	"bytes"
	"errors"
	"testing"

	"github.com/nano-ecosystem/nano/internal/packet"
)

func TestBoundaryAndRetainedPayload(t *testing.T) {
	payload := bytes.Repeat([]byte{0x5a}, MaxPacketSize)
	wire, err := Encode(packet.Data, payload)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(wire[:HeadLength], []byte{byte(packet.Data), 1, 0, 0}) {
		t.Fatalf("boundary header %x", wire[:HeadLength])
	}
	dec := NewDecoder()
	for _, chunk := range [][]byte{wire[:3], wire[3:HeadLength], wire[HeadLength : len(wire)-1]} {
		partial, err := dec.Decode(chunk)
		if err != nil || len(partial) != 0 {
			t.Fatalf("partial packet: %d %v", len(partial), err)
		}
	}
	out, err := dec.Decode(wire[len(wire)-1:])
	if err != nil || len(out) != 1 || out[0].Length != MaxPacketSize || !bytes.Equal(out[0].Data, payload) {
		t.Fatalf("boundary packet: %d %v", len(out), err)
	}
	// Decode borrows its backing buffer; asynchronous consumers own a copy.
	retained := bytes.Clone(out[0].Data)
	clear(wire[HeadLength:])
	next, err := dec.Decode(wire)
	if err != nil || len(next) != 1 || next[0].Data[0] != 0 || !bytes.Equal(retained, payload) {
		t.Fatalf("lost retained data: %v", err)
	}
}

func TestCompleteBatchBeforeMalformedHeader(t *testing.T) {
	var wire []byte
	for i := range 19 {
		wire = append(wire, byte(packet.Data), 0, 0, 1, byte(i))
	}
	wire = append(wire, byte(packet.Data), 1, 0, 1)
	out, err := NewDecoder().Decode(wire)
	if !errors.Is(err, ErrPacketSizeExceeded) || len(out) != 19 {
		t.Fatalf("batch count=%d error=%v", len(out), err)
	}
	for i, p := range out {
		if p.Type != packet.Data || p.Length != 1 || !bytes.Equal(p.Data, []byte{byte(i)}) {
			t.Fatalf("packet %d: %+v", i, p)
		}
	}
}
