package contract

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/discovery"
)

func object(name, value string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": resource.GroupVersion().String(), "kind": "Sample", "metadata": map[string]any{"name": name},
		"spec": map[string]any{"value": value}, "status": map[string]any{"observedValue": "forged"},
	}}
}

func values(obj *unstructured.Unstructured) (string, string) {
	value, _, _ := unstructured.NestedString(obj.Object, "spec", "value")
	observed, _, _ := unstructured.NestedString(obj.Object, "status", "observedValue")
	return value, observed
}

func (a *app) converge(t *testing.T, want string) *unstructured.Unstructured {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var last string
	for ctx.Err() == nil {
		obj, err := a.samples.Get(ctx, "probe", metav1.GetOptions{})
		if err != nil {
			last = err.Error()
		} else {
			value, observed := values(obj)
			last = fmt.Sprintf("rv=%s spec=%q status=%q", obj.GetResourceVersion(), value, observed)
			if value == want && observed == want {
				t.Logf("B2 converged %s", last)
				return obj
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("B2 timeout for probe, want %q, last read %s", want, last)
	return nil
}

func (a *app) discover(t *testing.T) {
	t.Helper()
	client, err := discovery.NewDiscoveryClientForConfig(a.cfg)
	if err != nil {
		t.Fatal(err)
	}
	list, err := client.ServerResourcesForGroupVersion(resource.GroupVersion().String())
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]bool{"samples": true, "samples/status": true}
	for _, r := range list.APIResources {
		if r.Namespaced || r.Kind != "Sample" || !expected[r.Name] {
			t.Fatalf("unexpected resource %+v", r)
		}
		delete(expected, r.Name)
	}
	if len(expected) != 0 {
		t.Fatalf("missing resources %v", expected)
	}
	groups, err := client.ServerGroups()
	if err != nil {
		t.Fatal(err)
	}
	if len(groups.Groups) != 1 || groups.Groups[0].Name != resource.Group {
		t.Fatalf("unexpected groups: %+v", groups.Groups)
	}
	t.Log("B1 discovery: only sample.norastack.io/v1alpha1, cluster-scoped samples and samples/status")
}

func (a *app) writes(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(a.dir, "writes"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(strings.Fields(string(data)), ",")
}

// Check exercises the registration supplied by a top-level TestSample.
// The calling package supplies only Run and its own resource implementation.
func Check(t *testing.T, run runner) {
	t.Helper()
	if dir := os.Getenv("SAMPLE_TEST_CHILD"); dir != "" {
		child(t, dir, run)
		return
	}
	ctx := t.Context()
	c := newCluster(t)
	etcd := c.start(t)
	api := c.boot(t)
	api.discover(t)
	s := api.samples
	if _, err := s.Create(ctx, object("bad", ""), metav1.CreateOptions{}); !apierrors.IsInvalid(err) || !strings.Contains(err.Error(), "spec.value") {
		t.Fatalf("invalid create: %v", err)
	}
	created, err := s.Create(ctx, object("probe", "alpha"), metav1.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(created.GetManagedFields()) == 0 {
		t.Fatal("creation missing managed fields")
	}
	if _, status := values(created); status != "" {
		t.Fatalf("status supplied on create: %q", status)
	}
	t.Logf("B1 invalid create=422, create uid=%s rv=%s status cleared, managed fields present", created.GetUID(), created.GetResourceVersion())
	obj := api.converge(t, "alpha")
	if obj.GetAnnotations()["race"] != "won" || !strings.HasPrefix(api.writes(t), "409,200") {
		t.Fatalf("B2 expected real stale write and retry, got %s", api.writes(t))
	}
	t.Logf("B2 controller status PUTs after concurrent patch: %s", api.writes(t))

	bad := obj.DeepCopy()
	bad.Object["spec"] = map[string]any{"value": ""}
	if _, err := s.Update(ctx, bad, metav1.UpdateOptions{}); !apierrors.IsInvalid(err) {
		t.Fatalf("invalid update: %v", err)
	}
	unchanged, err := s.Get(ctx, "probe", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if v, o := values(unchanged); v != "alpha" || o != "alpha" || obj.GetResourceVersion() != unchanged.GetResourceVersion() {
		t.Fatal("invalid write changed stored object")
	}
	t.Logf("B1 invalid update=422, unchanged rv=%s", obj.GetResourceVersion())

	obj.Object["spec"] = map[string]any{"value": "beta"}
	obj.Object["status"] = map[string]any{"observedValue": "forged"}
	updated, err := s.Update(ctx, obj, metav1.UpdateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, observed := values(updated); observed != "alpha" {
		t.Fatalf("status overwritten on spec update: %q", observed)
	}
	obj = api.converge(t, "beta")
	obj.Object["spec"] = map[string]any{"value": "forged"}
	obj, err = s.UpdateStatus(ctx, obj, metav1.UpdateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := values(obj); v != "beta" {
		t.Fatal("status update altered spec")
	}
	before := api.writes(t)
	for i := range 3 {
		patch := fmt.Sprintf(`{"metadata":{"annotations":{"tick":"%d"}}}`, i)
		obj, err = s.Patch(ctx, "probe", types.MergePatchType, []byte(patch), metav1.PatchOptions{})
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	time.Sleep(700 * time.Millisecond)
	stable := api.converge(t, "beta")
	if stable.GetResourceVersion() != obj.GetResourceVersion() || api.writes(t) != before {
		t.Fatalf("B2 extra writes: %s -> %s", before, api.writes(t))
	}
	t.Logf("B2 three metadata changes, no extra status writes, PUTs=%s stable rv=%s", before, stable.GetResourceVersion())
	api.shutdown(t)
	etcd.stop(t)
	t.Log("B1 restarting etcd with same data directory and a fresh API + Manager process")
	etcd = c.start(t)
	api = c.boot(t)
	read, err := api.samples.Get(ctx, "probe", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if v, o := values(read); read.GetUID() != created.GetUID() || read.GetResourceVersion() != stable.GetResourceVersion() || v != "beta" || o != "beta" {
		t.Fatalf("B1 lost state across restart: %v", read)
	}
	t.Logf("B1 read back uid=%s rv=%s spec=beta status=beta", read.GetUID(), read.GetResourceVersion())
	if err := api.samples.Delete(ctx, "probe", metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		time.Sleep(100 * time.Millisecond)
		if _, err := api.samples.Get(ctx, "probe", metav1.GetOptions{}); !apierrors.IsNotFound(err) {
			t.Fatalf("B2 object persisted or recreated after delete: %v", err)
		}
	}
	t.Log("B2 deleted, 10 consecutive 404 responses in 1s")
	api.shutdown(t)
	etcd.stop(t)
}
