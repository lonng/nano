package nano

import (
	"net/netip"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/session"
)

type sampleComponent struct{ component.Base }

func TestNormalizedOptions(t *testing.T) {
	var opt cluster.Options
	WithSeed()(&opt)
	WithSeedAddr("127.0.0.1:24560", 2*time.Second)(&opt)
	WithClientAddr("127.0.0.1:24590")(&opt)
	WithWebSocket()(&opt)
	WithHybridTransport()(&opt)
	WithTLS("cert.pem", "key.pem")(&opt)
	WithCodec(codec.JSON())(&opt)
	WithComponent(&sampleComponent{}, component.WithName("sample"))(&opt)
	WithRemoteServiceRoute(func(_ string, _ *session.Session, members []*clusterpb.MemberInfo) *clusterpb.MemberInfo {
		if len(members) == 0 {
			return nil
		}
		return members[0]
	})(&opt)
	WithOnMemberRemoved(func(_ cluster.Member) {})(&opt)
	WithNodeID(42)(&opt)

	if !opt.IsSeed {
		t.Fatal("expected IsSeed to be true")
	}
	if opt.SeedAddr != "127.0.0.1:24560" || opt.RetryInterval != 2*time.Second {
		t.Fatalf("unexpected seed addr config: addr=%q retry=%v", opt.SeedAddr, opt.RetryInterval)
	}
	if opt.ClientAddr != "127.0.0.1:24590" {
		t.Fatalf("unexpected ClientAddr: %q", opt.ClientAddr)
	}
	if !opt.IsWebSocket || !opt.IsHybrid {
		t.Fatal("expected IsWebSocket and IsHybrid to be true")
	}
	if opt.TLSCertificate != "cert.pem" || opt.TLSKey != "key.pem" {
		t.Fatalf("unexpected TLS config: cert=%q key=%q", opt.TLSCertificate, opt.TLSKey)
	}
	if opt.RemoteServiceRoute == nil || opt.OnMemberRemoved == nil {
		t.Fatal("expected callbacks to be set")
	}
	if opt.Components == nil || len(opt.Components.List()) != 1 {
		t.Fatalf("expected 1 registered component, got %v", opt.Components)
	}
}

func TestTrustedWebSocketProxiesAreNodeLocal(t *testing.T) {
	want := netip.MustParsePrefix("192.0.2.1/32")
	prefixes := []netip.Prefix{want}
	opt := WithTrustedWebSocketProxies(prefixes...)
	prefixes[0] = netip.MustParsePrefix("0.0.0.0/0")
	var a, b cluster.Options
	opt(&a)
	a.TrustedWebSocketProxies[0] = netip.Prefix{}
	opt(&b)
	if b.TrustedWebSocketProxies[0] != want {
		t.Fatal("trusted prefixes were modified through a shared slice")
	}
}
