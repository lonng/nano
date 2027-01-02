// Package devcert issues loopback-only credentials for local Nano projects.
// It is not a production certificate authority.
package devcert

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"time"
)

// Files contains only the public CA and an individual node's credentials.
type Files struct{ CA, Cert, Key string }

type state struct {
	Project string
	Root    string
	Nodes   map[string]string
}

type pair struct {
	id   string
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

const issuer = "Nano local development CA"

var (
	nodeName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)
	pairDir  = regexp.MustCompile(`^pair-[0-9]+$`)
)

// LocalHost rejects wildcard binds, remote hosts and ambiguous targets.
func LocalHost(host string) bool {
	return host == "localhost" || net.ParseIP(host).IsLoopback()
}

// Prepare creates or reuses credentials. Only a validated issuer index is
// replaced. Existing keys are never overwritten, even on explicit CA reset.
func Prepare(project string, hosts map[string]string, reset bool, now time.Time) (map[string]Files, error) {
	if runtime.GOOS == "windows" {
		return nil, errors.New("local mTLS issuance requires POSIX file permissions")
	}
	for name, host := range hosts {
		if !nodeName.MatchString(name) || !LocalHost(host) {
			return nil, errors.New("invalid node name or non-loopback service")
		}
	}
	base := filepath.Join(project, ".nano")
	if err := os.Mkdir(base, 0700); err != nil && !os.IsExist(err) {
		return nil, err
	}
	st, err := os.Lstat(base)
	if err != nil || !st.IsDir() || st.Mode().Perm()&0022 != 0 {
		return nil, errors.New("unsafe .nano directory")
	}
	lock := filepath.Join(base, "mtls.lock")
	if err := os.Mkdir(lock, 0700); err != nil {
		return nil, fmt.Errorf("lock development issuer: %w", err)
	}
	defer func() { _ = os.Remove(lock) }()
	dir := filepath.Join(base, "mtls")
	index := filepath.Join(dir, "issuer.json")
	var s state
	if err := os.Mkdir(dir, 0700); err != nil {
		if !os.IsExist(err) || !private(dir, true) || !private(index, false) {
			return nil, errors.New("unsafe or unmanaged development issuer")
		}
		data, err := os.ReadFile(index)
		if err != nil || json.Unmarshal(data, &s) != nil || s.Project != project || s.Nodes == nil || !pairDir.MatchString(s.Root) {
			return nil, errors.New("invalid development issuer index")
		}
	}
	if reset || s.Root == "" {
		s = state{Project: project, Nodes: make(map[string]string)}
	}
	root, err := loadOrIssue(dir, s.Root, issuer, "", nil, now)
	if err != nil {
		return nil, err
	}
	s.Root = root.id
	out := make(map[string]Files, len(hosts))
	for name, host := range hosts {
		leaf, err := loadOrIssue(dir, s.Nodes[name], name, host, root, now)
		if err != nil {
			return nil, fmt.Errorf("node %s: %w", name, err)
		}
		s.Nodes[name] = leaf.id
		out[name] = Files{filepath.Join(dir, root.id, "cert.pem"), filepath.Join(dir, leaf.id, "cert.pem"), filepath.Join(dir, leaf.id, "key.pem")}
	}
	// Publish all paths together only after the last key pair is complete.
	tmp, err := os.CreateTemp(dir, "index-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	err = json.NewEncoder(tmp).Encode(s)
	if closeErr := tmp.Close(); err != nil || closeErr != nil {
		return nil, errors.New("write development issuer index")
	}
	if err := os.Rename(tmp.Name(), index); err != nil {
		return nil, err
	}
	return out, nil
}

func private(path string, dir bool) bool {
	st, err := os.Lstat(path)
	return err == nil && st.Mode().Perm()&0077 == 0 && ((dir && st.IsDir()) || (!dir && st.Mode().IsRegular()))
}

func loadOrIssue(dir, id, name, host string, parent *pair, now time.Time) (*pair, error) {
	if id == "" {
		return generate(dir, name, host, parent, now)
	}
	path := filepath.Join(dir, id)
	cert, key := filepath.Join(path, "cert.pem"), filepath.Join(path, "key.pem")
	if !pairDir.MatchString(id) || !private(path, true) || !private(cert, false) || !private(key, false) {
		return nil, errors.New("unsafe development credential path or permissions")
	}
	p, err := tls.LoadX509KeyPair(cert, key)
	k, ok := p.PrivateKey.(*ecdsa.PrivateKey)
	if err != nil || !ok || p.Leaf == nil || p.Leaf.IsCA != (parent == nil) || p.Leaf.Subject.CommonName != name || now.Before(p.Leaf.NotBefore) {
		return nil, errors.New("invalid development credentials")
	}
	if parent == nil {
		if p.Leaf.CheckSignatureFrom(p.Leaf) != nil || !p.Leaf.NotAfter.After(now.Add(24*time.Hour)) {
			return nil, errors.New("invalid or expiring issuer; use --mtls-reset with --mtls")
		}
	} else {
		if p.Leaf.CheckSignatureFrom(parent.cert) != nil {
			return nil, errors.New("node certificate from a different issuer")
		}
		if !p.Leaf.NotAfter.After(now.Add(time.Hour)) || p.Leaf.VerifyHostname(host) != nil {
			return generate(dir, name, host, parent, now)
		}
	}
	return &pair{id, p.Leaf, k}, nil
}

func generate(dir, name, host string, parent *pair, now time.Time) (*pair, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	cert := &x509.Certificate{Subject: pkix.Name{CommonName: name}, NotBefore: now.Add(-time.Minute), NotAfter: now.Add(24 * time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, BasicConstraintsValid: true}
	if parent == nil {
		cert.IsCA = true
		cert.MaxPathLenZero = true
		cert.KeyUsage |= x509.KeyUsageCertSign
		cert.NotAfter = now.Add(30 * 24 * time.Hour)
		parent = &pair{cert: cert, key: key}
	} else {
		cert.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth}
		if ip := net.ParseIP(host); ip != nil {
			cert.IPAddresses = []net.IP{ip}
		} else {
			cert.DNSNames = []string{host}
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, parent.cert, &key.PublicKey, parent.key)
	if err != nil {
		return nil, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	pk, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	path, err := os.MkdirTemp(dir, "pair-")
	if err != nil {
		return nil, err
	}
	write := func(file, kind string, data []byte) error {
		return os.WriteFile(filepath.Join(path, file), pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: data}), 0600)
	}
	if err := write("cert.pem", "CERTIFICATE", der); err != nil {
		return nil, err
	}
	if err := write("key.pem", "PRIVATE KEY", pk); err != nil {
		return nil, err
	}
	return &pair{filepath.Base(path), leaf, key}, nil
}
