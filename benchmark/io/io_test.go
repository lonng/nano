//go:build benchmark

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

package io

import (
	"log"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/benchmark/testdata"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/serialize/protobuf"
	"github.com/nano-ecosystem/nano/session"
)

const (
	addr = "127.0.0.1:13250" // local server listen address
	conc = 1000              // number of concurrent clients
)

// TestHandler measures ping-pong throughput for the I/O benchmark.
type TestHandler struct {
	component.Base
	metrics int32
	group   *nano.Group
}

// AfterInit starts the periodic QPS reporting goroutine.
func (h *TestHandler) AfterInit() {
	ticker := time.NewTicker(time.Second)

	go func() {
		for range ticker.C {
			println("QPS", atomic.LoadInt32(&h.metrics))
			atomic.StoreInt32(&h.metrics, 0)
		}
	}()
}

// NewTestHandler creates a new TestHandler.
func NewTestHandler() *TestHandler {
	return &TestHandler{
		group: nano.NewGroup("handler"),
	}
}

// Ping echoes the payload back to the sender and increments the QPS counter.
func (h *TestHandler) Ping(s *session.Session, data *testdata.Ping) error {
	atomic.AddInt32(&h.metrics, 1)
	return s.Push("pong", &testdata.Pong{Content: data.Content})
}

func server() {
	components := &component.Components{}
	components.Register(NewTestHandler())

	nano.Listen(addr,
		nano.WithDebugMode(),
		nano.WithSerializer(protobuf.NewSerializer()),
		nano.WithComponents(components),
	)
}

func client() {
	c := NewConnector()

	chReady := make(chan struct{})
	c.OnConnected(func() {
		chReady <- struct{}{}
	})

	if err := c.Start(addr); err != nil {
		panic(err)
	}

	c.On("pong", func(_ any) {})

	<-chReady
	for {
		if err := c.Notify("TestHandler.Ping", &testdata.Ping{}); err != nil {
			log.Println("notify failed:", err)
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestIO(t *testing.T) {
	go server()

	time.Sleep(1 * time.Second)
	for range conc {
		go client()
	}

	log.SetFlags(log.LstdFlags | log.Llongfile)

	sg := make(chan os.Signal, 1)
	signal.Notify(sg, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM)

	<-sg

	t.Log("exit")
}
