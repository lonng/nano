package main

import (
	"encoding/json"
	"testing"

	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/internal/env"

	"github.com/nano-ecosystem/nano/nanotest"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/session"
)

func fresh[T any](_ *T) *T { return new(T) }

func TestRoomMembershipAndTraffic(t *testing.T) {
	old := env.Codec
	env.Codec = codec.JSON()
	t.Cleanup(func() { env.Codec = old })
	previous := session.Lifetime
	session.Lifetime = fresh(previous)
	t.Cleanup(func() { session.Lifetime = previous })
	ctx := t.Context()
	m := NewRoomManager()
	m.AfterInit()
	t.Cleanup(m.timer.Stop)
	a, first := nanotest.NewSession()
	b, second := nanotest.NewSession()
	msg := &UserMessage{Name: "A", Content: "test"}
	if err := m.Message(ctx, a, msg); err == nil {
		t.Fatal("allowed message before join")
	}
	for _, s := range []*session.Session{a, b} {
		resp, err := m.Join(ctx, s, nil)
		if err != nil || resp.Result != "success" || s.UID() != s.ID() {
			t.Fatalf("join: %v, %v", resp, err)
		}
	}
	members := second.FindResponseByRoute("onMembers").(*AllMembers)
	if len(members.Members) != 1 || members.Members[0] != a.ID() || first.FindResponseByRoute("onNewUser") == nil {
		t.Fatal("incorrect join events")
	}
	if _, err := m.Join(ctx, b, nil); err == nil {
		t.Fatal("duplicate join")
	}
	session.Lifetime.Close(a)
	if err := m.Message(ctx, b, msg); err != nil {
		t.Fatal(err)
	}
	var got UserMessage
	if err := json.Unmarshal(second.FindResponseByRoute("onMessage").([]byte), &got); err != nil {
		t.Fatal(err)
	}
	if first.FindResponseByRoute("onMessage") != nil || got != *msg {
		t.Fatal("wrong recipients")
	}
	session.Lifetime.Close(b)
	if m.rooms[testRoomID].group.Count() != 0 {
		t.Fatal("room did not drain")
	}
	st := &stats{}
	st.AfterInit()
	t.Cleanup(st.timer.Stop)
	if err := st.inbound(ctx, b, &pipeline.Message{Data: []byte("hi")}); err != nil {
		t.Fatal(err)
	}
	if err := st.outbound(ctx, b, &pipeline.Message{Data: []byte("bye")}); err != nil {
		t.Fatal(err)
	}
	if st.inboundBytes != 2 || st.outboundBytes != 3 {
		t.Fatal("wrong byte totals")
	}
}
