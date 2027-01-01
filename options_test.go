package nano

import (
	"testing"

	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/session"
)

func TestPreV1NormalizedOptions(t *testing.T) {
	var opt cluster.Options
	WithCoordinator()(&opt)
	WithWebSocket(true)(&opt)
	WithTLSConfig("cert.pem", "key.pem")(&opt)
	WithRemoteServiceRoute(func(_ string, _ *session.Session, members []*clusterpb.MemberInfo) *clusterpb.MemberInfo {
		if len(members) == 0 {
			return nil
		}
		return members[0]
	})(&opt)
	WithNodeID(42)(&opt)

	if !opt.IsCoordinator {
		t.Fatal("expected IsCoordinator to be true")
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
