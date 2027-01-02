package nano

import (
	"bytes"
	"errors"
	"log"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/internal/env"
	ilog "github.com/nano-ecosystem/nano/internal/log"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
	"google.golang.org/grpc"
)

type testDiscovery struct{ cluster.Discovery }

func TestExtensionOptions(t *testing.T) {
	var opt cluster.Options
	d := &testDiscovery{}
	p := pipeline.New()
	refused := errors.New("refused")
	WithDiscovery(d)(&opt)
	WithPipeline(p)(&opt)
	WithTransport(cluster.TransportFunc(func(addr string) (net.Listener, error) {
		if addr != "node" {
			t.Fatal(addr)
		}
		return nil, refused
	}))(&opt)
	if opt.Discovery != d || opt.Pipeline != p {
		t.Fatal("lost discovery or pipeline")
	}
	if _, err := opt.Transport.Listen("node"); !errors.Is(err, refused) {
		t.Fatal("lost listener error")
	}
}

func TestGlobalOptionOverrides(t *testing.T) {
	validator, precision := env.HandshakeValidator, scheduler.TimerPrecision()
	println, fatal, fatalf := ilog.Println, ilog.Fatal, ilog.Fatalf
	t.Cleanup(func() {
		env.HandshakeValidator = validator
		scheduler.SetTimerPrecision(precision)
		ilog.Println, ilog.Fatal, ilog.Fatalf = println, fatal, fatalf
	})
	var opt cluster.Options
	denied := errors.New("denied")
	WithHandshakeValidator(func(*session.Session, []byte) error { return denied })(&opt)
	if !errors.Is(env.HandshakeValidator(nil, nil), denied) {
		t.Fatal("handshake hook ignored")
	}
	var buf bytes.Buffer
	WithLogger(log.New(&buf, "", 0))(&opt)
	WithLogger(nil)(&opt)
	ilog.Println("message")
	if buf.String() != "message\n" {
		t.Fatalf("logger: %q", buf.String())
	}
	WithTimerPrecision(2 * time.Millisecond)(&opt)
	if scheduler.TimerPrecision() != 2*time.Millisecond {
		t.Fatal("wrong precision")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("sub-millisecond precision accepted")
		}
	}()
	WithTimerPrecision(time.Microsecond)
}

func TestClusterMTLSOptions(t *testing.T) {
	mtls := WithClusterMTLS("ca", "crt", "key")
	dial := WithGRPCOptions(grpc.WithUserAgent("client"))
	for _, opts := range [][]Option{{mtls, dial}, {dial, mtls}, {mtls, mtls}, {WithClusterMTLS("", "", "")}} {
		n := &cluster.Node{ServiceAddr: "127.0.0.1:12345"}
		WithSeed()(&n.Options)
		for _, apply := range opts {
			apply(&n.Options)
		}
		if err := n.Startup(); err == nil || !strings.Contains(err.Error(), "mTLS") || n.Handler() != nil {
			t.Fatalf("expected early mTLS configuration error; got %v", err)
		}
	}
	var a, b cluster.Options
	dial(&a)
	dial(&a)
	if len(a.GRPCOptions) != 2 || len(b.GRPCOptions) != 0 {
		t.Fatal("dial options leaked or replaced")
	}
}
