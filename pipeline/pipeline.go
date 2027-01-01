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

// Package pipeline provides composable inbound/outbound message interceptors
// and context-aware around-style middlewares for Nano servers.
package pipeline

import (
	"context"
	"sync"

	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/session"
)

type (
	// Message aliases internal/message.Message so pipeline interceptors and
	// middlewares can inspect or transform messages without importing internal
	// packages.
	Message = message.Message

	// HandlerFunc handles a single Nano message inside an interceptor channel
	// or around-style middleware chain. Returning a non-nil error aborts
	// processing.
	HandlerFunc func(ctx context.Context, s *session.Session, msg *Message) error

	// Middleware wraps a HandlerFunc to run cross-cutting logic before and
	// after component handler execution (for example, latency metrics, tracing,
	// authentication, or error translation).
	Middleware func(next HandlerFunc) HandlerFunc

	// Pipeline groups the inbound and outbound interceptor channels attached to
	// a Nano node.
	Pipeline interface {
		Outbound() Channel
		Inbound() Channel
	}

	pipeline struct {
		outbound, inbound *pipelineChannel
	}

	// Channel manages an ordered chain of interceptor functions.
	Channel interface {
		PushFront(h HandlerFunc)
		PushBack(h HandlerFunc)
		Process(ctx context.Context, s *session.Session, msg *Message) error
	}

	pipelineChannel struct {
		mu       sync.RWMutex
		handlers []HandlerFunc
	}
)

// New creates and returns a new Pipeline with empty inbound and outbound
// channels.
func New() Pipeline {
	return &pipeline{
		outbound: &pipelineChannel{},
		inbound:  &pipelineChannel{},
	}
}

func (p *pipeline) Outbound() Channel { return p.outbound }
func (p *pipeline) Inbound() Channel  { return p.inbound }

// PushFront prepends h to the beginning of the interceptor chain.
func (p *pipelineChannel) PushFront(h HandlerFunc) {
	p.mu.Lock()
	defer p.mu.Unlock()
	handlers := make([]HandlerFunc, len(p.handlers)+1)
	handlers[0] = h
	copy(handlers[1:], p.handlers)
	p.handlers = handlers
}

// PushBack appends h to the end of the interceptor chain.
func (p *pipelineChannel) PushBack(h HandlerFunc) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.handlers = append(p.handlers, h)
}

// Process executes all registered interceptors in order, stopping at the first
// non-nil error.
func (p *pipelineChannel) Process(ctx context.Context, s *session.Session, msg *Message) error {
	p.mu.RLock()
	defer p.mu.RUnlock()
	for _, h := range p.handlers {
		if err := h(ctx, s, msg); err != nil {
			return err
		}
	}
	return nil
}
