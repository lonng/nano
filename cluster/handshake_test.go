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
	"encoding/json"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/internal/framing"
	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/internal/packet"
	"github.com/nano-ecosystem/nano/session"
)

func exchangeHandshake(t *testing.T, h *Handler, payload []byte) (map[string]any, func()) {
	t.Helper()
	clientConn, serverConn := net.Pipe()
	done := make(chan struct{})
	go func() {
		h.handle(serverConn)
		close(done)
	}()

	pkt, err := framing.Encode(packet.Handshake, payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := clientConn.Write(pkt); err != nil {
		t.Fatalf("write handshake failed: %v", err)
	}

	_ = clientConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 2048)
	n, err := clientConn.Read(buf)
	if err != nil {
		t.Fatalf("read handshake response failed: %v", err)
	}
	pkts, err := framing.NewDecoder().Decode(buf[:n])
	if err != nil || len(pkts) != 1 || pkts[0].Type != packet.Handshake {
		t.Fatalf("unexpected handshake response packets: %+v err=%v", pkts, err)
	}

	var resp map[string]any
	if err := json.Unmarshal(pkts[0].Data, &resp); err != nil {
		t.Fatalf("unmarshal handshake response failed: %v", err)
	}

	cleanup := func() {
		_ = clientConn.Close()
		<-done
	}
	return resp, cleanup
}

func TestHandshakeHandlerCustomUserAndDictVersion(t *testing.T) {
	prevHandler := env.HandshakeHandler
	t.Cleanup(func() {
		env.HandshakeHandler = prevHandler
		message.SetDictionary(map[string]uint16{})
		cache()
	})

	message.SetDictionary(map[string]uint16{
		"room.join":    1,
		"room.message": 2,
	})
	cache()

	env.HandshakeHandler = func(_ *session.Session, _ []byte) (any, error) {
		return map[string]any{"region": "ap-east-1"}, nil
	}

	node := &Node{sessions: make(map[int64]*session.Session)}
	h := NewHandler(node, nil)

	// First handshake without dictVersion returns full dict + dictVersion + user payload.
	resp, cleanup := exchangeHandshake(t, h, []byte(`{"sys":{}}`))
	cleanup()

	if resp["code"] != float64(HandshakeCodeOK) {
		t.Fatalf("code = %v, want %d", resp["code"], HandshakeCodeOK)
	}
	userMap, ok := resp["user"].(map[string]any)
	if !ok || userMap["region"] != "ap-east-1" {
		t.Fatalf("unexpected user payload: %+v", resp["user"])
	}
	sysMap := resp["sys"].(map[string]any)
	ver, _ := sysMap["dictVersion"].(string)
	if ver == "" {
		t.Fatal("expected non-empty dictVersion")
	}
	if _, hasDict := sysMap["dict"]; !hasDict {
		t.Fatal("expected full dict when client sends no dictVersion")
	}

	// Second handshake presenting the matching dictVersion omits the dict table.
	reqPayload, _ := json.Marshal(map[string]any{
		"sys": map[string]any{"dictVersion": ver},
	})
	resp2, cleanup2 := exchangeHandshake(t, h, reqPayload)
	cleanup2()

	sysMap2 := resp2["sys"].(map[string]any)
	if _, hasDict := sysMap2["dict"]; hasDict {
		t.Fatalf("expected dict to be omitted when dictVersion matches, got %+v", sysMap2["dict"])
	}
	if sysMap2["dictVersion"] != ver {
		t.Fatalf("dictVersion = %v, want %q", sysMap2["dictVersion"], ver)
	}
}

func TestHandshakeRejectionReturnsStatusCode(t *testing.T) {
	prevValidator := env.HandshakeValidator
	prevHandler := env.HandshakeHandler
	t.Cleanup(func() {
		env.HandshakeValidator = prevValidator
		env.HandshakeHandler = prevHandler
		cache()
	})
	cache()

	node := &Node{sessions: make(map[int64]*session.Session)}
	h := NewHandler(node, nil)

	// Custom HandshakeError with code 501 (old client).
	env.HandshakeHandler = func(_ *session.Session, _ []byte) (any, error) {
		return nil, &HandshakeError{Code: HandshakeCodeOldClient, Message: "please update"}
	}
	resp, cleanup := exchangeHandshake(t, h, []byte(`{"sys":{"version":"0.1.0"}}`))
	cleanup()
	if resp["code"] != float64(HandshakeCodeOldClient) {
		t.Fatalf("code = %v, want %d", resp["code"], HandshakeCodeOldClient)
	}
	if resp["message"] != "please update" {
		t.Fatalf("message = %v, want 'please update'", resp["message"])
	}

	// Generic validator error returns code 500.
	env.HandshakeHandler = nil
	env.HandshakeValidator = func(_ *session.Session, _ []byte) error {
		return errors.New("invalid token")
	}
	resp2, cleanup2 := exchangeHandshake(t, h, []byte(`{"sys":{}}`))
	cleanup2()
	if resp2["code"] != float64(HandshakeCodeError) {
		t.Fatalf("code = %v, want %d", resp2["code"], HandshakeCodeError)
	}
}
