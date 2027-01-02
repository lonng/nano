package testdata

import (
	"bytes"
	"testing"

	"google.golang.org/protobuf/proto"
)

func TestBenchmarkPingPongWire(t *testing.T) {
	for _, tc := range []struct {
		msg interface {
			proto.Message
			GetContent() string
		}
		key byte
	}{
		{&Ping{Content: "OK"}, 0x0a}, {&Pong{Content: "OK"}, 0x12},
	} {
		b, err := proto.Marshal(tc.msg)
		if err != nil || !bytes.Equal(b, []byte{tc.key, 2, 'O', 'K'}) {
			t.Fatalf("%T: encoded %x (%v)", tc.msg, b, err)
		}
		proto.Reset(tc.msg)
		if tc.msg.GetContent() != "" {
			t.Fatal("stale content after reset")
		}
		if err := proto.Unmarshal(b, tc.msg); err != nil || tc.msg.GetContent() != "OK" {
			t.Fatalf("decode %v: %v", tc.msg, err)
		}
		if err := proto.Unmarshal(b[:3], tc.msg); err == nil {
			t.Fatal("accepted a truncated string")
		}
	}
}
