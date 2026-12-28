package storage

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/runtime/serializer"
)

var records = schema.GroupResource{Group: "test.local", Resource: "records"}

func configuration(prefix string) Config {
	s := runtime.NewScheme()
	for _, v := range []string{"v1", "v2", runtime.APIVersionInternal} {
		s.AddKnownTypes(schema.GroupVersion{Group: records.Group, Version: v}, &metav1.PartialObjectMetadata{})
	}
	return Config{Scheme: s, Codecs: serializer.NewCodecFactory(s), Prefix: prefix, Endpoints: []string{"http://127.0.0.1:2379"}}
}

func TestInvalidConfig(t *testing.T) {
	for name, mutate := range map[string]func(*Config){
		"scheme":    func(c *Config) { c.Scheme = nil },
		"codecs":    func(c *Config) { c.Codecs = serializer.CodecFactory{} },
		"media":     func(c *Config) { c.MediaType = "bad" },
		"prefix":    func(c *Config) { c.Prefix = "/a/../b" },
		"empty":     func(c *Config) { c.Endpoints = nil },
		"endpoints": func(c *Config) { c.Endpoints = []string{"http://host:99999"} },
		"override":  func(c *Config) { c.Overrides = map[schema.GroupResource]Override{records: {Prefix: "../escape"}} },
		"version":   func(c *Config) { c.Overrides = map[schema.GroupResource]Override{records: {Version: "v3"}} },
	} {
		t.Run(name, func(t *testing.T) {
			c := configuration("/a")
			mutate(&c)
			if st, err := Open(c); err == nil {
				st.Close()
				t.Fatal("accepted invalid config")
			} else if !strings.Contains(strings.ToLower(err.Error()), name) {
				t.Fatal(err)
			}
		})
	}
	for _, addr := range []string{"http://:12", "https://host", "ftp://host:3", "http://u@host:3", "http://host:3/a", "http://host:3?param=1", "http://host:0"} {
		c := configuration("/a")
		c.Overrides = map[schema.GroupResource]Override{records: {Endpoints: []string{addr}}}
		if st, err := Open(c); err == nil {
			st.Close()
			t.Fatalf("accepted %q", addr)
		}
	}
}

func TestIndependentStores(t *testing.T) {
	c := configuration("/a")
	override := Override{Version: "v2", Prefix: "custom/records", Endpoints: []string{"http://localhost:2345"}}
	c.Overrides = map[schema.GroupResource]Override{records: override}
	a, err := Open(c)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := Open(configuration("/b"))
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	override.Endpoints[0] = "bad"
	for _, tc := range []struct {
		s                            *Store
		base, key, endpoint, version string
	}{
		{a, "/a", "custom/records", "http://localhost:2345", "v2"},
		{b, "/b", "test.local/records", "http://127.0.0.1:2379", "v1"},
	} {
		opts, err := tc.s.GetRESTOptions(records, &metav1.PartialObjectMetadata{})
		if err != nil {
			t.Fatal(err)
		}
		sc := opts.StorageConfig
		if sc.Prefix != tc.base || opts.ResourcePrefix != tc.key || sc.Transport.ServerList[0] != tc.endpoint {
			t.Fatalf("unexpected options: %+v %+v", opts, sc)
		}
		data, err := runtime.Encode(sc.Codec, &metav1.PartialObjectMetadata{})
		if err != nil || !strings.Contains(string(data), records.Group+"/"+tc.version) {
			t.Fatalf("encoded=%s err=%v", data, err)
		}
	}
}

func TestUnhealthyAndClose(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c := configuration("/s2")
	c.Endpoints = []string{"http://" + l.Addr().String()}
	st, err := Open(c)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if err := st.Health(ctx); err == nil {
		t.Fatal("unreachable etcd passed")
	}
	for range 2 {
		if err := st.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Health(context.Background()); err == nil {
		t.Fatal("closed store passed")
	}
	if _, err := st.GetRESTOptions(records, nil); err == nil {
		t.Fatal("closed store returned options")
	}
}
