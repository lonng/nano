package nano

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/session"
)

type groupReceiver struct {
	noopNetEntity
	push func() error
}

func (r *groupReceiver) Push(string, any) error { return r.push() }

func TestGroupPartialFailureUsesSnapshot(t *testing.T) {
	g := NewGroup("snapshot")
	failA, failB := errors.New("offline"), errors.New("backpressure")
	var delivered []int64
	for i, failure := range []error{failA, nil, failB} {
		uid := int64(i + 1)
		entity := &groupReceiver{}
		s := session.NewWithID(uid, entity)
		if err := s.Bind(uid); err != nil {
			t.Fatal(err)
		}
		if err := g.Add(s); err != nil {
			t.Fatal(err)
		}
		entity.push = func() error {
			// Membership is allowed to change as soon as delivery starts.
			delivered = append(delivered, uid)
			if err := g.LeaveAll(); err != nil {
				return err
			}
			return failure
		}
	}
	members := g.Members()
	if len(members) != 3 {
		t.Fatal(members)
	}
	members[0] = 99
	if g.Contains(99) {
		t.Fatal("member snapshot aliases group state")
	}
	done := make(chan error, 1)
	go func() { done <- g.Broadcast("room.say", []byte("test")) }()
	select {
	case err := <-done:
		if !errors.Is(err, failA) || !errors.Is(err, failB) {
			t.Fatalf("missing push failure: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("membership change blocked delivery")
	}
	slices.Sort(delivered)
	if !slices.Equal(delivered, []int64{1, 2, 3}) || g.Count() != 0 {
		t.Fatalf("wrong snapshot: %v", delivered)
	}
	if err := g.Broadcast("room.say", []byte("again")); err != nil || len(delivered) != 3 {
		t.Fatal("former member received a push")
	}
}
