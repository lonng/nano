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

// Package codec defines Nano's pluggable payload serialization interfaces and
// ships built-in Protocol Buffers (default) and JSON implementations.
package codec

import (
	"encoding/json"
	"errors"

	"google.golang.org/protobuf/proto"
)

// ErrWrongValueType is returned by the Protobuf codec when a value does not
// implement proto.Message.
var ErrWrongValueType = errors.New("codec: value does not implement proto.Message")

// Marshaler encodes a Go value into wire bytes.
type Marshaler interface {
	Marshal(v any) ([]byte, error)
}

// Unmarshaler decodes wire bytes into a Go value.
type Unmarshaler interface {
	Unmarshal(data []byte, v any) error
}

// Codec combines Marshaler and Unmarshaler for handler payloads and responses.
type Codec interface {
	Marshaler
	Unmarshaler
}

type protobufCodec struct{}

// Protobuf returns Nano's default Protocol Buffers Codec.
func Protobuf() Codec {
	return protobufCodec{}
}

func (protobufCodec) Marshal(v any) ([]byte, error) {
	pb, ok := v.(proto.Message)
	if !ok {
		return nil, ErrWrongValueType
	}
	return proto.Marshal(pb)
}

func (protobufCodec) Unmarshal(data []byte, v any) error {
	pb, ok := v.(proto.Message)
	if !ok {
		return ErrWrongValueType
	}
	return proto.Unmarshal(data, pb)
}

type jsonCodec struct{}

// JSON returns a JSON Codec backed by encoding/json.
func JSON() Codec {
	return jsonCodec{}
}

func (jsonCodec) Marshal(v any) ([]byte, error) {
	return json.Marshal(v)
}

func (jsonCodec) Unmarshal(data []byte, v any) error {
	return json.Unmarshal(data, v)
}
