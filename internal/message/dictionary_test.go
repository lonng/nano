package message

import (
	"bytes"
	"errors"
	"testing"

	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/internal/env"
)

func TestDictionaryWireAndPayload(t *testing.T) {
	oldRoutes, oldCodes, oldCodec := routes, codes, env.Codec
	t.Cleanup(func() { routes, codes, env.Codec = oldRoutes, oldCodes, oldCodec })
	routes, codes = map[string]uint16{}, map[uint16]string{}
	if m, ok := GetDictionary(); ok || m != nil {
		t.Fatal("non-empty dictionary")
	}
	for range 2 {
		SetDictionary(map[string]uint16{"  Room.Join ": 0x1234})
	}
	if m, ok := GetDictionary(); !ok || len(m) != 1 || m["Room.Join"] != 0x1234 {
		t.Fatalf("mapping %v", m)
	}
	m := Message{Type: Notify, Route: "Room.Join", Data: []byte("go")}
	if m.Type.String() != "Notify" || m.String() != "Notify Room.Join (2bytes)" {
		t.Fatal(m.String())
	}
	b, err := m.Encode()
	if err != nil || !bytes.Equal(b, []byte{3, 0x12, 0x34, 'g', 'o'}) {
		t.Fatalf("wire %x: %v", b, err)
	}
	decoded, err := Decode(b)
	if err != nil || !decoded.compressed || decoded.Route != m.Route || !bytes.Equal(decoded.Data, m.Data) {
		t.Fatalf("decoded %v: %v", decoded, err)
	}
	for _, tc := range []struct {
		wire []byte
		want error
	}{{b[:2], ErrWrongMessage}, {[]byte{3, 0x12, 0x35}, ErrRouteInfoNotFound}} {
		if _, err := Decode(tc.wire); !errors.Is(err, tc.want) {
			t.Fatalf("decode %x: %v", tc.wire, err)
		}
	}
	env.Codec = codec.JSON()
	if got, err := Serialize(m.Data); err != nil || !bytes.Equal(got, m.Data) {
		t.Errorf("raw payload %x: %v", got, err)
	}
	if got, err := Serialize("go"); err != nil || string(got) != `"go"` {
		t.Errorf("JSON payload %x: %v", got, err)
	}
	if _, err := Serialize(make(chan int)); err == nil {
		t.Fatal("lost codec error")
	}
}
