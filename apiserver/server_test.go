package apiserver

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/norastack/controlplane/storage"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/runtime/serializer"
)

func fixture() (Config, Group) {
	s := NewScheme()
	gv := schema.GroupVersion{Group: "test.local", Version: "v1"}
	for _, v := range []string{"v1", runtime.APIVersionInternal} {
		s.AddKnownTypes(schema.GroupVersion{Group: gv.Group, Version: v}, &metav1.PartialObjectMetadata{}, &metav1.PartialObjectMetadataList{})
	}
	metav1.AddToGroupVersion(s, gv)
	return Config{Storage: storage.Config{Scheme: s, Codecs: serializer.NewCodecFactory(s), Prefix: "/test"}}, Group{Version: gv, Resources: []Resource{{Kind: "PartialObjectMetadata", Plural: "items", Singular: "item"}}}
}

func TestRegistrationErrors(t *testing.T) {
	c, g := fixture()
	bad := g
	bad.Resources = []Resource{{Kind: "Missing", Plural: "items", Singular: "item"}}
	for name, groups := range map[string][]Group{"no API group": nil, "invalid": {{}}, "duplicate": {g, g}, "scheme missing": {bad}} {
		if err := Run(t.Context(), c, groups...); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestInterruptedStartup(t *testing.T) {
	c, g := fixture()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c.Storage.Endpoints = []string{"http://" + l.Addr().String()}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		conn, err := l.Accept()
		if err == nil {
			cancel()
			conn.Close()
		}
	}()
	deadline, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	if err := Run(deadline, c, g); !errors.Is(err, context.Canceled) {
		t.Fatalf("interrupted startup: %v", err)
	}
	if err := Run(ctx, c, g); !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-canceled: %v", err)
	}
}
