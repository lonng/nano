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

package scheduler_test

import (
	"context"
	"fmt"

	"github.com/nano-ecosystem/nano/scheduler"
)

func ExampleLane() {
	lane := scheduler.NewLane()
	defer lane.Close()

	done := make(chan int, 1)
	sum := 0
	lane.Schedule(func() { sum += 10 })
	lane.Schedule(func() { sum += 32 })
	lane.Schedule(func() { done <- sum })

	fmt.Println(<-done)
	// Output:
	// 42
}

func ExampleActor() {
	type roomState struct{ players int }

	rooms := scheduler.NewActor(func(_ string) *roomState {
		return &roomState{}
	})
	defer rooms.Close()

	ctx := context.Background()
	_ = rooms.Exec(ctx, "room-1", func(r *roomState) error {
		r.players += 2
		return nil
	})
	count, _ := scheduler.Do(ctx, rooms, "room-1", func(r *roomState) (int, error) {
		return r.players, nil
	})

	fmt.Println(count)
	// Output:
	// 2
}

func ExampleAsync() {
	lane := scheduler.NewLane()
	defer lane.Close()

	ctx := scheduler.WithScheduler(context.Background(), lane)
	r1 := scheduler.Async(ctx, func(_ context.Context) (int, error) {
		return 21, nil
	})
	r2 := scheduler.ThenMap(r1, func(v int) (int, error) {
		return v * 2, nil
	})

	val, _ := r2.Await(ctx)
	fmt.Println(val)
	// Output:
	// 42
}
