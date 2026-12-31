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
)

type (
	// Handler holds reflected metadata for a single message handler method.
	Handler struct {
		Receiver reflect.Value  // method receiver
		Method   reflect.Method // reflected method descriptor
		Type     reflect.Type   // payload argument type
		IsRawArg bool           // true when the payload argument is []byte
	}

	// Service represents a registered Component and its extracted message
	// handlers.
	Service struct {
		Name      string              // service name used in route prefixes
		Type      reflect.Type        // reflected receiver type
		Receiver  reflect.Value       // reflected receiver value
		Handlers  map[string]*Handler // registered handler methods by name
		SchedName string              // session key for a custom LocalScheduler
		Options   options             // registration options
	}
)

// NewService wraps comp into a Service and applies any provided options.
func NewService(comp Component, opts []Option) *Service {
	s := &Service{
		Type:     reflect.TypeOf(comp),
		Receiver: reflect.ValueOf(comp),
	}

	for _, opt := range opts {
		opt(&s.Options)
	}
	if s.Options.name != "" {
		s.Name = s.Options.name
	} else {
		s.Name = reflect.Indirect(s.Receiver).Type().Name()
	}
	s.SchedName = s.Options.schedName

	return s
}

func (s *Service) suitableHandlerMethods(typ reflect.Type) map[string]*Handler {
	methods := make(map[string]*Handler)
	for m := range typ.NumMethod() {
		method := typ.Method(m)
		mt := method.Type
		mn := method.Name
		if isHandlerMethod(method) {
			raw := mt.In(2) == typeOfBytes
			if s.Options.nameFunc != nil {
				mn = s.Options.nameFunc(mn)
			}
			methods[mn] = &Handler{Method: method, Type: mt.In(2), IsRawArg: raw}
		}
	}
	return methods
}

// ExtractHandler discovers and registers all exported methods on the service
// receiver that satisfy Nano's handler signature:
//   - exported method on an exported type
//   - first parameter is *session.Session
//   - second parameter is []byte or a pointer type
//   - single return value of type error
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
		// Check whether a pointer receiver would satisfy handler discovery.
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
