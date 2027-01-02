package client

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/internal/message"
)

func TestWireCodecRejectsIncompleteRoutes(t *testing.T) {
	c := newWireCodec()
	c.setDict(map[string]uint16{"Game.Move": 301})
	raw, err := c.encode(&message.Message{Type: message.Request, ID: 1<<54 + 7, Route: "Game.Move"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.decode(raw)
	if err != nil || got.Route != "Game.Move" || got.ID != 1<<54+7 {
		t.Fatalf("compressed request: %v, %v", got, err)
	}
	if _, err := newWireCodec().decode(raw); err == nil {
		t.Fatal("dictionary leaked to another connection")
	}
	for _, bad := range [][]byte{nil, raw[:len(raw)-1], {byte(message.Request) << 1, 1}, {byte(message.Push) << 1, 3, 'a'}} {
		if _, err := c.decode(bad); err == nil {
			t.Errorf("accepted %x", bad)
		}
	}
}

func TestClientCleansUpFailedRequests(t *testing.T) {
	d := map[string]uint16{"move": 5}
	o := defaultOptions([]Option{WithCodec(codec.JSON()), WithCodec(nil), WithDict(d), WithDict(nil)})
	delete(d, "move")
	if o.dict["move"] != 5 {
		t.Fatal("client did not retain its own dictionary")
	}
	c := &Client{opts: o, wire: newWireCodec(), die: make(chan struct{}), transport: failedWriter{}, responses: make(map[uint64]chan []byte), pushChans: make(map[string]chan []byte)}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := c.Request(ctx, "move", []byte("body"), nil); !errors.Is(err, errWrite) || len(c.responses) != 0 {
		t.Fatalf("failed write leaked pending request: %v", err)
	}
	if err := c.Request(ctx, "move", make(chan int), nil); err == nil || errors.Is(err, errWrite) {
		t.Fatal("sent invalid payload")
	}
	if err := c.Notify("move", make(chan int)); err == nil || errors.Is(err, errWrite) {
		t.Fatal("sent invalid notification")
	}
	if _, err := c.WaitKick(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := c.WaitPush(ctx, "event"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	close(c.die)
	if err := c.Request(t.Context(), "move", nil, nil); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if err := c.SendRaw(nil); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if _, err := c.WaitPush(t.Context(), "event"); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
}

type failedWriter struct{ frameTransport }

var errWrite = errors.New("write failed")

func (failedWriter) writeFrame([]byte) error { return errWrite }

func TestHandshakeErrorContext(t *testing.T) {
	for _, tc := range []struct {
		result *HandshakeResult
		want   string
	}{
		{nil, "handshake rejected"}, {&HandshakeResult{Code: 501}, "code=501"}, {&HandshakeResult{Code: 500, Message: "expired"}, "expired"},
	} {
		if got := (&HandshakeRejectedError{Result: tc.result}).Error(); !strings.Contains(got, tc.want) {
			t.Errorf("%q missing from %q", tc.want, got)
		}
	}
}
