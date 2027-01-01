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

package nano

import (
	"net"
	"testing"

	"github.com/nano-ecosystem/nano/session"
)

type noopNetEntity struct{ id int64 }

func (e *noopNetEntity) ID() int64                    { return e.id }
func (e *noopNetEntity) RemoteAddr() net.Addr         { return &net.TCPAddr{} }
func (e *noopNetEntity) Push(string, any) error       { return nil }
func (e *noopNetEntity) Notify(string, any) error     { return nil }
func (e *noopNetEntity) RespondMID(uint64, any) error { return nil }
func (e *noopNetEntity) Close() error                 { return nil }

func BenchmarkGroupBroadcast100(b *testing.B) {
	g := NewGroup("bench-room")
	for i := int64(1); i <= 100; i++ {
		s := session.NewWithID(i, &noopNetEntity{id: i})
		_ = s.Bind(i)
		_ = g.Add(s)
	}
	payload := []byte(`{"msg":"hello world"}`)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if err := g.Broadcast("onChat", payload); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGroupMulticast100(b *testing.B) {
	g := NewGroup("bench-room")
	for i := int64(1); i <= 100; i++ {
		s := session.NewWithID(i, &noopNetEntity{id: i})
		_ = s.Bind(i)
		_ = g.Add(s)
	}
	payload := []byte(`{"msg":"hello odd"}`)
	filter := func(s *session.Session) bool { return s.UID()%2 == 1 }
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if err := g.Multicast("onChat", payload, filter); err != nil {
			b.Fatal(err)
		}
	}
}
