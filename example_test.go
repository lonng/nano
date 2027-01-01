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

package nano_test

import (
	"context"
	"fmt"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/nanotest"
	"github.com/nano-ecosystem/nano/scheduler"
)

func ExampleNewGroup() {
	room := nano.NewGroup("lobby")
	s, ent := nanotest.NewSession()
	_ = s.Bind(1001)
	_ = room.Add(s)

	_ = room.Broadcast("onChat", []byte("welcome"))
	msg := ent.FindResponseByRoute("onChat").([]byte)
	fmt.Println("members:", room.Count(), "text:", string(msg))
	// Output:
	// members: 1 text: welcome
}

func ExampleAsync() {
	lane := scheduler.NewLane()
	defer lane.Close()

	ctx := scheduler.WithScheduler(context.Background(), lane)
	res := nano.Async(ctx, func(_ context.Context) (string, error) {
		return "player-profile", nil
	})

	val, err := res.Await(ctx)
	fmt.Println(val, err)
	// Output:
	// player-profile <nil>
}
