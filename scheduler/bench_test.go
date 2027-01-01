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

package scheduler

import (
	"context"
	"testing"
)

func BenchmarkLaneSchedule(b *testing.B) {
	lane := NewLane()
	defer lane.Close()

	done := make(chan struct{})
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		if i == b.N-1 {
			lane.Schedule(func() { close(done) })
		} else {
			lane.Schedule(func() {})
		}
	}
	<-done
}

func BenchmarkKeyedQueueSubmit(b *testing.B) {
	q := NewKeyedQueue[string]()
	defer q.Close()
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if err := q.Submit(ctx, "room-1", func() {}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkActorExec(b *testing.B) {
	type counter struct{ n int }
	a := NewActor(func(_ string) *counter { return &counter{} })
	defer a.Close()
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if err := a.Exec(ctx, "entity-1", func(c *counter) error {
			c.n++
			return nil
		}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkResultReadyAwait(b *testing.B) {
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		r := ReadyResult(ctx, 42, nil)
		if _, err := r.Await(ctx); err != nil {
			b.Fatal(err)
		}
	}
}
