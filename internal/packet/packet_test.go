package packet

import "testing"

func TestPacketTypesAndDiagnostics(t *testing.T) {
	for index, kind := range []Type{Handshake, HandshakeAck, Heartbeat, Data, Kick} {
		if int(kind) != index+1 {
			t.Fatalf("wire type %d changed to %d", index+1, kind)
		}
	}
	p := New()
	if p.Length != 0 || p.Data != nil {
		t.Fatalf("new packet contains data: %v", p)
	}
	p.Type, p.Data, p.Length = Data, []byte("ok"), 2
	if got := p.String(); got != "Type: 4, Length: 2, Data: ok" {
		t.Fatal(got)
	}
}
