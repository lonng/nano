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

package session

import (
	"fmt"
	"os"
	"sync/atomic"

	"github.com/bwmarrin/snowflake"
)

// ConnectionTracker tracks active connection counts and generates globally
// unique session IDs.
type ConnectionTracker interface {
	Increment()
	Decrement()
	Count() int64
	Reset()
	SessionID() int64
}

// Connections is the active ConnectionTracker used by New to allocate session
// IDs. By default it is seeded with the current OS process ID.
var Connections ConnectionTracker = newSnowflakeTracker(uint64(os.Getpid()))

// ResetNodeID reinitializes Connections with the specified Snowflake node ID
// (modulo 1024) so distinct Edge nodes never collide on generated session IDs.
func ResetNodeID(nodeID uint64) {
	Connections = newSnowflakeTracker(nodeID)
}

type snowflakeTracker struct {
	count atomic.Int64
	node  *snowflake.Node
}

func newSnowflakeTracker(nodeID uint64) *snowflakeTracker {
	n := int64(nodeID % 1024)
	sfNode, err := snowflake.NewNode(n)
	if err != nil {
		panic(fmt.Sprintf("session: failed to initialize snowflake node %d: %v", n, err))
	}
	return &snowflakeTracker{node: sfNode}
}

func (t *snowflakeTracker) Increment()   { t.count.Add(1) }
func (t *snowflakeTracker) Decrement()   { t.count.Add(-1) }
func (t *snowflakeTracker) Count() int64 { return t.count.Load() }
func (t *snowflakeTracker) Reset()       { t.count.Store(0) }

func (t *snowflakeTracker) SessionID() int64 {
	return t.node.Generate().Int64()
}
