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

package service

import (
	"fmt"
	"sync/atomic"

	"github.com/bwmarrin/snowflake"
)

// defaultConnectionServer implements Connection using a Snowflake node for
// collision-free session ID generation across multiple gate servers.
type defaultConnectionServer struct {
	count int64
	node  *snowflake.Node
}

func newDefaultConnectionServer(node uint64) *defaultConnectionServer {
	n := int64(node % 1024)
	sfNode, err := snowflake.NewNode(n)
	if err != nil {
		panic(fmt.Sprintf("service: failed to initialize snowflake node %d: %v", n, err))
	}
	return &defaultConnectionServer{
		node: sfNode,
	}
}

// Increment increases the active connection count by one.
func (dcs *defaultConnectionServer) Increment() {
	atomic.AddInt64(&dcs.count, 1)
}

// Decrement decreases the active connection count by one.
func (dcs *defaultConnectionServer) Decrement() {
	atomic.AddInt64(&dcs.count, -1)
}

// Count returns the current active connection count.
func (dcs *defaultConnectionServer) Count() int64 {
	return atomic.LoadInt64(&dcs.count)
}

// Reset resets the active connection count to zero.
func (dcs *defaultConnectionServer) Reset() {
	atomic.StoreInt64(&dcs.count, 0)
}

// SessionID generates and returns a globally unique Snowflake session ID.
func (dcs *defaultConnectionServer) SessionID() int64 {
	return dcs.node.Generate().Int64()
}
