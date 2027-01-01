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

package cluster

import (
	"context"
	"net"
	"reflect"
	"sync"
	"testing"

	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/session"
)

type memoryDiscoveryHub struct {
	mu       sync.Mutex
	members  map[string]*clusterpb.MemberInfo
	watchers []*memoryDiscoveryClient
}

type memoryDiscoveryClient struct {
	hub      *memoryDiscoveryHub
	onAdd    func(*clusterpb.MemberInfo)
	onRemove func(string)
	closed   bool
}

func newMemoryDiscoveryHub() *memoryDiscoveryHub {
	return &memoryDiscoveryHub{
		members: make(map[string]*clusterpb.MemberInfo),
	}
}

func (h *memoryDiscoveryHub) newClient() *memoryDiscoveryClient {
	c := &memoryDiscoveryClient{hub: h}
	h.mu.Lock()
	h.watchers = append(h.watchers, c)
	h.mu.Unlock()
	return c
}

func (c *memoryDiscoveryClient) Register(_ context.Context, self *clusterpb.MemberInfo) ([]*clusterpb.MemberInfo, error) {
	c.hub.mu.Lock()
	existing := make([]*clusterpb.MemberInfo, 0, len(c.hub.members))
	for _, m := range c.hub.members {
		existing = append(existing, m)
	}
	c.hub.members[self.ServiceAddr] = self
	watchers := make([]*memoryDiscoveryClient, len(c.hub.watchers))
	copy(watchers, c.hub.watchers)
	c.hub.mu.Unlock()

	for _, w := range watchers {
		if w != c && !w.closed && w.onAdd != nil {
			w.onAdd(self)
		}
	}
	return existing, nil
}

func (c *memoryDiscoveryClient) Unregister(_ context.Context, serviceAddr string) error {
	c.hub.mu.Lock()
	delete(c.hub.members, serviceAddr)
	watchers := make([]*memoryDiscoveryClient, len(c.hub.watchers))
	copy(watchers, c.hub.watchers)
	c.hub.mu.Unlock()

	for _, w := range watchers {
		if w != c && !w.closed && w.onRemove != nil {
			w.onRemove(serviceAddr)
		}
	}
	return nil
}

func (c *memoryDiscoveryClient) Watch(onAdd func(*clusterpb.MemberInfo), onRemove func(string)) {
	c.hub.mu.Lock()
	c.onAdd = onAdd
	c.onRemove = onRemove
	c.hub.mu.Unlock()
}

func (c *memoryDiscoveryClient) Close() error {
	c.hub.mu.Lock()
	c.closed = true
	c.hub.mu.Unlock()
	return nil
}

type DiscoverySvcA struct{ component.Base }
type DiscoverySvcB struct{ component.Base }

func (DiscoverySvcA) Ping(_ context.Context, _ *session.Session, _ []byte) error { return nil }
func (DiscoverySvcB) Ping(_ context.Context, _ *session.Session, _ []byte) error { return nil }

func freeLocalAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func TestPluggableDiscoveryJoinLeaveAndRouteInvalidation(t *testing.T) {
	hub := newMemoryDiscoveryHub()

	compsA := component.NewRegistry()
	compsA.Register(&DiscoverySvcA{})
	addrA := freeLocalAddr(t)
	nodeA := &Node{
		ServiceAddr: addrA,
		Options: Options{
			Label:      "node-a",
			Components: compsA,
			Discovery:  hub.newClient(),
		},
	}
	if err := nodeA.Startup(); err != nil {
		t.Fatalf("nodeA.Startup failed: %v", err)
	}
	defer nodeA.Shutdown()

	compsB := component.NewRegistry()
	compsB.Register(&DiscoverySvcB{})
	addrB := freeLocalAddr(t)
	nodeB := &Node{
		ServiceAddr: addrB,
		Options: Options{
			Label:      "node-b",
			Components: compsB,
			Discovery:  hub.newClient(),
		},
	}
	if err := nodeB.Startup(); err != nil {
		t.Fatalf("nodeB.Startup failed: %v", err)
	}

	if got := nodeA.Handler().RemoteService(); !reflect.DeepEqual(got, []string{"DiscoverySvcB"}) {
		t.Fatalf("nodeA remote services = %v, want [DiscoverySvcB]", got)
	}
	if got := nodeB.Handler().RemoteService(); !reflect.DeepEqual(got, []string{"DiscoverySvcA"}) {
		t.Fatalf("nodeB remote services = %v, want [DiscoverySvcA]", got)
	}

	// Bind a sticky route on nodeA pointing at nodeB, then shut down nodeB.
	s := session.New(nil)
	s.Router().Bind("DiscoverySvcB", addrB)
	nodeA.storeSession(s)

	nodeB.Shutdown()

	if got := nodeA.Handler().RemoteService(); len(got) != 0 {
		t.Fatalf("expected nodeA remote services empty after nodeB shutdown, got %v", got)
	}
	if _, found := s.Router().Find("DiscoverySvcB"); found {
		t.Fatal("expected sticky route to nodeB to be invalidated after discovery removal")
	}
}
