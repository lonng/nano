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
	"sync"
	"testing"
)

var benchDictOnce sync.Once

func BenchmarkMessageEncode(b *testing.B) {
	msg := &Message{
		Type:  Request,
		ID:    123456,
		Route: "Room.BroadcastMessage",
		Data:  make([]byte, 128),
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := Encode(msg); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMessageDecode(b *testing.B) {
	raw, err := Encode(&Message{
		Type:  Request,
		ID:    123456,
		Route: "Room.BroadcastMessage",
		Data:  make([]byte, 128),
	})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, dErr := Decode(raw); dErr != nil {
			b.Fatal(dErr)
		}
	}
}

func BenchmarkMessageEncodeDecodeCompressed(b *testing.B) {
	benchDictOnce.Do(func() {
		SetDictionary(map[string]uint16{"bench.Route": 1001})
	})
	msg := &Message{
		Type:  Request,
		ID:    42,
		Route: "bench.Route",
		Data:  make([]byte, 128),
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		raw, err := Encode(msg)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := Decode(raw); err != nil {
			b.Fatal(err)
		}
	}
}
