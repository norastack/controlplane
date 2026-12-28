// Package apiserver serves explicitly registered groups on a private HTTPS
// listener. It is intended for local control planes with a loopback client.
package apiserver

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/norastack/controlplane/storage"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/apiserver/pkg/authentication/authenticator"
	"k8s.io/apiserver/pkg/authentication/user"
	"k8s.io/apiserver/pkg/authorization/authorizerfactory"
	"k8s.io/apiserver/pkg/endpoints/openapi"
	registryrest "k8s.io/apiserver/pkg/registry/rest"
	"k8s.io/apiserver/pkg/server"
	"k8s.io/apiserver/pkg/server/dynamiccertificates"
	"k8s.io/apiserver/pkg/server/healthz"
	"k8s.io/apiserver/pkg/util/compatibility"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/util/cert"
	"k8s.io/kube-openapi/pkg/common"
	openapiutil "k8s.io/kube-openapi/pkg/util"
	"k8s.io/kube-openapi/pkg/validation/spec"
)

type Config struct {
	Storage storage.Config
	// OnReady receives privileged local credentials. It must honor cancellation.
	OnReady func(context.Context, *rest.Config) error
}

func NewScheme() *runtime.Scheme {
	s := runtime.NewScheme()
	metav1.AddToGroupVersion(s, metav1.Unversioned)
	return s
}

func configure(cfg storage.Config, store *storage.Store, listener net.Listener, groups []Group) (*server.Config, error) {
	c := server.NewConfig(cfg.Codecs)
	c.EffectiveVersion = compatibility.DefaultBuildEffectiveVersion()
	c.ExternalAddress = listener.Addr().String()
	c.EnableProfiling = false
	c.RESTOptionsGetter = store
	c.AddReadyzChecks(healthz.NamedCheck("etcd", func(r *http.Request) error { return store.Health(r.Context()) }))
	pem, key, err := cert.GenerateSelfSignedCertKey(server.LoopbackClientServerNameOverride, nil, nil)
	if err != nil {
		return nil, err
	}
	pair, err := dynamiccertificates.NewStaticCertKeyContent("loopback", pem, key)
	if err != nil {
		return nil, err
	}
	c.SecureServing = &server.SecureServingInfo{Listener: listener, Cert: pair}
	c.LoopbackClientConfig, err = c.SecureServing.NewLoopbackClientConfig(rand.Text(), pem)
	if err != nil {
		return nil, err
	}
	// Complete adds the generated loopback bearer token to this deny-by-default chain.
	c.Authentication.Authenticator = authenticator.RequestFunc(func(*http.Request) (*authenticator.Response, bool, error) { return nil, false, nil })
	c.Authorization.Authorizer = authorizerfactory.NewPrivilegedGroups(user.SystemPrivilegedGroup)

	// Keep business validation in the supplied strategies. Use an unstructured
	// object model for managed fields until consumers supply structural schemas.
	definitions := map[string]common.OpenAPIDefinition{}
	namer := openapi.NewDefinitionNamer(cfg.Scheme)
	for _, g := range groups {
		for _, r := range g.Resources {
			obj, err := cfg.Scheme.New(g.Version.WithKind(r.Kind))
			if err != nil {
				return nil, err
			}
			// Non-generated objects have Go canonical names on the API path,
			// while the scheme indexes the REST-friendly definition name.
			name, err := cfg.Scheme.ToOpenAPIDefinitionName(g.Version.WithKind(r.Kind))
			if err != nil {
				return nil, err
			}
			_, extensions := namer.GetDefinitionName(name)
			model := spec.Schema{SchemaProps: spec.SchemaProps{Type: []string{"object"}}}
			model.Extensions = extensions
			model.AddExtension("x-kubernetes-preserve-unknown-fields", true)
			definitions[openapiutil.GetCanonicalTypeName(obj)] = common.OpenAPIDefinition{Schema: model}
		}
	}
	c.OpenAPIV3Config = server.DefaultOpenAPIV3Config(func(common.ReferenceCallback) map[string]common.OpenAPIDefinition { return definitions }, namer)
	c.SkipOpenAPIInstallation = true
	return c, nil
}

func install(api *server.GenericAPIServer, c storage.Config, store *storage.Store, groups []Group) error {
	for _, g := range groups {
		gv := g.Version
		info := server.NewDefaultAPIGroupInfo(gv.Group, c.Scheme, runtime.NewParameterCodec(c.Scheme), c.Codecs)
		info.PrioritizedVersions = []schema.GroupVersion{gv}
		stores := map[string]registryrest.Storage{}
		info.VersionedResourcesStorageMap[gv.Version] = stores
		for _, r := range g.Resources {
			if err := r.install(c.Scheme, gv, store, stores); err != nil {
				for _, s := range stores {
					s.Destroy()
				}
				return err
			}
		}
		if err := api.InstallAPIGroup(&info); err != nil {
			for _, s := range stores {
				s.Destroy()
			}
			return fmt.Errorf("install API group %s: %w", gv, err)
		}
	}
	return nil
}

func ready(ctx context.Context, cfg *rest.Config) error {
	client, err := rest.HTTPClientFor(cfg)
	if err != nil {
		return err
	}
	defer client.CloseIdleConnections()
	var last error
	err = wait.PollUntilContextTimeout(ctx, 100*time.Millisecond, 15*time.Second, true, func(ctx context.Context) (bool, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.Host+"/readyz", nil)
		if err != nil {
			return false, err
		}
		resp, err := client.Do(req)
		if err != nil {
			last = err
			return false, nil
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		if resp.StatusCode != http.StatusOK {
			last = fmt.Errorf("%s: %s", resp.Status, body)
			return false, nil
		}
		return true, nil
	})
	if err != nil {
		return fmt.Errorf("waiting for /readyz (%v): %w", last, err)
	}
	return nil
}

// Run holds the listener and storage until both the server and callback exit.
func Run(ctx context.Context, cfg Config, groups ...Group) (result error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validate(cfg.Storage.Scheme, groups); err != nil {
		return err
	}
	store, err := storage.Open(cfg.Storage)
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, store.Close()) }()
	if err := store.Health(ctx); err != nil {
		return err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	c, err := configure(cfg.Storage, store, listener, groups)
	if err != nil {
		return fmt.Errorf("configure API: %w", err)
	}
	api, err := c.Complete(nil).New("controlplane", server.NewEmptyDelegate())
	if err != nil {
		return err
	}
	if err := install(api, cfg.Storage, store, groups); err != nil {
		api.Destroy()
		return err
	}
	if err := ctx.Err(); err != nil {
		api.Destroy()
		return err
	}
	prepared := api.PrepareRun()
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		defer cancel()
		done <- prepared.RunWithContext(runCtx)
	}()
	cfgClient := rest.CopyConfig(c.LoopbackClientConfig)
	err = ready(runCtx, cfgClient)
	if err == nil && cfg.OnReady != nil {
		err = cfg.OnReady(runCtx, cfgClient)
	} else if err == nil {
		<-runCtx.Done()
	}
	cancel()
	if ctx.Err() != nil && errors.Is(err, context.Canceled) {
		err = nil
	}
	return errors.Join(err, <-done)
}
