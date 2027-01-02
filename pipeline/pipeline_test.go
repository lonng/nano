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

package pipeline

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/nano-ecosystem/nano/session"
)

func TestPipelineOrderAndShortCircuit(t *testing.T) {
	p := New()
	var order []string
	ctx := context.Background()

	p.Inbound().PushBack(func(_ context.Context, _ *session.Session, _ *Message) error {
		order = append(order, "second")
		return nil
	})
	p.Inbound().PushFront(func(_ context.Context, _ *session.Session, _ *Message) error {
		order = append(order, "first")
		return nil
	})
	p.Inbound().PushBack(func(_ context.Context, _ *session.Session, _ *Message) error {
		order = append(order, "third")
		return nil
	})

	if err := p.Inbound().Process(ctx, nil, &Message{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"first", "second", "third"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("execution order = %v, want %v", order, want)
	}

	sentinel := errors.New("stop")
	calledAfterErr := false
	p.Outbound().PushBack(func(_ context.Context, _ *session.Session, _ *Message) error {
		return sentinel
	})
	p.Outbound().PushBack(func(_ context.Context, _ *session.Session, _ *Message) error {
		calledAfterErr = true
		return nil
	})

	if err := p.Outbound().Process(ctx, nil, &Message{}); !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error, got %v", err)
	}
	if calledAfterErr {
		t.Fatal("expected subsequent outbound handler not to be called after error")
	}
}

func TestChannelPropagatesContextMutationAndError(t *testing.T) {
	for _, outbound := range []bool{false, true} {
		p := New()
		ch := p.Inbound()
		if outbound {
			ch = p.Outbound()
		}
		s := session.New(nil)
		ctx, cancel := context.WithCancel(t.Context())
		msg := &Message{Route: "join"}
		rejected := errors.New("denied")
		ch.PushBack(func(got context.Context, owner *session.Session, m *Message) error {
			if got != ctx || owner != s || m != msg || m.Route != "room.join" || !errors.Is(got.Err(), context.Canceled) {
				t.Fatal("context, owner or message was replaced")
			}
			return rejected
		})
		ch.PushFront(func(_ context.Context, _ *session.Session, m *Message) error { m.Route = "room." + m.Route; return nil })
		ch.PushBack(func(context.Context, *session.Session, *Message) error { t.Fatal("ran after rejection"); return nil })
		cancel()
		if err := ch.Process(ctx, s, msg); !errors.Is(err, rejected) {
			t.Fatalf("outbound=%t, got %v", outbound, err)
		}
	}
}
