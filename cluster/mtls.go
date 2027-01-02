package cluster

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

type tlsFiles struct {
	ca, cert, key string
	duplicate     bool
}

// SetClusterMTLS enables mutual TLS for this node's inbound and outbound
// gRPC traffic. Startup validates the files and rejects repeated calls.
func (o *Options) SetClusterMTLS(caFile, certFile, keyFile string) {
	o.mtls = &tlsFiles{caFile, certFile, keyFile, o.mtls != nil}
}

// Restrict targets to host:port. Resolver URIs and wildcard binds do not
// establish the peer identity that gRPC must use as its TLS authority.
func peerHost(addr string) (string, error) {
	host, port, err := net.SplitHostPort(addr)
	n, e := strconv.ParseUint(port, 10, 16)
	if err != nil || host == "" || e != nil || n == 0 || strings.ContainsAny(host, "*/%?#@ \\") || net.ParseIP(host).IsUnspecified() {
		return "", fmt.Errorf("cluster mTLS: expected concrete host:port, got %q", addr)
	}
	return host, nil
}

func readRoots(path string) (*x509.CertPool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cluster mTLS: read CA bundle: %w", err)
	}
	roots := x509.NewCertPool()
	for {
		data = bytes.TrimSpace(data)
		block, rest := pem.Decode(data)
		if !bytes.HasPrefix(data, []byte("-----BEGIN CERTIFICATE-----")) || block == nil || block.Type != "CERTIFICATE" {
			return nil, errors.New("cluster mTLS: expected a PEM CA bundle")
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil || !cert.IsCA {
			return nil, errors.New("cluster mTLS: invalid CA certificate")
		}
		roots.AddCert(cert)
		data = bytes.TrimSpace(rest)
		if len(data) == 0 {
			return roots, nil
		}
	}
}

func (n *Node) clusterTLS() (*tls.Config, error) {
	f := n.mtls
	if f == nil {
		return nil, nil
	}
	switch {
	case !n.IsSeed && n.SeedAddr == "" && n.Discovery == nil:
		return nil, errors.New("cluster mTLS: no cluster configured")
	case f.duplicate || f.ca == "" || f.cert == "" || f.key == "":
		return nil, errors.New("cluster mTLS: specify CA, certificate and key exactly once")
	case len(n.GRPCOptions) > 0:
		return nil, errors.New("cluster mTLS: cannot combine with WithGRPCOptions")
	}
	if n.SeedAddr != "" {
		if _, err := peerHost(n.SeedAddr); err != nil {
			return nil, err
		}
	}
	host, err := peerHost(n.ServiceAddr)
	if err != nil {
		return nil, err
	}
	roots, err := readRoots(f.ca)
	if err != nil {
		return nil, err
	}
	pair, err := tls.LoadX509KeyPair(f.cert, f.key)
	if err != nil {
		return nil, errors.New("cluster mTLS: cannot load node certificate and private key")
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil || leaf.IsCA {
		return nil, errors.New("cluster mTLS: expected a node leaf certificate")
	}
	chain := x509.NewCertPool()
	for _, der := range pair.Certificate[1:] {
		intermediate, err := x509.ParseCertificate(der)
		if err != nil {
			return nil, errors.New("cluster mTLS: invalid intermediate certificate")
		}
		chain.AddCert(intermediate)
	}
	// Verify each purpose separately: x509 accepts any of the requested usages.
	for _, usage := range []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth} {
		if _, err := leaf.Verify(x509.VerifyOptions{DNSName: host, Roots: roots, Intermediates: chain, KeyUsages: []x509.ExtKeyUsage{usage}}); err != nil {
			return nil, fmt.Errorf("cluster mTLS: node certificate must match %s and allow client and server authentication: %w", host, err)
		}
	}
	return &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, ClientCAs: roots, ClientAuth: tls.RequireAndVerifyClientCert, Certificates: []tls.Certificate{pair}}, nil
}

// Guard only RPCs from the network: local expiry processing must still be
// able to unregister a dead peer without impersonating its certificate.
func (n *Node) verifyMembership(ctx context.Context, req any, _ *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
	var addr string
	switch r := req.(type) {
	case *clusterpb.RegisterRequest:
		addr = r.GetMemberInfo().GetServiceAddr()
	case *clusterpb.HeartbeatRequest:
		addr = r.GetMemberInfo().GetServiceAddr()
	case *clusterpb.UnregisterRequest:
		addr = r.GetServiceAddr()
	default:
		return next(ctx, req)
	}
	host, err := peerHost(addr)
	p, ok := peer.FromContext(ctx)
	if ok && err == nil && addr != n.ServiceAddr {
		if auth, ok := p.AuthInfo.(credentials.TLSInfo); ok && len(auth.State.VerifiedChains) > 0 && auth.State.VerifiedChains[0][0].VerifyHostname(host) == nil {
			return next(ctx, req)
		}
	}
	return nil, status.Error(codes.PermissionDenied, "cluster mTLS: invalid advertised member identity")
}
