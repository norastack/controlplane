// Package manager registers controllers against an existing Kubernetes API.
// It has no dependency on the standalone API server or its storage.
package manager

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
)

type Controller struct {
	Name  string
	Setup func(ctrl.Manager) error
}

// Run validates the whole registration list before constructing a manager.
// Setup must register runnables rather than starting background work itself.
func Run(ctx context.Context, cfg *rest.Config, opts ctrl.Options, controllers ...Controller) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if cfg == nil || cfg.Host == "" || opts.Scheme == nil {
		return errors.New("manager requires a cluster host and scheme")
	}
	if len(controllers) == 0 {
		return errors.New("manager: no controller registered")
	}
	names := map[string]bool{}
	for i, c := range controllers {
		if strings.TrimSpace(c.Name) == "" || c.Setup == nil {
			return fmt.Errorf("controller %d requires name and setup", i)
		}
		if names[c.Name] {
			return fmt.Errorf("duplicate controller %q", c.Name)
		}
		names[c.Name] = true
	}
	// These two listeners are opened in NewManager, before fallible setup.
	// controller-runtime has no public Close for a manager that never started.
	for _, addr := range []string{opts.HealthProbeBindAddress, opts.PprofBindAddress} {
		if addr != "" && addr != "0" {
			return errors.New("manager: pre-bound health and pprof listeners are unsupported")
		}
	}
	if opts.Metrics.BindAddress == "" {
		opts.Metrics.BindAddress = "0"
	}
	mgr, err := ctrl.NewManager(rest.CopyConfig(cfg), opts)
	if err != nil {
		return fmt.Errorf("new manager: %w", err)
	}
	for _, c := range controllers {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := c.Setup(mgr); err != nil {
			return fmt.Errorf("register controller %q: %w", c.Name, err)
		}
	}
	if err := mgr.Start(ctx); err != nil {
		return fmt.Errorf("start manager: %w", err)
	}
	return nil
}
