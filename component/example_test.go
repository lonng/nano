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

package component_test

import (
	"context"
	"fmt"

	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/session"
)

type Greeter struct {
	component.Base
}

type GreetReq struct{ Name string }
type GreetResp struct{ Greeting string }

func (g *Greeter) Hello(_ context.Context, _ *session.Session, req *GreetReq) (*GreetResp, error) {
	return &GreetResp{Greeting: "hi " + req.Name}, nil
}

func ExampleRegistry() {
	reg := component.NewRegistry()
	reg.Register(&Greeter{}, component.WithName("greeter"), component.WithDedicatedScheduler())

	entry := reg.List()[0]
	svc := component.NewService(entry.Comp, entry.Opts)
	defer svc.CloseScheduler()
	if err := svc.ExtractHandler(); err != nil {
		panic(err)
	}

	fmt.Println(svc.Name, len(svc.Handlers))
	// Output:
	// greeter 1
}
