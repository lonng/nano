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

package message

import (
	"errors"
	"reflect"
	"testing"
)

func TestEncodeAndDecode(t *testing.T) {
	dict := map[string]uint16{
		"test.test.test":  100,
		"test.test.test1": 101,
		"test.test.test2": 102,
		"test.test.test3": 103,
	}
	SetDictionary(dict)

	cases := []*Message{
		{Type: Request, ID: 100, Route: "test.test.test", Data: []byte("hello world"), compressed: true},
		{Type: Request, ID: 100, Route: "test.test.test4", Data: []byte("hello world")},
		{Type: Response, ID: 100, Data: []byte("hello world")},
		{Type: Response, ID: 100000, Data: []byte("hello world")},
		{Type: Notify, Route: "test.test.test", Data: []byte("hello world"), compressed: true},
		{Type: Notify, Route: "test.test.test20", Data: []byte("hello world")},
		{Type: Push, Route: "test.test.test9", Data: []byte("hello world")},
		{Type: Push, Route: "test.test.test3", Data: []byte("hello world"), compressed: true},
	}

	for _, want := range cases {
		encoded, err := want.Encode()
		if err != nil {
			t.Fatalf("Encode(%+v) failed: %v", want, err)
		}
		got, err := Decode(encoded)
		if err != nil {
			t.Fatalf("Decode(%+v) failed: %v", want, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("Decode mismatch:\n got: %+v\nwant: %+v", got, want)
		}
	}
}

func TestDecodeMalformedMessages(t *testing.T) {
	// Truncated compressed route (only 1 byte instead of 2).
	if _, err := Decode([]byte{(byte(Notify) << 1) | msgRouteCompressMask, 0x00}); !errors.Is(err, ErrWrongMessage) {
		t.Fatalf("expected ErrWrongMessage for truncated compressed route, got %v", err)
	}

	// Unterminated varint message ID.
	if _, err := Decode([]byte{byte(Request) << 1, 0x80, 0x80}); !errors.Is(err, ErrWrongMessage) {
		t.Fatalf("expected ErrWrongMessage for unterminated varint, got %v", err)
	}

	// Payload too short.
	if _, err := Decode([]byte{0x00}); !errors.Is(err, ErrInvalidMessage) {
		t.Fatalf("expected ErrInvalidMessage for short slice, got %v", err)
	}
}
