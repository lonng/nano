package cluster

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/component"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
)

type testCert struct {
	ca, cert, key string
	leaf          *x509.Certificate
	priv          *ecdsa.PrivateKey
}

func issue(t *testing.T, parent *testCert, edit func(*x509.Certificate)) *testCert {
	t.Helper()
	dir := t.TempDir()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	c := &x509.Certificate{SerialNumber: big.NewInt(now.UnixNano()), NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, BasicConstraintsValid: true}
	out := &testCert{cert: filepath.Join(dir, "cert.pem"), key: filepath.Join(dir, "key.pem"), priv: k}
	if parent == nil {
		c.IsCA = true
		c.KeyUsage |= x509.KeyUsageCertSign
		out.ca = out.cert
		out.leaf = c
		parent = out
	} else {
		out.ca = parent.cert
		c.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth}
		c.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
	}
	if edit != nil {
		edit(c)
	}
	der, err := x509.CreateCertificate(rand.Reader, c, parent.leaf, &k.PublicKey, parent.priv)
	if err != nil {
		t.Fatal(err)
	}
	out.leaf, err = x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	write := func(path, kind string, b []byte) {
		if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: b}), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(out.cert, "CERTIFICATE", der)
	write(out.key, "PRIVATE KEY", key)
	return out
}

func (c *testCert) node(t *testing.T) *Node {
	n := &Node{ServiceAddr: freeLocalAddr(t), Options: Options{IsSeed: true, Components: component.NewRegistry()}}
	n.SetClusterMTLS(c.ca, c.cert, c.key)
	return n
}

func TestClusterMTLSConfig(t *testing.T) {
	ca := issue(t, nil, nil)
	leaf := issue(t, ca, nil)
	other := issue(t, nil, nil)
	cases := []*testCert{
		{ca: "missing", cert: leaf.cert, key: leaf.key},
		{ca: leaf.cert, cert: leaf.cert, key: leaf.key},
		{ca: leaf.key, cert: leaf.cert, key: leaf.key},
		{ca: ca.cert, cert: leaf.cert, key: other.key},
		{ca: other.cert, cert: leaf.cert, key: leaf.key},
		issue(t, ca, func(c *x509.Certificate) { c.NotAfter = time.Now().Add(-time.Minute) }),
		issue(t, ca, func(c *x509.Certificate) { c.IPAddresses = nil; c.DNSNames = []string{"localhost"} }),
		issue(t, ca, func(c *x509.Certificate) { c.ExtKeyUsage = c.ExtKeyUsage[:1] }),
		issue(t, ca, func(c *x509.Certificate) { c.ExtKeyUsage = c.ExtKeyUsage[1:] }),
	}
	invalid := func(n *Node) {
		t.Helper()
		if err := n.Startup(); err == nil || !strings.Contains(err.Error(), "mTLS") || strings.Contains(err.Error(), "PRIVATE KEY") || n.handler != nil || n.server != nil {
			t.Fatalf("invalid startup: %v", err)
		}
	}
	for _, tc := range cases {
		invalid(tc.node(t))
	}
	n := leaf.node(t)
	n.IsSeed = false
	invalid(n)
	n.SeedAddr = ":10000"
	invalid(n)
	for _, addr := range []string{"0.0.0.0:1", "[::]:1", ":1", "dns:///localhost:1234", "*.test:42", "a:0", "a:99999", "a:bad"} {
		n := leaf.node(t)
		n.ServiceAddr = addr
		invalid(n)
	}
}

