package main

import (
	"testing"

	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/nanotest"
)

func TestUIDRouting(t *testing.T) {
	s, _ := nanotest.NewSession()
	if customRemoteServiceRoute("room", s, nil) != nil {
		t.Fatal("routed without members")
	}
	members := []*clusterpb.MemberInfo{{ServiceAddr: "a"}, {ServiceAddr: "b"}}
	for _, uid := range []int64{1, 2, 3, 1<<54 + 1} {
		if err := s.Bind(uid); err != nil {
			t.Fatal(err)
		}
		if got := customRemoteServiceRoute("room", s, members); got != members[uid%2] {
			t.Fatalf("uid %d: %v", uid, got)
		}
		if got := customRemoteServiceRoute("room", s, members[:1]); got != members[0] {
			t.Fatal("routed to removed member")
		}
	}
}

func TestRoleArguments(t *testing.T) {
	t.Setenv("NANO_NODE_ID", "bad")
	t.Setenv("NANO_LISTEN", "localhost:7234")
	if f := newEdgeCmd().Flag("node-id"); f.DefValue != "2" {
		t.Fatalf("invalid node ID fallback: %v", f)
	}
	t.Setenv("NANO_NODE_ID", "19")
	edge := newEdgeCmd()
	if edge.Flag("node-id").DefValue != "19" || edge.Flag("listen").DefValue != "localhost:7234" {
		t.Fatal("environment ignored")
	}
	edge.SetArgs([]string{"--listen=node:4", "--seed="})
	if err := edge.Execute(); err == nil || edge.Flag("listen").Value.String() != "node:4" {
		t.Fatalf("flag precedence: %v", err)
	}
	seed := newSeedCmd()
	seed.SetArgs([]string{"--listen="})
	if err := seed.Execute(); err == nil {
		t.Fatal("started an unaddressable Seed")
	}
	chat := newChatCmd()
	chat.SetArgs([]string{"--seed="})
	if err := chat.Execute(); err == nil {
		t.Fatal("started a Domain with no Seed")
	}
	for _, err := range []error{runChat("s", "", ""), runEdge("s", "", "c", "tcp", "", 1), runEdge("s", "e", "", "ws", "", 1)} {
		if err == nil {
			t.Fatal("accepted missing listener")
		}
	}
}
