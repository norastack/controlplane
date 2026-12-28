package manager

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	crmanager "sigs.k8s.io/controller-runtime/pkg/manager"
)

func TestRegistration(t *testing.T) {
	cfg := &rest.Config{Host: "https://127.0.0.1:1"}
	opts := ctrl.Options{Scheme: runtime.NewScheme()}
	want := errors.New("setup failed")
	calls := 0
	c := Controller{"first", func(m ctrl.Manager) error { calls++; return want }}
	for _, list := range [][]Controller{nil, {{}}, {{Name: "no-setup"}}, {c, c}} {
		if err := Run(t.Context(), cfg, opts, list...); err == nil || calls != 0 {
			t.Fatalf("invalid registrations reached setup: %v", err)
		}
	}
	if err := Run(t.Context(), cfg, opts, c); !errors.Is(err, want) || !strings.Contains(err.Error(), "first") {
		t.Fatalf("setup error: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Run(ctx, cfg, opts, c); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("cancel: %v", err)
	}
}

func TestRunStopsRunnable(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	stopped := make(chan struct{})
	c := Controller{"worker", func(m ctrl.Manager) error {
		return m.Add(crmanager.RunnableFunc(func(child context.Context) error {
			defer close(stopped)
			cancel()
			<-child.Done()
			return nil
		}))
	}}
	err := Run(ctx, &rest.Config{Host: "https://127.0.0.1:1"}, ctrl.Options{Scheme: runtime.NewScheme()}, c)
	if err != nil || ctx.Err() != context.Canceled {
		t.Fatalf("manager stop: %v, %v", err, ctx.Err())
	}
	select {
	case <-stopped:
	default:
		t.Fatal("manager returned before worker stopped")
	}
}
