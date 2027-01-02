package cluster

import (
	"strings"
	"testing"
	"testing/synctest"

	"github.com/nano-ecosystem/nano/component"
)

func TestDuplicateServiceReleasesScheduler(t *testing.T) {
	// Returning from the bubble requires every worker created here to exit,
	// including workers created for a rejected registration.
	synctest.Test(t, func(t *testing.T) {
		h := NewHandler(&Node{}, nil)
		defer h.closeSchedulers()
		opts := []component.Option{component.WithName("room"), component.WithDedicatedScheduler()}
		if err := h.register(&BenchComp{}, opts); err != nil {
			t.Fatal(err)
		}
		first := h.localServices["room"]
		if err := h.register(&BenchComp{}, opts); err == nil || !strings.Contains(err.Error(), "already defined") {
			t.Fatalf("duplicate registration: %v", err)
		}
		if len(h.serviceOrder) != 1 || h.localServices["room"] != first {
			t.Fatal("duplicate replaced the original service")
		}
	})
}
