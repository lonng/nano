package cluster

import (
	"testing"

	"github.com/nano-ecosystem/nano/internal/env"
)

func TestHandlerKeepsRunSignal(t *testing.T) {
	first := env.BeginRun()
	if first == nil {
		t.Fatal("unexpected active server")
	}
	defer first()
	old := NewHandler(&Node{}, nil)
	first()
	second := env.BeginRun()
	if second == nil {
		t.Fatal("failed to start next server")
	}
	defer second()
	current := NewHandler(&Node{}, nil)
	select {
	case <-old.serverDone:
	default:
		t.Fatal("late writer would miss the previous shutdown")
	}
	if current.serverDone == nil {
		t.Fatal("current writer has no stop signal")
	}
	select {
	case <-current.serverDone:
		t.Fatal("current writer inherited shutdown")
	default:
	}
}
