package logic

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/examples/demo/tadpole/logic/protocol"
	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/nanotest"
	"github.com/nano-ecosystem/nano/session"
)

func fresh[T any](_ *T) *T { return new(T) }
func TestGuestIdentityAndWorld(t *testing.T) {
	old := env.Codec
	env.Codec = codec.JSON()
	t.Cleanup(func() { env.Codec = old })
	previous := session.Lifetime
	session.Lifetime = fresh(previous)
	t.Cleanup(func() { session.Lifetime = previous })
	ctx := t.Context()
	w := NewWorld()
	w.Init()
	mgr := NewManager()
	a, _ := nanotest.NewSession()
	b, observer := nanotest.NewSession()
	for _, s := range []*session.Session{a, b} {
		login, err := mgr.Login(ctx, s, &protocol.JoyLoginRequest{})
		if err != nil || login.ID != s.ID() || s.UID() != login.ID || login.Status != protocol.LoginStatusSucc {
			t.Fatalf("login %v %v", login, err)
		}
		enter, err := w.Enter(ctx, s, nil)
		if err != nil || enter.ID != login.ID {
			t.Fatalf("enter %v %v", enter, err)
		}
	}
	if _, err := w.Enter(ctx, a, nil); err == nil {
		t.Fatal("duplicate entry")
	}
	update := []byte{9, 1, 3}
	if err := w.Update(ctx, a, update); err != nil || !bytes.Equal(observer.FindResponseByRoute("update").([]byte), update) {
		t.Fatalf("update: %v", err)
	}
	if err := w.Message(ctx, a, &protocol.WorldMessage{ID: b.ID(), Message: "hi"}); err != nil {
		t.Fatal(err)
	}
	var msg protocol.WorldMessage
	if err := json.Unmarshal(observer.FindResponseByRoute("message").([]byte), &msg); err != nil {
		t.Fatal(err)
	}
	if msg.ID != a.ID() || msg.Message != "hi" {
		t.Fatalf("unexpected sender: %v", msg)
	}
	session.Lifetime.Close(a)
	var left protocol.LeaveWorldResponse
	if err := json.Unmarshal(observer.FindResponseByRoute("leave").([]byte), &left); err != nil || left.ID != a.ID() {
		t.Fatal("incorrect leave event")
	}
	session.Lifetime.Close(b)
	if w.Count() != 0 {
		t.Fatal("world did not drain")
	}
}
