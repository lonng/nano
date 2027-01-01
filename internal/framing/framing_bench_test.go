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

package framing

import (
	"testing"

	"github.com/nano-ecosystem/nano/internal/packet"
)

func BenchmarkEncode(b *testing.B) {
	payload := make([]byte, 256)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := Encode(packet.Data, payload); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDecodeSingle(b *testing.B) {
	frame, err := Encode(packet.Data, make([]byte, 256))
	if err != nil {
		b.Fatal(err)
	}
	dec := NewDecoder()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		pkts, dErr := dec.Decode(frame)
		if dErr != nil || len(pkts) != 1 {
			b.Fatalf("decode failed: len=%d err=%v", len(pkts), dErr)
		}
	}
}

func BenchmarkDecodeBatch16(b *testing.B) {
	single, err := Encode(packet.Data, make([]byte, 128))
	if err != nil {
		b.Fatal(err)
	}
	batch := make([]byte, 0, len(single)*16)
	for range 16 {
		batch = append(batch, single...)
	}
	dec := NewDecoder()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		pkts, dErr := dec.Decode(batch)
		if dErr != nil || len(pkts) != 16 {
			b.Fatalf("decode batch failed: len=%d err=%v", len(pkts), dErr)
		}
	}
}
