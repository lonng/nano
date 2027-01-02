package env

import (
	"net/http"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/codec"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestDefaultsAndIsolatedOverrides(t *testing.T) {
	check := func() {
		t.Helper()
		if Die == nil || Debug || Heartbeat != 30*time.Second || RPCTimeout != 10*time.Second || WriteBacklog != 16 || MaxConnections != 0 || HandshakeTimeout != 0 || WriteFlushInterval != 0 {
			t.Fatal("unexpected initial runtime limits")
		}
		select {
		case <-Die:
			t.Fatal("runtime already shut down")
		default:
		}
		if !CheckOrigin(&http.Request{}) || HandshakeValidator(nil, nil) != nil || IPFilter != nil {
			t.Fatal("unexpected default validator")
		}
		b, err := Codec.Marshal(wrapperspb.String("x"))
		if err != nil || string(b) != "\x0a\x01x" {
			t.Fatalf("protobuf: %x %v", b, err)
		}
	}
	check()
	t.Run("override", func(t *testing.T) {
		heartbeat, origin, c := Heartbeat, CheckOrigin, Codec
		t.Cleanup(func() { Heartbeat, CheckOrigin, Codec = heartbeat, origin, c })
		Heartbeat = time.Second
		CheckOrigin = func(*http.Request) bool { return false }
		Codec = codec.JSON()
		b, err := Codec.Marshal("x")
		if Heartbeat != time.Second || CheckOrigin(nil) || err != nil || string(b) != `"x"` {
			t.Fatal("override ignored")
		}
	})
	check()
}
