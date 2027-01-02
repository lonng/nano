//go:build !windows

package devcert

import (
	"crypto/tls"
	"crypto/x509"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func prepare(t *testing.T, dir string, hosts map[string]string, reset bool, now time.Time) map[string]Files {
	t.Helper()
	files, err := Prepare(dir, hosts, reset, now)
	if err != nil {
		t.Fatal(err)
	}
	for name, f := range files {
		roots := x509.NewCertPool()
		ca, err := os.ReadFile(f.CA)
		if err != nil || !roots.AppendCertsFromPEM(ca) {
			t.Fatal("invalid root")
		}
		p, err := tls.LoadX509KeyPair(f.Cert, f.Key)
		if err != nil {
			t.Fatal(err)
		}
		st, err := os.Stat(f.Key)
		if err != nil || st.Mode().Perm() != 0600 {
			t.Fatal("unsafe key")
		}
		for _, use := range []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth} {
			if _, err := p.Leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: hosts[name], CurrentTime: now, KeyUsages: []x509.ExtKeyUsage{use}}); err != nil {
				t.Fatal(err)
			}
		}
		if p.Leaf.Subject.CommonName != name || p.Leaf.NotAfter.After(now.Add(24*time.Hour)) {
			t.Fatal("invalid leaf")
		}
	}
	return files
}

func TestLifecycle(t *testing.T) {
	dir := t.TempDir()
	hosts := map[string]string{"edge": "127.0.0.1", "seed": "::1"}
	now := time.Now()
	first := prepare(t, dir, hosts, false, now)
	if first["edge"].Key == first["seed"].Key || first["edge"].CA != first["seed"].CA {
		t.Fatal("not distinct peers under one CA")
	}
	other := prepare(t, t.TempDir(), hosts, false, now)
	a, _ := os.ReadFile(first["seed"].CA)
	b, _ := os.ReadFile(other["seed"].CA)
	if string(a) == string(b) {
		t.Fatal("shared project CA")
	}
	hosts["chat-2"] = "localhost"
	second := prepare(t, dir, hosts, false, now.Add(time.Hour))
	if second["edge"] != first["edge"] || second["chat-2"].Key == "" {
		t.Fatal("add should preserve existing credentials")
	}
	hosts["edge"] = "::1"
	changed := prepare(t, dir, hosts, false, now.Add(2*time.Hour))
	if second["edge"].Key == changed["edge"].Key || changed["seed"] != second["seed"] {
		t.Fatal("incorrect SAN rotation")
	}
	renewed := prepare(t, dir, hosts, false, now.Add(23*time.Hour+time.Minute))
	if renewed["seed"].Key == first["seed"].Key || renewed["seed"].CA != first["seed"].CA {
		t.Fatal("incorrect renewal")
	}
	if _, err := Prepare(dir, hosts, false, now.Add(31*24*time.Hour)); err == nil {
		t.Fatal("expired CA reused")
	}
	reset := prepare(t, dir, hosts, true, now.Add(31*24*time.Hour))
	if renewed["seed"].CA == reset["seed"].CA {
		t.Fatal("no CA rotation")
	}
}

func TestUnsafeInput(t *testing.T) {
	now := time.Now()
	hosts := map[string]string{"seed": "127.0.0.1"}
	for _, tc := range []map[string]string{{"../seed": "::1"}, {"seed": "0.0.0.0"}, {"seed": "external.invalid"}, {"seed": "192.0.2.2"}} {
		if _, err := Prepare(t.TempDir(), tc, false, now); err == nil {
			t.Fatal(tc)
		}
	}
	for _, test := range []string{"symlink", "lock", "unmanaged", "bad-index", "unsafe-key", "replaced-key", "missing", "foreign", "bad-path"} {
		t.Run(test, func(t *testing.T) {
			dir := t.TempDir()
			base := filepath.Join(dir, ".nano")
			root := filepath.Join(base, "mtls")
			index := filepath.Join(root, "issuer.json")
			var err error
			switch test {
			case "symlink":
				err = os.Symlink(t.TempDir(), base)
			case "lock":
				err = os.MkdirAll(filepath.Join(base, "mtls.lock"), 0700)
			case "unmanaged":
				err = os.MkdirAll(root, 0700)
			default:
				pair := prepare(t, dir, hosts, false, now)["seed"]
				switch test {
				case "bad-index":
					err = os.WriteFile(index, []byte("PRIVATE KEY"), 0600)
				case "unsafe-key":
					err = os.Chmod(pair.Key, 0644)
				case "replaced-key":
					if err = os.Remove(pair.Key); err == nil {
						err = os.Symlink(index, pair.Key)
					}
				case "missing":
					err = os.Remove(pair.Cert)
				case "foreign":
					other := prepare(t, t.TempDir(), hosts, false, now)["seed"]
					for dst, src := range map[string]string{pair.Cert: other.Cert, pair.Key: other.Key} {
						b, e := os.ReadFile(src)
						if e != nil {
							t.Fatal(e)
						}
						if e = os.WriteFile(dst, b, 0600); e != nil {
							t.Fatal(e)
						}
					}
				case "bad-path":
					b, _ := os.ReadFile(index)
					err = os.WriteFile(index, []byte(strings.ReplaceAll(string(b), filepath.Base(filepath.Dir(pair.Key)), "../../outside")), 0600)
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Prepare(dir, hosts, false, now); err == nil || strings.Contains(err.Error(), "PRIVATE KEY") {
				t.Fatal("unsafe input accepted or secret disclosed")
			}
		})
	}
}

func TestRefuseUnmanagedIndexWithoutOverwrite(t *testing.T) {
	project := t.TempDir()
	root := filepath.Join(project, ".nano", "mtls")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(root, "issuer.json")
	const sentinel = "operator-managed PRIVATE KEY"
	if err := os.WriteFile(index, []byte(sentinel), 0600); err != nil {
		t.Fatal(err)
	}
	for _, reset := range []bool{false, true} {
		files, err := Prepare(project, map[string]string{"edge": "localhost"}, reset, time.Now())
		if err == nil || files != nil || strings.Contains(err.Error(), sentinel) {
			t.Fatal("unsafe issuer accepted or contents disclosed")
		}
		if data, err := os.ReadFile(index); err != nil || string(data) != sentinel {
			t.Fatal("operator file modified")
		}
		if entries, err := os.ReadDir(root); err != nil || len(entries) != 1 {
			t.Fatal("unexpected issuer files")
		}
	}
}
