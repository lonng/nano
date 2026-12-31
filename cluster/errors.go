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

package cluster

import (
	"errors"
	"fmt"
)

// Standard handshake response status codes returned to clients.
const (
	HandshakeCodeOK        = 200
	HandshakeCodeError     = 500
	HandshakeCodeOldClient = 501
)

// HandshakeError represents a handshake rejection with an explicit protocol
// status code (for example, HandshakeCodeOldClient = 501) sent back to the
// client before disconnecting.
type HandshakeError struct {
	Code    int
	Message string
}

// Error implements the error interface.
func (e *HandshakeError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("cluster: handshake rejected (code=%d): %s", e.Code, e.Message)
	}
	return fmt.Sprintf("cluster: handshake rejected (code=%d)", e.Code)
}

// Sentinel errors returned during cluster session and registration handling.
var (
	// ErrSessionOnNotify is returned when Response is called for a Notify message.
	ErrSessionOnNotify = errors.New("cluster: cannot respond to a notify message")
	// ErrCloseClosedSession is returned when closing an already closed session agent.
	ErrCloseClosedSession = errors.New("cluster: session is already closed")
	// ErrInvalidRegisterReq is returned when a cluster register or unregister request is incomplete.
	ErrInvalidRegisterReq = errors.New("cluster: invalid register request")
)
