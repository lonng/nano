package nano

import (
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/session"
)

func TestPreV1NormalizedOptions(t *testing.T) {
	var opt cluster.Options
	WithSeed()(&opt)
	WithSeedAddr("127.0.0.1:24560", 2*time.Second)(&opt)
	WithClientAddr("127.0.0.1:24590")(&opt)
	WithWebSocket(true)(&opt)
	WithTLSConfig("cert.pem", "key.pem")(&opt)
	WithRemoteServiceRoute(func(_ string, _ *session.Session, members []*clusterpb.MemberInfo) *clusterpb.MemberInfo {
		if len(members) == 0 {
			return nil
		}
		return members[0]
	})(&opt)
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
	if !opt.IsWebSocket {
		t.Fatal("expected IsWebSocket to be true")
	}
	if opt.TLSCertificate != "cert.pem" || opt.TLSKey != "key.pem" {
		t.Fatalf("unexpected TLS config: cert=%q key=%q", opt.TLSCertificate, opt.TLSKey)
	}
	if opt.RemoteServiceRoute == nil {
		t.Fatal("expected RemoteServiceRoute to be set")
	}
}
