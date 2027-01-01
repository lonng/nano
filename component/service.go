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

package component

import (
	"errors"
	"reflect"
	"strconv"

	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
)

type (
	// Handler holds reflected metadata for a single message handler method.
	Handler struct {
		Receiver    reflect.Value  // method receiver
		Method      reflect.Method // reflected method descriptor
		Type        reflect.Type   // payload argument type
		IsRawArg    bool           // true when the payload argument is []byte
		HasResponse bool           // true when the method returns (*Resp | []byte, error)
	}

	// Service represents a registered Component and its extracted message
	// handlers together with its configured concurrency scheduling domain.
	Service struct {
		Name       string              // service name used in route prefixes
		Type       reflect.Type        // reflected receiver type
		Receiver   reflect.Value       // reflected receiver value
		Component  Component           // original registered component instance
		Handlers   map[string]*Handler // registered handler methods by name
		SchedMode  SchedulerMode       // active concurrency scheduling tier
		Options    options             // registration options
		lane       *scheduler.Lane
		keyedQueue *scheduler.KeyedQueue[string]
	}
)

// NewService wraps comp into a Service and applies any provided options.
func NewService(comp Component, opts []Option) *Service {
	s := &Service{
		Type:      reflect.TypeOf(comp),
		Receiver:  reflect.ValueOf(comp),
		Component: comp,
	}

	for _, opt := range opts {
		opt(&s.Options)
	}
	if s.Options.name != "" {
		s.Name = s.Options.name
	} else {
		s.Name = reflect.Indirect(s.Receiver).Type().Name()
	}
	s.SchedMode = s.Options.schedMode

	switch s.SchedMode {
	case SchedulerDedicated:
		s.lane = scheduler.NewLane()
	case SchedulerKeyed:
		s.keyedQueue = scheduler.NewKeyedQueue[string]()
	}

	return s
}

// Lane returns the managed scheduler.Lane when the service was registered with
// WithDedicatedScheduler, or nil otherwise.
func (s *Service) Lane() *scheduler.Lane {
	return s.lane
}

// KeyedQueue returns the managed scheduler.KeyedQueue when the service was
// registered with WithKeyedScheduler, WithSessionScheduler, or
// WithUIDScheduler, or nil otherwise.
func (s *Service) KeyedQueue() *scheduler.KeyedQueue[string] {
	return s.keyedQueue
}

// ResolveScheduler returns the scheduler.Scheduler that should execute tasks
// for sess on this service.
func (s *Service) ResolveScheduler(sess *session.Session) scheduler.Scheduler {
	switch s.SchedMode {
	case SchedulerDedicated:
		if s.lane != nil {
			return s.lane
		}
		return scheduler.Global()

	case SchedulerKeyed:
		if s.keyedQueue == nil {
			return scheduler.Global()
		}
		var key string
		if s.Options.keyFn != nil && sess != nil {
			key = s.Options.keyFn(sess)
		}
		if key == "" {
			if sess != nil {
				key = "sid:" + strconv.FormatInt(sess.ID(), 10)
			} else {
				key = "default"
			}
		}
		return s.keyedQueue.Lane(key)

	case SchedulerConcurrent:
		return scheduler.Concurrent()

	case SchedulerResolver:
		if s.Options.schedResolver != nil {
			if custom := s.Options.schedResolver(sess); custom != nil {
				return custom
			}
		}
		return scheduler.Global()

	default:
		return scheduler.Global()
	}
}

// CloseScheduler drains and closes any scheduler owned by this Service
// (dedicated Lane or managed KeyedQueue). Calling CloseScheduler more than once
// is safe.
func (s *Service) CloseScheduler() {
	if s.lane != nil {
		s.lane.Close()
	}
	if s.keyedQueue != nil {
		s.keyedQueue.Close()
	}
}

func (s *Service) suitableHandlerMethods(typ reflect.Type) map[string]*Handler {
	methods := make(map[string]*Handler)
	for m := range typ.NumMethod() {
		method := typ.Method(m)
		mn := method.Name
		if ok, hasResp, payloadType := inspectHandlerMethod(method); ok {
			raw := payloadType == typeOfBytes
			if s.Options.nameFunc != nil {
				mn = s.Options.nameFunc(mn)
			}
			methods[mn] = &Handler{
				Method:      method,
				Type:        payloadType,
				IsRawArg:    raw,
				HasResponse: hasResp,
			}
		}
	}
	return methods
}

// ExtractHandler discovers and registers all exported methods on the service
// receiver that satisfy Nano's canonical context-aware handler signatures:
//   - func (c *T) Method(ctx context.Context, s *session.Session, req *Req | []byte) (*Resp | []byte, error)
//   - func (c *T) Method(ctx context.Context, s *session.Session, req *Req | []byte) error
func (s *Service) ExtractHandler() error {
	typeName := reflect.Indirect(s.Receiver).Type().Name()
	if typeName == "" {
		return errors.New("component: no service name for type " + s.Type.String())
	}
	if !isExported(typeName) {
		return errors.New("component: type " + typeName + " is not exported")
	}

	s.Handlers = s.suitableHandlerMethods(s.Type)

	if len(s.Handlers) == 0 {
		method := s.suitableHandlerMethods(reflect.PointerTo(s.Type))
		if len(method) != 0 {
			return errors.New("component: type " + s.Name + " has no exported handler methods (hint: pass a pointer to a value of that type)")
		}
		return errors.New("component: type " + s.Name + " has no exported handler methods")
	}

	for _, h := range s.Handlers {
		h.Receiver = s.Receiver
	}

	return nil
}
