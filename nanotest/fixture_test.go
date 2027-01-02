package nanotest

import (
	"errors"
	"testing"

	"github.com/nano-ecosystem/nano/session"
)

func TestIsolatedRequestAndNotify(t *testing.T) {
	a, left := NewSession()
	b, right := NewSession()
	defer a.Close()
	defer b.Close()
	if a.ID() == b.ID() || a.RemoteAddr().Network() != "nanotest" {
		t.Fatal("unexpected fixture identity")
	}
	ctx := NewRequestContext(a, 17, "Room.Join", nil)
	if s, ok := session.FromContext(ctx); !ok || s != a || session.RouteFromContext(ctx) != "Room.Join" {
		t.Fatal("request metadata lost")
	}
	if mid, ok := session.MIDFromContext(ctx); !ok || mid != 17 {
		t.Fatal("wrong MID")
	}
	if err := a.Notify("Room.Join", "hello"); err != nil {
		t.Fatal(err)
	}
	if len(left.notifies) != 1 || left.notifies[0].route != "Room.Join" || left.notifies[0].data != "hello" || len(right.notifies) != 0 {
		t.Fatal("notify capture mismatch")
	}
	if err := a.Push("Room.Join", 123); err != nil {
		t.Fatal(err)
	}
	if left.FindResponseByRoute("missing") != nil || left.FindResponseByRoute("Room.Join") != 123 || right.FindResponseByRoute("Room.Join") != nil {
		t.Fatal("push confused with notify or leaked into another fixture")
	}
	if err := a.Call(ctx, "Room.Join", nil, nil); !errors.Is(err, session.ErrCallUnsupported) {
		t.Fatalf("call: %v", err)
	}
	if err := a.Respond(ctx, "ack"); err != nil || left.LastResponse() != "ack" || right.LastResponse() != nil {
		t.Fatalf("response: %v", err)
	}
}
