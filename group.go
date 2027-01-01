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

package nano

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/internal/log"
	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/session"
)

const (
	groupStatusWorking int32 = 0
	groupStatusClosed  int32 = 1
)

// SessionFilter selects target sessions for a Multicast call.
// A session receives the message when the filter returns true.
type SessionFilter func(*session.Session) bool

// Group manages a named collection of sessions for broadcasting and
// multicasting messages. All methods on Group are safe for concurrent use.
type Group struct {
	mu       sync.RWMutex
	status   int32
	name     string
	sessions map[int64]*session.Session
}

// NewGroup creates and returns a new Group with the given name.
func NewGroup(name string) *Group {
	return &Group{
		status:   groupStatusWorking,
		name:     name,
		sessions: make(map[int64]*session.Session),
	}
}

// FindMember returns the first session in the group that satisfies filter.
// It returns ErrMemberNotFound if no session matches.
func (g *Group) FindMember(filter SessionFilter) (*session.Session, error) {
	g.mu.RLock()
	defer g.mu.RUnlock()

	for _, s := range g.sessions {
		if filter(s) {
			return s, nil
		}
	}

	return nil, ErrMemberNotFound
}

// Member returns the session bound to uid, or ErrMemberNotFound if no such
// session exists in the group.
func (g *Group) Member(uid int64) (*session.Session, error) {
	g.mu.RLock()
	defer g.mu.RUnlock()

	for _, s := range g.sessions {
		if s.UID() == uid {
			return s, nil
		}
	}

	return nil, ErrMemberNotFound
}

// Members returns the bound UIDs of all sessions currently in the group.
func (g *Group) Members() []int64 {
	g.mu.RLock()
	defer g.mu.RUnlock()

	members := make([]int64, 0, len(g.sessions))
	for _, s := range g.sessions {
		members = append(members, s.UID())
	}

	return members
}

var groupTargetPool = sync.Pool{
	New: func() any {
		s := make([]*session.Session, 0, 64)
		return &s
	},
}

// pushToSessions delivers pre-serialized data on route to targets, coalescing
// sessions backed by a session.BatchPusher that share the same edge key into a
// single batch RPC per edge.
func pushToSessions(targets []*session.Session, route string, data []byte) []error {
	type batchBucket struct {
		pusher session.BatchPusher
		sids   []int64
	}

	var (
		errs    []error
		buckets map[string]*batchBucket
		boxed   any = data // box once outside the per-session loop
	)

	for _, s := range targets {
		if bp, ok := s.NetworkEntity().(session.BatchPusher); ok {
			key := bp.BatchKey()
			if key != "" {
				if buckets == nil {
					buckets = make(map[string]*batchBucket)
				}
				b, exists := buckets[key]
				if !exists {
					b = &batchBucket{pusher: bp}
					buckets[key] = b
				}
				b.sids = append(b.sids, s.ID())
				continue
			}
		}

		if pushErr := s.Push(route, boxed); pushErr != nil {
			log.Println(fmt.Sprintf("Session push failed, ID=%d, UID=%d, Error=%s", s.ID(), s.UID(), pushErr.Error()))
			errs = append(errs, pushErr)
		}
	}

	for key, b := range buckets {
		if err := b.pusher.BatchPush(b.sids, route, data); err != nil {
			log.Println(fmt.Sprintf("Batch push failed, Edge=%s, Count=%d, Error=%s", key, len(b.sids), err.Error()))
			errs = append(errs, err)
		}
	}

	return errs
}

// Multicast serializes v once and pushes it on route to every session in the
// group for which filter returns true.
func (g *Group) Multicast(route string, v any, filter SessionFilter) error {
	if g.isClosed() {
		return ErrGroupClosed
	}

	data, err := message.Serialize(v)
	if err != nil {
		return err
	}

	if env.Debug {
		log.Println(fmt.Sprintf("Multicast %s, Data=%+v", route, v))
	}

	tp := groupTargetPool.Get().(*[]*session.Session)
	targets := (*tp)[:0]

	g.mu.RLock()
	for _, s := range g.sessions {
		if filter(s) {
			targets = append(targets, s)
		}
	}
	g.mu.RUnlock()

	_ = pushToSessions(targets, route, data)
	clear(targets)
	*tp = targets[:0]
	groupTargetPool.Put(tp)
	return nil
}

// Broadcast serializes v once and pushes it on route to every session in the
// group. Any push errors are logged and returned joined together.
func (g *Group) Broadcast(route string, v any) error {
	if g.isClosed() {
		return ErrGroupClosed
	}

	data, err := message.Serialize(v)
	if err != nil {
		return err
	}

	if env.Debug {
		log.Println(fmt.Sprintf("Broadcast %s, Data=%+v", route, v))
	}

	tp := groupTargetPool.Get().(*[]*session.Session)
	targets := (*tp)[:0]

	g.mu.RLock()
	for _, s := range g.sessions {
		targets = append(targets, s)
	}
	g.mu.RUnlock()

	errs := pushToSessions(targets, route, data)
	clear(targets)
	*tp = targets[:0]
	groupTargetPool.Put(tp)
	if len(errs) == 0 {
		return nil
	}
	return errors.Join(errs...)
}

// Contains reports whether a session bound to uid belongs to the group.
func (g *Group) Contains(uid int64) bool {
	_, err := g.Member(uid)
	return err == nil
}

// Add inserts s into the group. It returns ErrClosedGroup if the group has been
// closed, or ErrSessionDuplication if s is already present.
func (g *Group) Add(s *session.Session) error {
	if g.isClosed() {
		return ErrGroupClosed
	}

	if env.Debug {
		log.Println(fmt.Sprintf("Add session to group %s, ID=%d, UID=%d", g.name, s.ID(), s.UID()))
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	if g.isClosed() {
		return ErrGroupClosed
	}

	id := s.ID()
	if _, ok := g.sessions[id]; ok {
		return ErrSessionDuplication
	}

	g.sessions[id] = s
	return nil
}

// Leave removes s from the group.
func (g *Group) Leave(s *session.Session) error {
	if g.isClosed() {
		return ErrGroupClosed
	}

	if env.Debug {
		log.Println(fmt.Sprintf("Remove session from group %s, UID=%d", g.name, s.UID()))
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	delete(g.sessions, s.ID())
	return nil
}

// LeaveAll removes all sessions from the group without closing it.
func (g *Group) LeaveAll() error {
	if g.isClosed() {
		return ErrGroupClosed
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	g.sessions = make(map[int64]*session.Session)
	return nil
}

// Count returns the number of sessions currently in the group.
func (g *Group) Count() int {
	g.mu.RLock()
	defer g.mu.RUnlock()

	return len(g.sessions)
}

func (g *Group) isClosed() bool {
	return atomic.LoadInt32(&g.status) == groupStatusClosed
}

// Close marks the group as closed and releases all session references.
// Calling Close more than once returns ErrGroupClosed.
func (g *Group) Close() error {
	if !atomic.CompareAndSwapInt32(&g.status, groupStatusWorking, groupStatusClosed) {
		return ErrGroupClosed
	}

	g.mu.Lock()
	g.sessions = make(map[int64]*session.Session)
	g.mu.Unlock()

	return nil
}
