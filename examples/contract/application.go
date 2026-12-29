package contract

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"
)

var resource = schema.GroupVersionResource{Group: "sample.norastack.io", Version: "v1alpha1", Resource: "samples"}

type credentials struct {
	Host, ServerName, Token string
	CA                      []byte
}
type runner func(context.Context, string, func(*rest.Config)) error
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Run a fresh API and Manager in the test executable on each boot. Hand off
// only the ephemeral loopback credentials, via a file in a private directory.
func child(t *testing.T, dir string, run runner) {
	ctx, cancel := signal.NotifyContext(t.Context(), os.Interrupt)
	defer cancel()
	err := run(ctx, os.Getenv("SAMPLE_TEST_ETCD"), func(cfg *rest.Config) {
		client, err := dynamic.NewForConfig(cfg)
		if err != nil {
			t.Error(err)
			cancel()
			return
		}
		// Race the first controller write with a real API mutation. Both requests
		// go to the API. No response is substituted by the test.
		var first atomic.Bool
		cfg.Wrap(func(next http.RoundTripper) http.RoundTripper {
			return roundTrip(func(req *http.Request) (*http.Response, error) {
				if req.Method != http.MethodPut || !strings.HasSuffix(req.URL.Path, "/samples/probe/status") {
					return next.RoundTrip(req)
				}
				if first.CompareAndSwap(false, true) {
					_, err := client.Resource(resource).Patch(req.Context(), "probe", types.MergePatchType, []byte(`{"metadata":{"annotations":{"race":"won"}}}`), metav1.PatchOptions{})
					if err != nil {
						return nil, fmt.Errorf("concurrent patch: %w", err)
					}
				}
				resp, err := next.RoundTrip(req)
				if resp != nil {
					file, e := os.OpenFile(filepath.Join(dir, "writes"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
					if e != nil {
						t.Error(e)
					} else {
						fmt.Fprintln(file, resp.StatusCode)
						file.Close()
					}
				}
				return resp, err
			})
		})
		data, err := json.Marshal(credentials{cfg.Host, cfg.ServerName, cfg.BearerToken, cfg.CAData})
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, "client"), data, 0600)
		}
		if err != nil {
			t.Error(err)
			cancel()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

type app struct {
	*process
	cfg     *rest.Config
	samples dynamic.ResourceInterface
	dir     string
}

func (c cluster) boot(t *testing.T) *app {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^"+regexp.QuoteMeta(t.Name())+"$", "-test.timeout=80s", "-test.v")
	cmd.Env = append(os.Environ(), "SAMPLE_TEST_CHILD="+dir, "SAMPLE_TEST_ETCD="+c.endpoint)
	p := start(t, cmd)
	var auth credentials
	p.wait(t, "OnReady", func() error {
		data, err := os.ReadFile(filepath.Join(dir, "client"))
		if err != nil {
			return err
		}
		return json.Unmarshal(data, &auth)
	})
	cfg := &rest.Config{Host: auth.Host, BearerToken: auth.Token, Timeout: 3 * time.Second, TLSClientConfig: rest.TLSClientConfig{CAData: auth.CA, ServerName: auth.ServerName}}
	if !strings.HasPrefix(cfg.Host, "https://127.0.0.1:") || cfg.BearerToken == "" || len(cfg.CAData) == 0 {
		t.Fatal("expected private HTTPS client")
	}
	for _, want := range []int{200, 401} {
		probe := rest.CopyConfig(cfg)
		if want == 401 {
			probe.BearerToken = ""
		}
		client, err := rest.HTTPClientFor(probe)
		if err != nil {
			t.Fatal(err)
		}
		r, err := client.Get(cfg.Host + "/readyz")
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		client.CloseIdleConnections()
		if r.StatusCode != want {
			t.Fatalf("/readyz: got %s want %d", r.Status, want)
		}
	}
	client, err := dynamic.NewForConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("API + Manager pid=%d %s /readyz=200 unsigned=401", cmd.Process.Pid, auth.Host)
	return &app{p, cfg, client.Resource(resource), dir}
}

func (a *app) shutdown(t *testing.T) {
	t.Helper()
	a.stop(t)
	u, err := url.Parse(a.cfg.Host)
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp4", u.Host)
	if err != nil {
		t.Fatalf("listener still in use: %v", err)
	}
	l.Close()
	t.Logf("API + Manager stopped, rebound %s", u.Host)
}
