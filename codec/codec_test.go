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

package codec_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/codec"
)

func TestJSONCodec(t *testing.T) {
	type payload struct {
		A int    `json:"a"`
		B string `json:"b"`
	}

	c := codec.JSON()
	in := payload{A: 42, B: "hello"}
	raw, err := c.Marshal(&in)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var out payload
	if err := c.Unmarshal(raw, &out); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("got %+v, want %+v", out, in)
	}
}

func TestProtobufCodec(t *testing.T) {
	c := codec.Protobuf()
	in := &clusterpb.MemberInfo{
		Label:       "room-1",
		ServiceAddr: "127.0.0.1:4001",
		Services:    []string{"Room", "Chat"},
	}

	raw, err := c.Marshal(in)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var out clusterpb.MemberInfo
	if err := c.Unmarshal(raw, &out); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if out.Label != in.Label || out.ServiceAddr != in.ServiceAddr || !reflect.DeepEqual(out.Services, in.Services) {
		t.Fatalf("got %+v, want %+v", &out, in)
	}

	if _, err := c.Marshal("not a proto"); !errors.Is(err, codec.ErrWrongValueType) {
		t.Fatalf("expected ErrWrongValueType on Marshal, got %v", err)
	}
	if err := c.Unmarshal(raw, &struct{}{}); !errors.Is(err, codec.ErrWrongValueType) {
		t.Fatalf("expected ErrWrongValueType on Unmarshal, got %v", err)
	}
}
