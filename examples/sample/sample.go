// Package sample is an independent, hand-wired consumer.
package sample

import (
	"context"

	"github.com/norastack/controlplane/apiserver"
	"github.com/norastack/controlplane/manager"
	"github.com/norastack/controlplane/storage"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/runtime/serializer"
	"k8s.io/apimachinery/pkg/util/validation/field"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type Sample struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              Spec   `json:"spec"`
	Status            Status `json:"status,omitempty"`
}
type Spec struct {
	Value string `json:"value"`
}
type Status struct {
	ObservedValue string `json:"observedValue,omitempty"`
}
type SampleList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Sample `json:"items"`
}

func (s *Sample) DeepCopyObject() runtime.Object {
	if s == nil {
		return nil
	}
	out := *s
	s.ObjectMeta.DeepCopyInto(&out.ObjectMeta)
	return &out
}
func (s *SampleList) DeepCopyObject() runtime.Object {
	if s == nil {
		return nil
	}
	out := *s
	s.ListMeta.DeepCopyInto(&out.ListMeta)
	if s.Items != nil {
		out.Items = make([]Sample, len(s.Items))
		for i := range s.Items {
			out.Items[i] = *s.Items[i].DeepCopyObject().(*Sample)
		}
	}
	return &out
}

func prepare(obj, old runtime.Object) {
	s := obj.(*Sample)
	s.Status = Status{}
	if old != nil {
		s.Status = old.(*Sample).Status
	}
}
func prepareStatus(obj, old runtime.Object) {
	s := obj.(*Sample)
	status, rv := s.Status, s.ResourceVersion
	*s = *old.DeepCopyObject().(*Sample)
	s.Status, s.ResourceVersion = status, rv
}
func validate(obj runtime.Object) field.ErrorList {
	if obj.(*Sample).Spec.Value == "" {
		return field.ErrorList{field.Required(field.NewPath("spec", "value"), "supply a non-empty value")}
	}
	return nil
}

type Reconciler struct{ client.Client }

func (r *Reconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	s := &Sample{}
	if err := r.Get(ctx, req.NamespacedName, s); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if s.Status.ObservedValue == s.Spec.Value {
		return ctrl.Result{}, nil
	}
	s.Status.ObservedValue = s.Spec.Value
	return ctrl.Result{}, r.Status().Update(ctx, s)
}
func Run(ctx context.Context, endpoint string, ready func(*rest.Config)) error {
	scheme := apiserver.NewScheme()
	AddToScheme(scheme)
	scheme.AddKnownTypes(schema.GroupVersion{Group: GV.Group, Version: runtime.APIVersionInternal},
		&Sample{}, &SampleList{})
	clients := runtime.NewScheme()
	AddToScheme(clients)
	return apiserver.Run(ctx, apiserver.Config{
		Storage: storage.Config{
			Endpoints: []string{endpoint}, Prefix: "/registry/s2",
			Scheme: scheme, Codecs: serializer.NewCodecFactory(scheme),
		},
		OnReady: func(ctx context.Context, cfg *rest.Config) error {
			if ready != nil {
				ready(cfg)
			}
			return manager.Run(ctx, cfg, ctrl.Options{Scheme: clients}, Controller())
		},
	}, Group())
}

var GV = schema.GroupVersion{Group: "sample.norastack.io", Version: "v1alpha1"}

func AddToScheme(s *runtime.Scheme) {
	s.AddKnownTypes(GV, &Sample{}, &SampleList{})
	metav1.AddToGroupVersion(s, GV)
}

func Group() apiserver.Group {
	return apiserver.Group{Version: GV, Resources: []apiserver.Resource{{
		Kind: "Sample", Plural: "samples", Singular: "sample",
		Prepare: prepare, PrepareStatus: prepareStatus, Validate: validate,
	}}}
}

func Controller() manager.Controller {
	return manager.Controller{Name: "sample", Setup: func(m ctrl.Manager) error {
		return ctrl.NewControllerManagedBy(m).For(&Sample{}).Complete(&Reconciler{Client: m.GetClient()})
	}}
}
