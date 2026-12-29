// Package contract exercises an independent Sample consumer over HTTPS.
// It links only Kubernetes clients and never imports the implementation.
package contract

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

type process struct {
	cmd     *exec.Cmd
	log     string
	done    chan struct{}
	err     error
	stopped bool
	etcd    bool
}

func start(t *testing.T, cmd *exec.Cmd) *process {
	t.Helper()
	log, err := os.CreateTemp(t.TempDir(), "process-*.log")
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		t.Fatalf("start %s: %v", cmd.Path, err)
	}
	p := &process{cmd: cmd, log: log.Name(), done: make(chan struct{})}
	go func() { p.err = cmd.Wait(); close(p.done) }()
	t.Cleanup(func() {
		if !p.stopped {
			p.stop(t)
		}
		if t.Failed() {
			data, _ := os.ReadFile(p.log)
			t.Logf("%s output:\n%s", p.cmd.Path, data)
		}
	})
	return p
}

func (p *process) stop(t *testing.T) {
	t.Helper()
	p.stopped = true
	signalErr := p.cmd.Process.Signal(os.Interrupt)
	select {
	case <-p.done:
		// etcd on Unix restores the default handler and re-raises the
		// received interrupt after closing its listeners and data directory.
		if p.etcd && signalErr == nil {
			if ws, ok := p.cmd.ProcessState.Sys().(syscall.WaitStatus); ok && ws.Signaled() && ws.Signal() == syscall.SIGINT {
				t.Logf("etcd pid=%d stopped on requested SIGINT", p.cmd.Process.Pid)
				return
			}
		}
		if p.err != nil {
			t.Errorf("%s exited: %v", p.cmd.Path, p.err)
		}
	case <-time.After(8 * time.Second):
		_ = p.cmd.Process.Kill()
		<-p.done
		t.Errorf("%s did not shut down within 8s", p.cmd.Path)
	}
}

func (p *process) wait(t *testing.T, what string, probe func() error) {
	t.Helper()
	deadline := time.Now().Add(25 * time.Second)
	var err error
	for time.Now().Before(deadline) {
		if err = probe(); err == nil {
			return
		}
		select {
		case <-p.done:
			t.Fatalf("%s: process exited before %s: %v", p.cmd.Path, what, p.err)
		case <-time.After(100 * time.Millisecond):
		}
	}
	t.Fatalf("timeout waiting for %s: %v", what, err)
}

type cluster struct{ dir, endpoint, peer string }

func newCluster(t *testing.T) cluster {
	t.Helper()
	var urls []string
	for range 2 {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		urls = append(urls, "http://"+l.Addr().String())
	}
	return cluster{filepath.Join(t.TempDir(), "data"), urls[0], urls[1]}
}

func (c cluster) start(t *testing.T) *process {
	t.Helper()
	cmd := exec.Command("etcd", "--data-dir", c.dir, "--name", "s2", "--log-level", "warn",
		"--listen-client-urls", c.endpoint, "--advertise-client-urls", c.endpoint,
		"--listen-peer-urls", c.peer, "--initial-advertise-peer-urls", c.peer, "--initial-cluster", "s2="+c.peer)
	// Do not inherit host etcd defaults.
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "ETCD_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	p := start(t, cmd)
	p.etcd = true
	client := &http.Client{Timeout: time.Second}
	defer client.CloseIdleConnections()
	p.wait(t, "etcd /health", func() error {
		r, err := client.Get(c.endpoint + "/health")
		if err != nil {
			return err
		}
		defer r.Body.Close()
		if r.StatusCode != 200 {
			return fmt.Errorf("health: %s", r.Status)
		}
		return nil
	})
	t.Logf("etcd pid=%d endpoint=%s /health=200", cmd.Process.Pid, c.endpoint)
	return p
}
