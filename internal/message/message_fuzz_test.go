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
	"bytes"
	"errors"
	"testing"
)

func TestMessageDecodeErrorPaths(t *testing.T) {
	if _, err := Decode([]byte{0x00}); !errors.Is(err, ErrInvalidMessage) {
		t.Fatalf("short message err = %v, want ErrInvalidMessage", err)
	}
	if _, err := Decode([]byte{0x08, 0x01, 0x02}); !errors.Is(err, ErrWrongMessageType) {
		t.Fatalf("invalid type err = %v, want ErrWrongMessageType", err)
	}
	// Unterminated varint for Request ID.
	if _, err := Decode([]byte{byte(Request) << 1, 0x80, 0x80}); !errors.Is(err, ErrWrongMessage) {
		t.Fatalf("unterminated varint err = %v, want ErrWrongMessage", err)
	}
	// Compressed route code not present in dictionary.
	flag := (byte(Notify) << 1) | msgRouteCompressMask
	if _, err := Decode([]byte{flag, 0xfe, 0xed}); !errors.Is(err, ErrRouteInfoNotFound) {
		t.Fatalf("unknown compressed route err = %v, want ErrRouteInfoNotFound", err)
	}
	// Route length exceeds remaining bytes.
	if _, err := Decode([]byte{byte(Notify) << 1, 0x20, 'a', 'b'}); !errors.Is(err, ErrWrongMessage) {
		t.Fatalf("truncated route err = %v, want ErrWrongMessage", err)
	}
}

func FuzzMessageDecode(f *testing.F) {
	for _, m := range []*Message{
		{Type: Request, ID: 1, Route: "Room.Join", Data: []byte(`{"id":1}`)},
		{Type: Request, ID: 16385, Route: "Shop.Buy", Data: []byte("abc")},
		{Type: Notify, Route: "Chat.Say", Data: []byte("hi")},
		{Type: Response, ID: 42, Data: []byte("ok")},
		{Type: Push, Route: "onEvent", Data: []byte("evt")},
	} {
		if raw, err := Encode(m); err == nil {
			f.Add(raw)
		}
	}
	f.Add([]byte{})
	f.Add([]byte{0x00})
	f.Add([]byte{0xff, 0xff, 0xff, 0xff})

	f.Fuzz(func(t *testing.T, raw []byte) {
		m, err := Decode(raw)
		if err != nil {
			return
		}
		if len(m.Route) > 255 {
			return
		}
		reencoded, encErr := Encode(m)
		if encErr != nil {
			t.Fatalf("re-encode failed for decoded message %+v: %v", m, encErr)
		}
		m2, decErr := Decode(reencoded)
		if decErr != nil {
			t.Fatalf("re-decode failed: %v", decErr)
		}
		if m2.Type != m.Type || m2.ID != m.ID || m2.Route != m.Route || !bytes.Equal(m2.Data, m.Data) {
			t.Fatalf("round-trip mismatch: got %+v, want %+v", m2, m)
		}
	})
}
