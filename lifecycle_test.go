package nano

import (
	"context"
	"net"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/internal/runtime"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
)

func TestListenRestart(t *testing.T) {
	oldApp, oldWD := *app, env.Wd
	t.Cleanup(func() { *app, env.Wd = oldApp, oldWD })
	Shutdown()
	var previous *cluster.Node
	for i := range 2 {
		var bound string
		transport := cluster.TransportFunc(func(addr string) (net.Listener, error) {
			ln, err := net.Listen("tcp", addr)
			if err == nil {
				bound = ln.Addr().String()
			}
			return ln, err
		})
		ready := make(chan *cluster.Node, 1)
		done := make(chan struct{})
		go func() {
			defer close(done)
			Listen("127.0.0.1:0", WithLabel("restart"), WithTransport(transport), func(*cluster.Options) {
				select {
				case <-env.Done():
					t.Errorf("run %d inherited a closed shutdown channel", i)
					return
				default:
				}
				scheduler.Post(func() { ready <- runtime.CurrentNode })
			})
		}()
		select {
		case node := <-ready:
			if node == nil || node == previous || node.Label != "restart" || node.Role() != cluster.RoleUnified || !node.Stats().Ready {
				t.Error("wrong active node")
			}
			previous = node
		case <-done:
			t.Fatal("Listen returned without a shutdown request")
		case <-time.After(5 * time.Second):
			Shutdown()
			t.Fatal("scheduler failed to start")
		}
		Listen("127.0.0.1:0", func(*cluster.Options) { t.Error("duplicate Listen took ownership") })
		var callers sync.WaitGroup
		for range 8 {
			callers.Go(Shutdown)
		}
		callers.Wait()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("Listen failed to stop")
		}
		ln, err := net.Listen("tcp", bound)
		if err != nil {
			t.Fatalf("listener leaked: %v", err)
		}
		_ = ln.Close()
		if runtime.CurrentNode != nil || previous == nil || env.Done() != nil {
			t.Fatal("wrong node ownership after shutdown")
		}
		if s := previous.Stats(); s.Ready || s.Connections != 0 || s.ActiveSessions != 0 || s.SchedulerQueueDepth != 0 {
			t.Fatalf("shutdown leaked state: %+v", s)
		}
	}
}

type LifecycleProbe struct {
	component.Base
	name   string
	events *[]string
}

func (p *LifecycleProbe) record(stage string) {
	*p.events = append(*p.events, stage+":"+p.name)
}

func (p *LifecycleProbe) Init()                                              { p.record("init") }
func (p *LifecycleProbe) AfterInit()                                         { p.record("ready") }
func (p *LifecycleProbe) BeforeShutdown()                                    { p.record("stop") }
func (p *LifecycleProbe) Shutdown()                                          { p.record("end") }
func (*LifecycleProbe) Ping(context.Context, *session.Session, []byte) error { return nil }

func TestListenStopDuringStartup(t *testing.T) {
	oldApp, oldWD := *app, env.Wd
	t.Cleanup(func() { *app, env.Wd = oldApp, oldWD })
	var events []string
	done := make(chan struct{})
	go func() {
		defer close(done)
		Listen("127.0.0.1:0",
			WithComponent(&LifecycleProbe{name: "a", events: &events}, component.WithName("A")),
			WithComponent(&LifecycleProbe{name: "b", events: &events}, component.WithName("B")),
			func(*cluster.Options) {
				Shutdown()
				scheduler.Post(func() { events = append(events, "scheduled") })
			},
		)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown during startup stalled")
	}
	want := []string{"init:a", "init:b", "ready:a", "ready:b", "scheduled", "stop:b", "stop:a", "end:b", "end:a"}
	if !slices.Equal(events, want) || runtime.CurrentNode != nil || scheduler.QueueLen() != 0 {
		t.Fatalf("unexpected lifecycle: %v", events)
	}
}
