package io

import (
	"bytes"
	"io"
	"net"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/benchmark/testdata"
	"github.com/nano-ecosystem/nano/internal/framing"
	"github.com/nano-ecosystem/nano/internal/message"
	"github.com/nano-ecosystem/nano/internal/packet"
	"google.golang.org/protobuf/proto"
)

func peerPacket(t *testing.T, c net.Conn, want packet.Type) []byte {
	t.Helper()
	var h [4]byte
	if _, err := io.ReadFull(c, h[:]); err != nil {
		t.Fatal(err)
	}
	n := int(h[1])<<16 | int(h[2])<<8 | int(h[3])
	if packet.Type(h[0]) != want || n > framing.MaxPacketSize {
		t.Fatalf("header %x", h)
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(c, b); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestConnectorLoopback(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	conn := NewConnector()
	defer conn.Close()
	ready := make(chan struct{})
	conn.OnConnected(func() { close(ready) })
	if err := conn.Start(l.Addr().String()); err != nil {
		t.Fatal(err)
	}
	peer, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = peer.Close() }()
	if err := peer.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	write := func(payload []byte) {
		t.Helper()
		if _, err := peer.Write(payload); err != nil {
			t.Fatal(err)
		}
	}
	if len(peerPacket(t, peer, packet.Handshake)) != 0 {
		t.Fatal("non-empty handshake")
	}
	write(hsd)
	if len(peerPacket(t, peer, packet.HandshakeAck)) != 0 {
		t.Fatal("non-empty ack")
	}
	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		t.Fatal("handshake timeout")
	}
	replies := make(chan string, 5)
	receive := func(kind string) Callback {
		return func(v any) {
			var pong testdata.Pong
			if err := proto.Unmarshal(v.([]byte), &pong); err != nil {
				t.Errorf("Pong: %v", err)
			}
			replies <- kind + ":" + pong.GetContent()
		}
	}
	conn.On("pong", receive("push"))
	invalid := &testdata.Ping{Content: "\xff"}
	if conn.Request("ping", invalid, receive("bad")) == nil || conn.Notify("ping", invalid) == nil {
		t.Fatal("invalid UTF-8 accepted")
	}
	var ids []uint64
	for _, label := range []string{"one", "two", "notify"} {
		req := &testdata.Ping{Content: label}
		typ := message.Request
		if label == "notify" {
			typ = message.Notify
			err = conn.Notify("ping", req)
		} else {
			err = conn.Request("ping", req, receive(label))
		}
		if err != nil {
			t.Fatal(err)
		}
		m, err := message.Decode(peerPacket(t, peer, packet.Data))
		if err != nil || m.Route != "ping" || m.Type != typ {
			t.Fatalf("message %v: %v", m, err)
		}
		var ping testdata.Ping
		if err := proto.Unmarshal(m.Data, &ping); err != nil || ping.GetContent() != label {
			t.Fatalf("%s: %v", label, err)
		}
		if typ == message.Request {
			ids = append(ids, m.ID)
		} else if m.ID != 0 {
			t.Fatal("notify carried a request ID")
		}
	}
	if ids[0] == ids[1] || ids[0] == 0 || ids[1] == 0 {
		t.Fatalf("bad MIDs %v", ids)
	}
	send := func(typ message.Type, id uint64, route, value string) {
		t.Helper()
		payload, err := proto.Marshal(&testdata.Pong{Content: value})
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(payload, []byte{0x12}) {
			t.Fatal("unexpected Pong field")
		}
		wire, err := message.Encode(&message.Message{Type: typ, ID: id, Route: route, Data: payload})
		if err != nil {
			t.Fatal(err)
		}
		frame, err := framing.Encode(packet.Data, wire)
		if err != nil {
			t.Fatal(err)
		}
		write(frame)
	}
	write([]byte{byte(packet.Data), 0, 0, 1, 0xff})
	send(message.Response, ids[1], "", "second")
	send(message.Response, ids[1], "", "duplicate")
	send(message.Push, 0, "unknown", "ignored")
	send(message.Push, 0, "pong", "broadcast")
	send(message.Response, ids[0], "", "first")
	for _, want := range []string{"two:second", "push:broadcast", "one:first"} {
		select {
		case got := <-replies:
			if got != want {
				t.Fatalf("got %s, want %s", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("response timeout")
		}
	}
	write([]byte{0xff, 0, 0, 0})
	select {
	case <-conn.die:
	case <-time.After(2 * time.Second):
		t.Fatal("malformed frame did not close connection")
	}
	for _, id := range ids {
		if _, ok := conn.responseHandler(id); ok {
			t.Fatalf("stale callback %d", id)
		}
	}
	conn.Close()
}

func TestConnectorDialFailureAndKick(t *testing.T) {
	c := NewConnector()
	if err := c.Start("missing-port"); err == nil {
		t.Fatal("missing port accepted")
	}
	c.processPacket(&packet.Packet{Type: packet.Kick})
	select {
	case <-c.die:
	default:
		t.Fatal("kick did not stop connector")
	}
	c.Close()
}
