package apiserver

import (
	"context"
	"errors"
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/apimachinery/pkg/util/validation/field"
	"k8s.io/apiserver/pkg/registry/generic"
	"k8s.io/apiserver/pkg/registry/generic/registry"
	"k8s.io/apiserver/pkg/registry/rest"
	"k8s.io/apiserver/pkg/storage/names"
)

type Group struct {
	Version   schema.GroupVersion
	Resources []Resource
}

// Resource describes a single-version REST resource. Prepare receives nil
// for old on create. PrepareStatus must preserve all non-status fields.
type Resource struct {
	Kind, Plural, Singular string
	Namespaced             bool
	Prepare, PrepareStatus func(obj, old runtime.Object)
	Validate               func(runtime.Object) field.ErrorList
}

func validate(s *runtime.Scheme, groups []Group) error {
	if len(groups) == 0 {
		return errors.New("apiserver: no API group registered")
	}
	if s == nil {
		return errors.New("apiserver: scheme is required")
	}
	seen := map[string]bool{}
	for _, g := range groups {
		gv := g.Version
		if len(validation.IsDNS1123Subdomain(gv.Group)) != 0 || len(validation.IsDNS1035Label(gv.Version)) != 0 || len(g.Resources) == 0 {
			return fmt.Errorf("invalid or empty API group %q", gv)
		}
		if seen[gv.Group] {
			return fmt.Errorf("duplicate API group %s", gv.Group)
		}
		seen[gv.Group] = true
		resources := map[string]bool{}
		for _, r := range g.Resources {
			if len(validation.IsDNS1035Label(r.Plural)) != 0 || len(validation.IsDNS1035Label(r.Singular)) != 0 || r.Kind == "" {
				return fmt.Errorf("invalid resource in %s: %q", gv, r.Plural)
			}
			if resources[r.Plural] {
				return fmt.Errorf("duplicate resource %s/%s", gv, r.Plural)
			}
			resources[r.Plural] = true
			if r.PrepareStatus != nil && r.Prepare == nil {
				return fmt.Errorf("%s: status resource also requires main write preparation", r.Plural)
			}
			for _, v := range []string{gv.Version, runtime.APIVersionInternal} {
				for _, kind := range []string{r.Kind, r.Kind + "List"} {
					gvk := schema.GroupVersionKind{Group: gv.Group, Version: v, Kind: kind}
					if !s.Recognizes(gvk) {
						return fmt.Errorf("scheme missing %s", gvk)
					}
				}
			}
		}
	}
	return nil
}

type strategy struct {
	runtime.ObjectTyper
	names.NameGenerator
	resource Resource
}

func (s strategy) NamespaceScoped() bool                                     { return s.resource.Namespaced }
func (s strategy) AllowCreateOnUpdate(context.Context) bool                  { return false }
func (s strategy) AllowUnconditionalUpdate(context.Context) bool             { return false }
func (s strategy) Canonicalize(runtime.Object)                               {}
func (s strategy) WarningsOnCreate(context.Context, runtime.Object) []string { return nil }
func (s strategy) WarningsOnUpdate(context.Context, runtime.Object, runtime.Object) []string {
	return nil
}
func (s strategy) PrepareForCreate(ctx context.Context, obj runtime.Object) {
	s.PrepareForUpdate(ctx, obj, nil)
}
func (s strategy) PrepareForUpdate(_ context.Context, obj, old runtime.Object) {
	if s.resource.Prepare != nil {
		s.resource.Prepare(obj, old)
	}
}
func (s strategy) Validate(_ context.Context, obj runtime.Object) field.ErrorList {
	if s.resource.Validate != nil {
		return s.resource.Validate(obj)
	}
	return nil
}
func (s strategy) ValidateUpdate(ctx context.Context, obj, _ runtime.Object) field.ErrorList {
	return s.Validate(ctx, obj)
}

// Expose only get/update/patch. The parent owns the shared store.
type statusREST struct {
	rest.Getter
	store *registry.Store
}

func (s *statusREST) New() runtime.Object { return s.store.New() }
func (s *statusREST) Destroy()            {}
func (s *statusREST) Update(ctx context.Context, name string, obj rest.UpdatedObjectInfo, create rest.ValidateObjectFunc, update rest.ValidateObjectUpdateFunc, _ bool, options *metav1.UpdateOptions) (runtime.Object, bool, error) {
	// A status request must never create the parent, including apply patches.
	return s.store.Update(ctx, name, obj, create, update, false, options)
}

func (r Resource) install(s *runtime.Scheme, gv schema.GroupVersion, opts generic.RESTOptionsGetter, stores map[string]rest.Storage) error {
	resource := gv.WithResource(r.Plural).GroupResource()
	internal := schema.GroupVersion{Group: gv.Group, Version: runtime.APIVersionInternal}
	// validate checked both constructors before any resource was installed.
	newObject := func(kind string) func() runtime.Object {
		return func() runtime.Object { obj, _ := s.New(internal.WithKind(kind)); return obj }
	}
	st := strategy{s, names.SimpleNameGenerator, r}
	main := &registry.Store{
		NewFunc: newObject(r.Kind), NewListFunc: newObject(r.Kind + "List"),
		DefaultQualifiedResource: resource, SingularQualifiedResource: gv.WithResource(r.Singular).GroupResource(),
		CreateStrategy: st, UpdateStrategy: st, DeleteStrategy: st, TableConvertor: rest.NewDefaultTableConvertor(resource),
	}
	if err := main.CompleteWithOptions(&generic.StoreOptions{RESTOptions: opts}); err != nil {
		main.Destroy()
		return fmt.Errorf("install %s: %w", resource, err)
	}
	stores[r.Plural] = main
	if r.PrepareStatus != nil {
		status := *main
		st.resource.Prepare = r.PrepareStatus
		status.UpdateStrategy = st
		stores[r.Plural+"/status"] = &statusREST{Getter: &status, store: &status}
	}
	return nil
}
