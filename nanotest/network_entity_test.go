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

package nanotest_test

import (
	"testing"

	"github.com/nano-ecosystem/nano/nanotest"
)

func TestNetworkEntity(t *testing.T) {
	sess, entity := nanotest.NewSession()

	if entity.LastResponse() != nil {
		t.Fatalf("expected nil LastResponse, got %v", entity.LastResponse())
	}

	ctx := nanotest.NewRequestContext(sess, 7, "room.Join", nil)
	if err := sess.Respond(ctx, "hello"); err != nil {
		t.Fatalf("Respond failed: %v", err)
	}
	if got, ok := entity.LastResponse().(string); !ok || got != "hello" {
		t.Fatalf("LastResponse() = %v, want hello", entity.LastResponse())
	}
	if got, ok := entity.FindResponseByMID(7).(string); !ok || got != "hello" {
		t.Fatalf("FindResponseByMID(7) = %v, want hello", entity.FindResponseByMID(7))
	}
	if err := entity.RespondMID(7, "dup"); err == nil {
		t.Fatal("expected duplicate message id error")
	}

	if entity.FindResponseByRoute("t.tt") != nil {
		t.Fatalf("expected nil FindResponseByRoute, got %v", entity.FindResponseByRoute("t.tt"))
	}
	if err := entity.Push("t.tt", "test"); err != nil {
		t.Fatalf("Push failed: %v", err)
	}
	if got, ok := entity.FindResponseByRoute("t.tt").(string); !ok || got != "test" {
		t.Fatalf("FindResponseByRoute(t.tt) = %v, want test", entity.FindResponseByRoute("t.tt"))
	}

	if entity.RemoteAddr().String() != "nanotest-addr" {
		t.Fatalf("RemoteAddr() = %q, want nanotest-addr", entity.RemoteAddr().String())
	}
	if err := entity.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	if !entity.Closed() || entity.Kicked() {
		t.Fatalf("unexpected close state: closed=%v kicked=%v", entity.Closed(), entity.Kicked())
	}

	kickSess, kickEntity := nanotest.NewSession()
	if err := kickSess.Kick("maintenance"); err != nil {
		t.Fatalf("Kick failed: %v", err)
	}
	if !kickEntity.Kicked() || !kickEntity.Closed() || kickEntity.KickReason() != "maintenance" {
		t.Fatalf("unexpected kick state: kicked=%v closed=%v reason=%q",
			kickEntity.Kicked(), kickEntity.Closed(), kickEntity.KickReason())
	}
}
