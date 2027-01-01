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
	"context"
	"reflect"
	"unicode"
	"unicode/utf8"

	"github.com/nano-ecosystem/nano/session"
)

var (
	typeOfContext = reflect.TypeOf((*context.Context)(nil)).Elem()
	typeOfError   = reflect.TypeOf((*error)(nil)).Elem()
	typeOfBytes   = reflect.TypeOf(([]byte)(nil))
	typeOfSession = reflect.TypeOf((*session.Session)(nil))
)

func isExported(name string) bool {
	w, _ := utf8.DecodeRuneInString(name)
	return unicode.IsUpper(w)
}

func isValidPayloadType(t reflect.Type) bool {
	return t.Kind() == reflect.Pointer || t == typeOfBytes
}

func isValidResponseType(t reflect.Type) bool {
	return t.Kind() == reflect.Pointer || t == typeOfBytes
}

// inspectHandlerMethod checks whether method satisfies Nano's canonical
// context-aware handler signatures:
//
//	// Request handler (returned response is sent automatically using ctx's immutable MID):
//	func (receiver) Method(ctx context.Context, s *session.Session, req *T | []byte) (*Resp | []byte, error)
//
//	// Notify or explicit-response handler (call s.Respond(ctx, resp) when replying):
//	func (receiver) Method(ctx context.Context, s *session.Session, req *T | []byte) error
func inspectHandlerMethod(method reflect.Method) (ok bool, hasResponse bool, payloadType reflect.Type) {
	mt := method.Type
	if method.PkgPath != "" {
		return false, false, nil
	}
	if mt.NumIn() != 4 {
		return false, false, nil
	}
	if mt.In(1) != typeOfContext || mt.In(2) != typeOfSession || !isValidPayloadType(mt.In(3)) {
		return false, false, nil
	}

	switch mt.NumOut() {
	case 1:
		if mt.Out(0) != typeOfError {
			return false, false, nil
		}
		return true, false, mt.In(3)
	case 2:
		if !isValidResponseType(mt.Out(0)) || mt.Out(1) != typeOfError {
			return false, false, nil
		}
		return true, true, mt.In(3)
	default:
		return false, false, nil
	}
}
