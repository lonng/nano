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
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
)

type callMockResp struct {
	Message string
}

type callMockEntity struct {
	callFn func(ctx context.Context, route string, req, resp any) error
}

func (e *callMockEntity) ID() int64 { return 1 }
func (e *callMockEntity) RemoteAddr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080}
}
func (e *callMockEntity) Push(string, any) error       { return nil }
func (e *callMockEntity) Notify(string, any) error     { return nil }
func (e *callMockEntity) RespondMID(uint64, any) error { return nil }
func (e *callMockEntity) Close() error                 { return nil }
func (e *callMockEntity) Call(ctx context.Context, route string, req, resp any) error {
	return e.callFn(ctx, route, req, resp)
}

func TestNanoAsyncCallAndCallAsync(t *testing.T) {
	lane := scheduler.NewLane()
	defer lane.Close()

	ent := &callMockEntity{
		callFn: func(_ context.Context, route string, req, resp any) error {
			time.Sleep(5 * time.Millisecond)
			switch out := resp.(type) {
			case *callMockResp:
				out.Message = route + ":" + req.(string)
				return nil
			case *[]byte:
				*out = []byte(route + ":raw")
				return nil
			default:
				return errors.New("unsupported resp type")
			}
		},
	}
	s := session.New(ent)
	ctx := scheduler.WithScheduler(context.Background(), lane)

	// Typed pointer response via nano.Call.
	ptrResp, err := Call[*callMockResp](ctx, s, "Wallet.Deduct", "100")
	if err != nil || ptrResp.Message != "Wallet.Deduct:100" {
		t.Fatalf("Call[*callMockResp] = (%+v, %v)", ptrResp, err)
	}

	// Typed value response via nano.Call.
	valResp, err := Call[callMockResp](ctx, s, "Wallet.Check", "ok")
	if err != nil || valResp.Message != "Wallet.Check:ok" {
		t.Fatalf("Call[callMockResp] = (%+v, %v)", valResp, err)
	}

	// Raw []byte response via nano.Call.
	rawResp, err := Call[[]byte](ctx, s, "Raw.Ping", nil)
	if err != nil || string(rawResp) != "Raw.Ping:raw" {
		t.Fatalf("Call[[]byte] = (%q, %v)", string(rawResp), err)
	}

	// Parallel fan-out via nano.CallAsync + Await.
	r1 := CallAsync[*callMockResp](ctx, s, "Profile.Get", "u1")
	r2 := CallAsync[*callMockResp](ctx, s, "Bag.Get", "u1")
	p1, err1 := r1.Await(ctx)
	p2, err2 := r2.Await(ctx)
	if err1 != nil || err2 != nil || p1.Message != "Profile.Get:u1" || p2.Message != "Bag.Get:u1" {
		t.Fatalf("CallAsync fan-out = (%+v, %v) / (%+v, %v)", p1, err1, p2, err2)
	}

	// nano.Async + Then back on originating Lane.
	done := make(chan string, 1)
	Async(ctx, func(_ context.Context) (string, error) {
		return "loaded", nil
	}).Then(func(v string, err error) error {
		if err != nil {
			return err
		}
		done <- v
		return nil
	})
	if got := <-done; got != "loaded" {
		t.Fatalf("Async.Then got %q, want loaded", got)
	}

	// Nil session returns ErrNilSession.
	if _, err := Call[*callMockResp](ctx, nil, "X.Y", nil); !errors.Is(err, session.ErrNilSession) {
		t.Fatalf("nil session Call err = %v, want ErrNilSession", err)
	}
}
