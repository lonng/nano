package component

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
)

func TestSchedulerResolution(t *testing.T) {
	left, right := session.NewWithID(11, nil), session.NewWithID(12, nil)
	service := func(option Option) *Service {
		svc := NewService(&SampleComp{}, []Option{option})
		t.Cleanup(svc.CloseScheduler)
		return svc
	}
	uid := service(WithUIDScheduler())
	sid := service(WithSessionScheduler())
	custom := service(WithKeyedScheduler(func(*session.Session) string { return "match" }))
	fallback := service(WithKeyedScheduler(nil))
	check := func(svc *Service, s *session.Session, suffix string) {
		t.Helper()
		id := scheduler.LaneID(svc.ResolveScheduler(s))
		if svc.KeyedQueue() == nil || !strings.HasSuffix(id, ":"+suffix) {
			t.Fatalf("got %q, want lane for %s", id, suffix)
		}
	}
	check(uid, nil, "default")
	check(uid, left, "sid:11")
	check(fallback, right, "sid:12")
	for _, s := range []*session.Session{left, right} {
		if err := s.Bind(88); err != nil {
			t.Fatal(err)
		}
		check(uid, s, "uid:88")
		check(custom, s, "match")
	}
	check(sid, left, "sid:11")
	check(sid, right, "sid:12")
	if uid.ResolveScheduler(left) != uid.ResolveScheduler(right) || sid.ResolveScheduler(left) == sid.ResolveScheduler(right) {
		t.Fatal("session and UID affinity confused")
	}
	uid.CloseScheduler()
	if err := uid.KeyedQueue().Enqueue("uid:88", func() {}); !errors.Is(err, scheduler.ErrKeyedQueueClosed) {
		t.Fatalf("closed service accepted work: %v", err)
	}

	serial := service(WithDedicatedScheduler())
	resolved := service(WithSchedulerResolver(func(s *session.Session) scheduler.Scheduler {
		if s == left {
			return serial.Lane()
		}
		return nil
	}))
	if serial.ResolveScheduler(right) != serial.Lane() || resolved.ResolveScheduler(left) != serial.Lane() ||
		resolved.ResolveScheduler(right) != scheduler.Global() {
		t.Fatal("resolver ignored dedicated lane or global fallback")
	}
	concurrent := service(WithConcurrent()).ResolveScheduler(left)
	if scheduler.LaneID(concurrent) != "" {
		t.Fatal("concurrent handler is bound to a serial lane")
	}
	done := make(chan struct{})
	concurrent.Schedule(func() { close(done) })
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("concurrent handler stalled")
	}
}

type InvalidResults struct{ Base }

func (*InvalidResults) MissingError(context.Context, *session.Session, []byte) int { return 0 }
func (*InvalidResults) ValueResponse(context.Context, *session.Session, []byte) (string, error) {
	return "", nil
}
func (*InvalidResults) NoResults(context.Context, *session.Session, []byte) {}

func TestRejectInvalidResultShapes(t *testing.T) {
	s := NewService(&InvalidResults{}, nil)
	if err := s.ExtractHandler(); err == nil || len(s.Handlers) != 0 {
		t.Fatalf("unexpected handlers: %v", s.Handlers)
	}
}
