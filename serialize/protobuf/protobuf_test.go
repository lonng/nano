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

package protobuf

import (
	"errors"
	"testing"

	"github.com/nano-ecosystem/nano/benchmark/testdata"
	"google.golang.org/protobuf/proto"
)

func TestProtobufSerializerSerialize(t *testing.T) {
	m := &testdata.Ping{Content: "hello"}
	s := NewSerializer()

	b, err := s.Marshal(m)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	m1 := &testdata.Ping{}
	if err := s.Unmarshal(b, m1); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if !proto.Equal(m, m1) {
		t.Fatalf("got %v, want %v", m1, m)
	}

	if _, err := s.Marshal("not a proto"); !errors.Is(err, ErrWrongValueType) {
		t.Fatalf("expected ErrWrongValueType on Marshal, got %v", err)
	}
	if err := s.Unmarshal(b, "not a proto"); !errors.Is(err, ErrWrongValueType) {
		t.Fatalf("expected ErrWrongValueType on Unmarshal, got %v", err)
	}
}

func BenchmarkSerializerSerialize(b *testing.B) {
	m := &testdata.Ping{Content: "hello"}
	s := NewSerializer()

	b.ReportAllocs()
	for b.Loop() {
		if _, err := s.Marshal(m); err != nil {
			b.Fatalf("marshal failed: %v", err)
		}
	}
}

func BenchmarkSerializerDeserialize(b *testing.B) {
	m := &testdata.Ping{Content: "hello"}
	s := NewSerializer()

	d, err := s.Marshal(m)
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	for b.Loop() {
		m1 := &testdata.Ping{}
		if err := s.Unmarshal(d, m1); err != nil {
			b.Fatalf("unmarshal failed: %v", err)
		}
	}
}
