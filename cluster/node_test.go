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

package cluster_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/nano-ecosystem/nano/benchmark/io"
	"github.com/nano-ecosystem/nano/benchmark/testdata"
	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
)

type (
	MasterComponent struct{ component.Base }
	GateComponent   struct{ component.Base }
	GameComponent   struct{ component.Base }
)

func (c *MasterComponent) Test(s *session.Session, _ []byte) error {
	return s.Push("test", &testdata.Pong{Content: "master server pong"})
}

func (c *GateComponent) Test(s *session.Session, _ *testdata.Ping) error {
	return s.Push("test", &testdata.Pong{Content: "gate server pong"})
}

func (c *GateComponent) Test2(s *session.Session, _ *testdata.Ping) error {
	return s.Response(&testdata.Pong{Content: "gate server pong2"})
}

func (c *GameComponent) Test(s *session.Session, _ []byte) error {
	return s.Push("test", &testdata.Pong{Content: "game server pong"})
}

func (c *GameComponent) Test2(s *session.Session, _ *testdata.Ping) error {
	return s.Response(&testdata.Pong{Content: "game server pong2"})
}

func assertStringSlice(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestNodeStartup(t *testing.T) {
	go scheduler.Sched()
	defer scheduler.Close()

	masterComps := &component.Components{}
	masterComps.Register(&MasterComponent{})
	masterNode := &cluster.Node{
		Options: cluster.Options{
			IsCoordinator: true,
			Components:    masterComps,
		},
		ServiceAddr: "127.0.0.1:4450",
	}
	if err := masterNode.Startup(); err != nil {
		t.Fatalf("masterNode.Startup failed: %v", err)
	}
	defer masterNode.Shutdown()

	masterHandler := masterNode.Handler()
	assertStringSlice(t, masterHandler.LocalService(), []string{"MasterComponent"})

	member1Comps := &component.Components{}
	member1Comps.Register(&GateComponent{})
	memberNode1 := &cluster.Node{
		Options: cluster.Options{
			AdvertiseAddr: "127.0.0.1:4450",
			ClientAddr:    "127.0.0.1:14452",
			Components:    member1Comps,
		},
		ServiceAddr: "127.0.0.1:14451",
	}
	if err := memberNode1.Startup(); err != nil {
		t.Fatalf("memberNode1.Startup failed: %v", err)
	}
	defer memberNode1.Shutdown()

	member1Handler := memberNode1.Handler()
	assertStringSlice(t, masterHandler.LocalService(), []string{"MasterComponent"})
	assertStringSlice(t, masterHandler.RemoteService(), []string{"GateComponent"})
	assertStringSlice(t, member1Handler.LocalService(), []string{"GateComponent"})
	assertStringSlice(t, member1Handler.RemoteService(), []string{"MasterComponent"})

	member2Comps := &component.Components{}
	member2Comps.Register(&GameComponent{})
	memberNode2 := &cluster.Node{
		Options: cluster.Options{
			AdvertiseAddr: "127.0.0.1:4450",
			Components:    member2Comps,
		},
		ServiceAddr: "127.0.0.1:24451",
	}
	if err := memberNode2.Startup(); err != nil {
		t.Fatalf("memberNode2.Startup failed: %v", err)
	}
	defer memberNode2.Shutdown()

	member2Handler := memberNode2.Handler()
	assertStringSlice(t, masterHandler.LocalService(), []string{"MasterComponent"})
	assertStringSlice(t, masterHandler.RemoteService(), []string{"GameComponent", "GateComponent"})
	assertStringSlice(t, member1Handler.LocalService(), []string{"GateComponent"})
	assertStringSlice(t, member1Handler.RemoteService(), []string{"GameComponent", "MasterComponent"})
	assertStringSlice(t, member2Handler.LocalService(), []string{"GameComponent"})
	assertStringSlice(t, member2Handler.RemoteService(), []string{"GateComponent", "MasterComponent"})

	connector := io.NewConnector()
	defer connector.Close()

	chWait := make(chan struct{})
	connector.OnConnected(func() {
		chWait <- struct{}{}
	})

	if err := connector.Start("127.0.0.1:14452"); err != nil {
		t.Fatalf("connector.Start failed: %v", err)
	}
	<-chWait

	onResult := make(chan string)
	connector.On("test", func(data any) {
		onResult <- string(data.([]byte))
	})

	if err := connector.Notify("GateComponent.Test", &testdata.Ping{Content: "ping"}); err != nil {
		t.Fatalf("Notify GateComponent.Test failed: %v", err)
	}
	if got := <-onResult; !strings.Contains(got, "gate server pong") {
		t.Fatalf("unexpected response %q", got)
	}

	if err := connector.Notify("GameComponent.Test", &testdata.Ping{Content: "ping"}); err != nil {
		t.Fatalf("Notify GameComponent.Test failed: %v", err)
	}
	if got := <-onResult; !strings.Contains(got, "game server pong") {
		t.Fatalf("unexpected response %q", got)
	}

	if err := connector.Request("GateComponent.Test2", &testdata.Ping{Content: "ping"}, func(data any) {
		onResult <- string(data.([]byte))
	}); err != nil {
		t.Fatalf("Request GateComponent.Test2 failed: %v", err)
	}
	if got := <-onResult; !strings.Contains(got, "gate server pong2") {
		t.Fatalf("unexpected response %q", got)
	}

	if err := connector.Request("GameComponent.Test2", &testdata.Ping{Content: "ping"}, func(data any) {
		onResult <- string(data.([]byte))
	}); err != nil {
		t.Fatalf("Request GameComponent.Test2 failed: %v", err)
	}
	if got := <-onResult; !strings.Contains(got, "game server pong2") {
		t.Fatalf("unexpected response %q", got)
	}

	if err := connector.Notify("MasterComponent.Test", &testdata.Ping{Content: "ping"}); err != nil {
		t.Fatalf("Notify MasterComponent.Test failed: %v", err)
	}
	if got := <-onResult; !strings.Contains(got, "master server pong") {
		t.Fatalf("unexpected response %q", got)
	}
}
