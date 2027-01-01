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
	"strings"
	"testing"

	"github.com/nano-ecosystem/nano/session"
)

type samplePayload struct {
	Text string
}

type SampleComp struct {
	Base
}

func (c *SampleComp) RawHandler(_ *session.Session, _ []byte) error {
	return nil
}

func (c *SampleComp) TypedHandler(_ *session.Session, _ *samplePayload) error {
	return nil
}

func (c *SampleComp) IgnoredHandler(_ *session.Session, _ samplePayload) error {
	return nil
}

type unexportedComp struct {
	Base
}

func (c *unexportedComp) Handle(_ *session.Session, _ []byte) error {
	return nil
}

type emptyComp struct {
	Base
}

func TestServiceExtractHandler(t *testing.T) {
	svc := NewService(&SampleComp{}, []Option{
		WithName("custom"),
		WithNameFunc(strings.ToLower),
		WithSchedulerName("room_sched"),
	})

	if svc.Name != "custom" {
		t.Fatalf("expected service name custom, got %q", svc.Name)
	}
	if svc.SchedName != "room_sched" {
		t.Fatalf("expected scheduler name room_sched, got %q", svc.SchedName)
	}

	if err := svc.ExtractHandler(); err != nil {
		t.Fatalf("ExtractHandler failed: %v", err)
	}

	if len(svc.Handlers) != 2 {
		t.Fatalf("expected 2 handlers, got %d", len(svc.Handlers))
	}

	rawHandler, ok := svc.Handlers["rawhandler"]
	if !ok || !rawHandler.IsRawArg {
		t.Fatalf("expected rawhandler with IsRawArg=true, got %+v", rawHandler)
	}

	typedHandler, ok := svc.Handlers["typedhandler"]
	if !ok || typedHandler.IsRawArg {
		t.Fatalf("expected typedhandler with IsRawArg=false, got %+v", typedHandler)
	}
}

func TestServiceExtractHandlerErrors(t *testing.T) {
	if err := NewService(&unexportedComp{}, nil).ExtractHandler(); err == nil {
		t.Fatal("expected error for unexported component type")
	}

	if err := NewService(&emptyComp{}, nil).ExtractHandler(); err == nil {
		t.Fatal("expected error for component without handlers")
	}
}
