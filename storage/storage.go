// Package storage builds isolated Kubernetes REST storage options and owns
// the health connections for the configured etcd clusters.
package storage

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/runtime/serializer"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/apiserver/pkg/registry/generic"
	serverstorage "k8s.io/apiserver/pkg/server/storage"
	"k8s.io/apiserver/pkg/storage/storagebackend"
)

type Config struct {
	Endpoints []string
	Prefix    string
	Scheme    *runtime.Scheme
	Codecs    serializer.CodecFactory
	MediaType string
	Overrides map[schema.GroupResource]Override
}

type Override struct {
	Prefix    string // relative to the configured root
	Endpoints []string
	Version   string
}

type Store struct {
	factory  *serverstorage.DefaultStorageFactory
	prefixes map[schema.GroupResource]string
	scheme   *runtime.Scheme
	clients  []*clientv3.Client
	mu       sync.RWMutex
	closed   bool
}

func validateEndpoints(endpoints []string) error {
	if len(endpoints) == 0 {
		return errors.New("empty etcd endpoints")
	}
	for i, addr := range endpoints {
		u, err := url.Parse(addr)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return fmt.Errorf("etcd endpoints[%d]: expected http(s)://host:port", i)
		}
		if n, err := strconv.ParseUint(u.Port(), 10, 16); err != nil || n == 0 {
			return fmt.Errorf("etcd endpoints[%d]: invalid port", i)
		}
	}
	return nil
}

func validResource(s *runtime.Scheme, r schema.GroupResource) bool {
	return (r.Group == "" || len(validation.IsDNS1123Subdomain(r.Group)) == 0) && len(validation.IsDNS1035Label(r.Resource)) == 0 && len(s.PrioritizedVersionsForGroup(r.Group)) > 0
}

func newFactory(c Config) (*serverstorage.DefaultStorageFactory, error) {
	if c.Scheme == nil {
		return nil, errors.New("scheme is required")
	}
	if len(c.Codecs.SupportedMediaTypes()) == 0 {
		return nil, errors.New("codecs are required")
	}
	if c.MediaType == "" {
		c.MediaType = runtime.ContentTypeJSON
	}
	if _, ok := runtime.SerializerInfoForMediaType(c.Codecs.SupportedMediaTypes(), c.MediaType); !ok {
		return nil, fmt.Errorf("unsupported storage media type %q", c.MediaType)
	}
	if !path.IsAbs(c.Prefix) || path.Clean(c.Prefix) != c.Prefix || c.Prefix == "/" {
		return nil, fmt.Errorf("invalid storage prefix %q", c.Prefix)
	}
	if err := validateEndpoints(c.Endpoints); err != nil {
		return nil, err
	}
	base := storagebackend.NewDefaultConfig(c.Prefix, nil)
	base.Transport.ServerList = slices.Clone(c.Endpoints)
	// This library must not compact unrelated data in a shared cluster.
	base.CompactionInterval = 0
	enc := serverstorage.NewDefaultResourceEncodingConfig(c.Scheme)
	factory := serverstorage.NewDefaultStorageFactory(*base, c.MediaType, c.Codecs, enc, serverstorage.NewResourceConfig(), nil)
	for r, o := range c.Overrides {
		if !validResource(c.Scheme, r) {
			return nil, fmt.Errorf("invalid resource override %q", r)
		}
		if o.Prefix != "" {
			if path.IsAbs(o.Prefix) || path.Clean(o.Prefix) != o.Prefix || o.Prefix == "." || o.Prefix == ".." || strings.HasPrefix(o.Prefix, "../") {
				return nil, fmt.Errorf("override %s: invalid prefix %q", r, o.Prefix)
			}
		}
		if o.Endpoints != nil {
			if err := validateEndpoints(o.Endpoints); err != nil {
				return nil, fmt.Errorf("override %s: %w", r, err)
			}
			factory.SetEtcdLocation(r, slices.Clone(o.Endpoints))
		}
		if o.Version != "" {
			gv := schema.GroupVersion{Group: r.Group, Version: o.Version}
			if o.Version == runtime.APIVersionInternal || !c.Scheme.IsVersionRegistered(gv) {
				return nil, fmt.Errorf("override %s: unknown version %s", r, gv)
			}
			enc.SetResourceEncoding(r, gv, schema.GroupVersion{Group: r.Group, Version: runtime.APIVersionInternal})
		}
	}
	return factory, nil
}

// Open validates configuration without requiring a live cluster. Call Health
// before creating REST stores. The caller owns the Scheme and must freeze it.
func Open(c Config) (*Store, error) {
	f, err := newFactory(c)
	if err != nil {
		return nil, err
	}
	s := &Store{factory: f, scheme: c.Scheme, prefixes: make(map[schema.GroupResource]string)}
	for r, o := range c.Overrides {
		if o.Prefix != "" {
			s.prefixes[r] = o.Prefix
		}
	}
	for _, cfg := range f.Configs() {
		client, err := clientv3.New(clientv3.Config{Endpoints: cfg.Transport.ServerList, DialTimeout: 2 * time.Second})
		if err != nil {
			s.Close()
			return nil, fmt.Errorf("etcd client: %w", err)
		}
		s.clients = append(s.clients, client)
	}
	return s, nil
}

func (s *Store) Health(ctx context.Context) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return errors.New("etcd store closed")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	for _, c := range s.clients {
		if _, err := c.Get(ctx, path.Join(s.factory.StorageConfig.Prefix, "health")); err != nil {
			return fmt.Errorf("etcd health %v: %w", c.Endpoints(), err)
		}
	}
	return nil
}

// GetRESTOptions returns configuration for a registry.Store. Each registry
// owns its data connection and must call Destroy when it stops serving.
func (s *Store) GetRESTOptions(r schema.GroupResource, obj runtime.Object) (generic.RESTOptions, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return generic.RESTOptions{}, errors.New("etcd store closed")
	}
	if !validResource(s.scheme, r) {
		return generic.RESTOptions{}, fmt.Errorf("invalid or unregistered resource %s", r)
	}
	cfg, err := s.factory.NewConfig(r, obj)
	if err != nil {
		return generic.RESTOptions{}, fmt.Errorf("storage for %s: %w", r, err)
	}
	prefix := s.prefixes[r]
	if prefix == "" {
		prefix = path.Join(r.Group, r.Resource)
	}
	return generic.RESTOptions{StorageConfig: cfg, ResourcePrefix: prefix, Decorator: generic.UndecoratedStorage, DeleteCollectionWorkers: 1}, nil
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	var errs []error
	for _, c := range s.clients {
		errs = append(errs, c.Close())
	}
	return errors.Join(errs...)
}
