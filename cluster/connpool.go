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
	"errors"
	"sync"
	"sync/atomic"

	"github.com/nano-ecosystem/nano/internal/log"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const defaultConnPoolSize = 10

type connPool struct {
	index uint32
	v     []*grpc.ClientConn
}

type rpcClient struct {
	sync.RWMutex
	isClosed bool
	secure   bool
	options  []grpc.DialOption
	pools    map[string]*connPool
}

func newConnArray(maxSize uint, addr string, opts []grpc.DialOption) (*connPool, error) {
	a := &connPool{
		v: make([]*grpc.ClientConn, maxSize),
	}
	if err := a.init(addr, opts); err != nil {
		return nil, err
	}
	return a, nil
}

func (a *connPool) init(addr string, opts []grpc.DialOption) error {
	for i := range a.v {
		conn, err := grpc.NewClient(addr, opts...)
		if err != nil {
			a.Close()
			return err
		}
		a.v[i] = conn
	}
	return nil
}

func (a *connPool) Get() *grpc.ClientConn {
	next := atomic.AddUint32(&a.index, 1) % uint32(len(a.v))
	return a.v[next]
}

func (a *connPool) Close() {
	// Keep the slice immutable: a concurrent caller may still hold the pool.
	for _, c := range a.v {
		if c != nil {
			if err := c.Close(); err != nil {
				log.Println("Close gRPC connection error:", err)
			}
		}
	}
}

func newRPCClient(opts ...grpc.DialOption) *rpcClient {
	return &rpcClient{
		options: append([]grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}, opts...),
		pools:   make(map[string]*connPool),
	}
}

func (c *rpcClient) getConnPool(addr string) (*connPool, error) {
	c.RLock()
	if c.isClosed {
		c.RUnlock()
		return nil, errors.New("cluster: rpc client is closed")
	}
	array, ok := c.pools[addr]
	c.RUnlock()
	if !ok {
		return c.createConnPool(addr)
	}
	return array, nil
}

func (c *rpcClient) createConnPool(addr string) (*connPool, error) {
	c.Lock()
	defer c.Unlock()

	if c.isClosed {
		return nil, errors.New("cluster: rpc client is closed")
	}
	array, ok := c.pools[addr]
	if !ok {
		var err error
		if c.secure {
			if _, err := peerHost(addr); err != nil {
				return nil, err
			}
		}
		array, err = newConnArray(defaultConnPoolSize, addr, c.options)
		if err != nil {
			return nil, err
		}
		c.pools[addr] = array
	}
	return array, nil
}

func (c *rpcClient) closePool() {
	c.Lock()
	defer c.Unlock()

	if !c.isClosed {
		c.isClosed = true
		for _, array := range c.pools {
			array.Close()
		}
	}
}
