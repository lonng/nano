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
	"net"
	"net/netip"
	"strings"
	"testing"
)

func TestWebSocketRemoteAddr(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("2001:db8:1::/48")}
	peer := &net.TCPAddr{IP: net.ParseIP("192.0.2.10"), Port: 443}
	for _, tc := range []struct {
		name   string
		values []string
		want   string
	}{
		{"missing", nil, peer.String()},
		{"all trusted", []string{"192.0.2.2, 2001:db8:1::1"}, peer.String()},
		{"bad hop", []string{"198.51.100.7, unknown, 192.0.2.2"}, peer.String()},
		{"scoped", []string{"fe80::1%eth0"}, peer.String()},
		{"empty hop", []string{"198.51.100.7,"}, peer.String()},
		{"oversize", []string{"198.51.100.7" + strings.Repeat(",192.0.2.2", 32)}, peer.String()},
		{"spoofed prefix", []string{"198.51.100.7, 203.0.113.1"}, "203.0.113.1:0"},
		{"multiple lines", []string{"198.51.100.7, 2001:db8::2", " 192.0.2.2, 2001:db8:1::1 "}, "[2001:db8::2]:0"},
		{"mapped", []string{"::ffff:198.51.100.7, ::ffff:192.0.2.2"}, "198.51.100.7:0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := webSocketRemoteAddr(peer, tc.values, trusted)
			if got.String() != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
	xff := []string{"198.51.100.7"}
	if webSocketRemoteAddr(peer, xff, nil) != peer {
		t.Fatal("default trusted forwarding headers")
	}
	for _, other := range []net.Addr{&net.TCPAddr{IP: net.ParseIP("203.0.113.5")}, &net.UnixAddr{Name: "ws"}} {
		if webSocketRemoteAddr(other, xff, trusted) != other {
			t.Fatal("trusted an unknown peer")
		}
	}
}

func BenchmarkWebSocketRemoteAddr(b *testing.B) {
	peer := &net.TCPAddr{IP: net.ParseIP("192.0.2.10"), Port: 443}
	xff := []string{"198.51.100.7,192.0.2.11"}
	trusted := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	b.Run("default", func(b *testing.B) {
		for b.Loop() {
			webSocketRemoteAddr(peer, xff, nil)
		}
	})
	b.Run("trusted", func(b *testing.B) {
		for b.Loop() {
			webSocketRemoteAddr(peer, xff, trusted)
		}
	})
}
