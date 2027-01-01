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

package cluster

import (
	"context"

	"github.com/nano-ecosystem/nano/cluster/clusterpb"
)

// Discovery abstracts cluster service registration and dynamic peer discovery
// so external backends (such as etcd, Consul, NATS, or Kubernetes) can replace
// Nano's built-in Master node without changing application code.
type Discovery interface {
	// Register publishes self into the service registry and returns the
	// current list of known cluster members.
	Register(ctx context.Context, self *clusterpb.MemberInfo) ([]*clusterpb.MemberInfo, error)

	// Unregister removes serviceAddr from the service registry during shutdown.
	Unregister(ctx context.Context, serviceAddr string) error

	// Watch subscribes to subsequent topology changes. onAdd is invoked when a
	// peer joins or updates its metadata; onRemove is invoked when a peer leaves.
	Watch(onAdd func(*clusterpb.MemberInfo), onRemove func(serviceAddr string))

	// Close releases any background watchers or client connections held by the
	// discovery implementation.
	Close() error
}
