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
	"context"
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
	SeedComponent   struct{ component.Base }
	EdgeComponent   struct{ component.Base }
	DomainComponent struct{ component.Base }
)

func (c *SeedComponent) Test(_ context.Context, s *session.Session, _ []byte) error {
	return s.Push("test", &testdata.Pong{Content: "seed node pong"})
}

func (c *EdgeComponent) Test(_ context.Context, s *session.Session, _ *testdata.Ping) error {
	return s.Push("test", &testdata.Pong{Content: "edge node pong"})
}

func (c *EdgeComponent) Test2(_ context.Context, _ *session.Session, _ *testdata.Ping) (*testdata.Pong, error) {
	return &testdata.Pong{Content: "edge node pong2"}, nil
}

func (c *DomainComponent) Test(_ context.Context, s *session.Session, _ []byte) error {
	return s.Push("test", &testdata.Pong{Content: "domain node pong"})
}

func (c *DomainComponent) Test2(_ context.Context, _ *session.Session, _ *testdata.Ping) (*testdata.Pong, error) {
	return &testdata.Pong{Content: "domain node pong2"}, nil
}

func assertStringSlice(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestNodeRole(t *testing.T) {
	tests := []struct {
		name string
		opts cluster.Options
		want string
	}{
		{
			name: "default unified node",
			opts: cluster.Options{ClientAddr: ":3250"},
			want: cluster.RoleUnified,
		},
		{
			name: "elastic unified node with seed and client ingress",
			opts: cluster.Options{IsSeed: true, ClientAddr: ":3250"},
			want: cluster.RoleUnified,
		},
		{
			name: "seed node",
			opts: cluster.Options{IsSeed: true},
			want: cluster.RoleSeed,
		},
		{
			name: "edge node with seed addr",
			opts: cluster.Options{SeedAddr: "127.0.0.1:24560", ClientAddr: ":24590"},
			want: cluster.RoleEdge,
		},
		{
			name: "domain node with seed addr",
			opts: cluster.Options{SeedAddr: "127.0.0.1:24560"},
			want: cluster.RoleDomain,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			n := &cluster.Node{Options: tc.opts}
			if got := n.Role(); got != tc.want {
				t.Fatalf("Role() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNodeStartup(t *testing.T) {
	go scheduler.Run()
	defer scheduler.Close()

	seedComps := component.NewRegistry()
	seedComps.Register(&SeedComponent{})
	seedNode := &cluster.Node{
		Options: cluster.Options{
			IsSeed:     true,
			Components: seedComps,
		},
		ServiceAddr: "127.0.0.1:4450",
	}
	if err := seedNode.Startup(); err != nil {
		t.Fatalf("seedNode.Startup failed: %v", err)
	}
	defer seedNode.Shutdown()

	if seedNode.Role() != cluster.RoleSeed {
		t.Fatalf("seedNode.Role() = %q, want %q", seedNode.Role(), cluster.RoleSeed)
	}

	seedHandler := seedNode.Handler()
	assertStringSlice(t, seedHandler.LocalService(), []string{"SeedComponent"})

	edgeComps := component.NewRegistry()
	edgeComps.Register(&EdgeComponent{})
	edgeNode := &cluster.Node{
		Options: cluster.Options{
			SeedAddr:   "127.0.0.1:4450",
			ClientAddr: "127.0.0.1:14452",
			Components: edgeComps,
		},
		ServiceAddr: "127.0.0.1:14451",
	}
	if err := edgeNode.Startup(); err != nil {
		t.Fatalf("edgeNode.Startup failed: %v", err)
	}
	defer edgeNode.Shutdown()

	if edgeNode.Role() != cluster.RoleEdge {
		t.Fatalf("edgeNode.Role() = %q, want %q", edgeNode.Role(), cluster.RoleEdge)
	}

	edgeHandler := edgeNode.Handler()
	assertStringSlice(t, seedHandler.LocalService(), []string{"SeedComponent"})
	assertStringSlice(t, seedHandler.RemoteService(), []string{"EdgeComponent"})
	assertStringSlice(t, edgeHandler.LocalService(), []string{"EdgeComponent"})
	assertStringSlice(t, edgeHandler.RemoteService(), []string{"SeedComponent"})

	domainComps := component.NewRegistry()
	domainComps.Register(&DomainComponent{})
	domainNode := &cluster.Node{
		Options: cluster.Options{
			SeedAddr:   "127.0.0.1:4450",
			Components: domainComps,
		},
		ServiceAddr: "127.0.0.1:24451",
	}
	if err := domainNode.Startup(); err != nil {
		t.Fatalf("domainNode.Startup failed: %v", err)
	}
	defer domainNode.Shutdown()

	if domainNode.Role() != cluster.RoleDomain {
		t.Fatalf("domainNode.Role() = %q, want %q", domainNode.Role(), cluster.RoleDomain)
	}

	domainHandler := domainNode.Handler()
	assertStringSlice(t, seedHandler.LocalService(), []string{"SeedComponent"})
	assertStringSlice(t, seedHandler.RemoteService(), []string{"DomainComponent", "EdgeComponent"})
	assertStringSlice(t, edgeHandler.LocalService(), []string{"EdgeComponent"})
	assertStringSlice(t, edgeHandler.RemoteService(), []string{"DomainComponent", "SeedComponent"})
	assertStringSlice(t, domainHandler.LocalService(), []string{"DomainComponent"})
	assertStringSlice(t, domainHandler.RemoteService(), []string{"EdgeComponent", "SeedComponent"})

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

	if err := connector.Notify("EdgeComponent.Test", &testdata.Ping{Content: "ping"}); err != nil {
		t.Fatalf("Notify EdgeComponent.Test failed: %v", err)
	}
	if got := <-onResult; !strings.Contains(got, "edge node pong") {
		t.Fatalf("unexpected response %q", got)
	}

	if err := connector.Notify("DomainComponent.Test", &testdata.Ping{Content: "ping"}); err != nil {
		t.Fatalf("Notify DomainComponent.Test failed: %v", err)
	}
	if got := <-onResult; !strings.Contains(got, "domain node pong") {
		t.Fatalf("unexpected response %q", got)
	}

	if err := connector.Request("EdgeComponent.Test2", &testdata.Ping{Content: "ping"}, func(data any) {
		onResult <- string(data.([]byte))
	}); err != nil {
		t.Fatalf("Request EdgeComponent.Test2 failed: %v", err)
	}
	if got := <-onResult; !strings.Contains(got, "edge node pong2") {
		t.Fatalf("unexpected response %q", got)
	}

	if err := connector.Request("DomainComponent.Test2", &testdata.Ping{Content: "ping"}, func(data any) {
		onResult <- string(data.([]byte))
	}); err != nil {
		t.Fatalf("Request DomainComponent.Test2 failed: %v", err)
	}
	if got := <-onResult; !strings.Contains(got, "domain node pong2") {
		t.Fatalf("unexpected response %q", got)
	}

	if err := connector.Notify("SeedComponent.Test", &testdata.Ping{Content: "ping"}); err != nil {
		t.Fatalf("Notify SeedComponent.Test failed: %v", err)
	}
	if got := <-onResult; !strings.Contains(got, "seed node pong") {
		t.Fatalf("unexpected response %q", got)
	}
}