func TestClusterMTLSPoolsAndIdentity(t *testing.T) {
	ca := issue(t, nil, nil)
	seed := issue(t, ca, nil).node(t)
	if err := seed.Startup(); err != nil {
		t.Fatal(err)
	}
	defer seed.Shutdown()
	if !seed.Stats().ClusterMTLS {
		t.Fatal("mTLS not reported")
	}
	hub := newMemoryDiscoveryHub()
	start := func() *Node {
		n := issue(t, ca, nil).node(t)
		n.IsSeed = false
		n.Discovery = hub.newClient()
		if err := n.Startup(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(n.Shutdown)
		return n
	}
	a, b := start(), start()
	for _, src := range []*Node{a, b} {
		addr := src.cluster.members[0].memberInfo.ServiceAddr
		if _, err := src.rpcClient.getConnPool("dns:///" + addr); err == nil {
			t.Fatal("ambiguous TLS authority accepted")
		}
		p, err := src.rpcClient.getConnPool(addr)
		if err != nil {
			t.Fatal(err)
		}
		for range defaultConnPoolSize {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			_, err := clusterpb.NewMemberClient(p.Get()).SessionClosed(ctx, &clusterpb.SessionClosedRequest{})
			cancel()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	pool, err := a.rpcClient.getConnPool(seed.ServiceAddr)
	if err != nil {
		t.Fatal(err)
	}
	client := clusterpb.NewSeedClient(pool.Get())
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	fake := &clusterpb.MemberInfo{ServiceAddr: "unrelated.invalid:9999"}
	_, r := client.Register(ctx, &clusterpb.RegisterRequest{MemberInfo: fake})
	_, h := client.Heartbeat(ctx, &clusterpb.HeartbeatRequest{MemberInfo: fake})
	_, u := client.Unregister(ctx, &clusterpb.UnregisterRequest{ServiceAddr: fake.ServiceAddr})
	for _, err := range []error{r, h, u} {
		if status.Code(err) != codes.PermissionDenied {
			t.Fatalf("spoofed address: %v", err)
		}
	}
	if seed.Stats().ClusterMembers != 1 {
		t.Fatal("changed membership")
	}
	info := &clusterpb.MemberInfo{ServiceAddr: a.ServiceAddr}
	if _, err := client.Register(ctx, &clusterpb.RegisterRequest{MemberInfo: info}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Heartbeat(ctx, &clusterpb.HeartbeatRequest{MemberInfo: info}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Unregister(ctx, &clusterpb.UnregisterRequest{ServiceAddr: a.ServiceAddr}); err != nil {
		t.Fatal(err)
	}

	roots := x509.NewCertPool()
	roots.AddCert(ca.leaf)
	foreign := issue(t, issue(t, nil, nil), nil)
	expired := issue(t, ca, func(c *x509.Certificate) { c.NotAfter = time.Now().Add(-time.Minute) })
	valid := issue(t, ca, nil)
	for _, srv := range []*Node{seed, b} {
		for _, tc := range []struct {
			name string
			cert *testCert
			host string
		}{
			{"plaintext", nil, ""}, {"missing", nil, "127.0.0.1"}, {"foreign", foreign, "127.0.0.1"}, {"expired", expired, "127.0.0.1"}, {"wrong-server", valid, "localhost"}, {"valid", valid, "127.0.0.1"},
		} {
			var opts []grpc.DialOption
			if tc.host != "" {
				cfg := &tls.Config{RootCAs: roots, ServerName: tc.host, MinVersion: tls.VersionTLS13}
				if tc.cert != nil {
					pair, err := tls.LoadX509KeyPair(tc.cert.cert, tc.cert.key)
					if err != nil {
						t.Fatal(err)
					}
					cfg.Certificates = []tls.Certificate{pair}
				}
				opts = append(opts, grpc.WithTransportCredentials(credentials.NewTLS(cfg)))
			}
			rpc := newRPCClient(opts...)
			pool, err := rpc.getConnPool(srv.ServiceAddr)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			_, err = clusterpb.NewMemberClient(pool.Get()).SessionClosed(ctx, &clusterpb.SessionClosedRequest{})
			cancel()
			rpc.closePool()
			if (err == nil) != (tc.name == "valid") {
				t.Fatalf("%s %s: %v", srv.Role(), tc.name, err)
			}
		}
	}
}

type failedDiscovery struct{ *memoryDiscoveryClient }

func (*failedDiscovery) Register(context.Context, *clusterpb.MemberInfo) ([]*clusterpb.MemberInfo, error) {
	return nil, context.DeadlineExceeded
}

func TestMTLSDiscoveryStartupCleanup(t *testing.T) {
	n := issue(t, issue(t, nil, nil), nil).node(t)
	d := &failedDiscovery{newMemoryDiscoveryHub().newClient()}
	n.IsSeed = false
	n.Discovery = d
	if err := n.Startup(); err != context.DeadlineExceeded {
		t.Fatalf("unexpected error: %v", err)
	}
	if !d.closed || !n.rpcClient.isClosed || n.closeHookCancel != nil || n.Stats().Ready {
		t.Error("discovery startup failure left node resources active")
	}
	ln, err := net.Listen("tcp", n.ServiceAddr)
	if err != nil {
		t.Fatal(err)
	}
	_ = ln.Close()
}
