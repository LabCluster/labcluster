// Package kube holds small client helpers shared by the controller, grader and CLI.
package kube

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/discovery/cached/memory"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/restmapper"
	"k8s.io/client-go/tools/clientcmd"
)

// Clients bundles what most callers need for one cluster.
type Clients struct {
	Config     *rest.Config
	Kube       kubernetes.Interface
	Dynamic    dynamic.Interface
	Mapper     meta.ResettableRESTMapper
	Kubeconfig []byte
}

// FromKubeconfig builds clients from kubeconfig bytes.
func FromKubeconfig(kc []byte) (*Clients, error) {
	cfg, err := clientcmd.RESTConfigFromKubeConfig(kc)
	if err != nil {
		return nil, err
	}
	c, err := FromConfig(cfg)
	if err != nil {
		return nil, err
	}
	c.Kubeconfig = kc
	return c, nil
}

// FromConfig builds clients from a rest.Config.
func FromConfig(cfg *rest.Config) (*Clients, error) {
	cfg = rest.CopyConfig(cfg)
	cfg.QPS, cfg.Burst = 50, 100
	kc, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	dc, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	disc, err := discovery.NewDiscoveryClientForConfig(cfg)
	if err != nil {
		return nil, err
	}
	mapper := restmapper.NewDeferredDiscoveryRESTMapper(memory.NewMemCacheClient(disc))
	return &Clients{Config: cfg, Kube: kc, Dynamic: dc, Mapper: mapper}, nil
}

// LoadDefault loads KUBECONFIG / ~/.kube/config, or in-cluster config.
func LoadDefault(path string) (*rest.Config, error) {
	if path != "" {
		return clientcmd.BuildConfigFromFlags("", path)
	}
	if os.Getenv("KUBERNETES_SERVICE_HOST") != "" && os.Getenv("KUBECONFIG") == "" {
		return rest.InClusterConfig()
	}
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	return clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, &clientcmd.ConfigOverrides{}).ClientConfig()
}

// DecodeManifests splits multi-document YAML into objects, skipping empty documents.
func DecodeManifests(r io.Reader) ([]*unstructured.Unstructured, error) {
	dec := utilyaml.NewYAMLOrJSONDecoder(r, 4096)
	var out []*unstructured.Unstructured
	for {
		var m map[string]any
		if err := dec.Decode(&m); err != nil {
			if errors.Is(err, io.EOF) {
				return out, nil
			}
			return nil, err
		}
		if len(m) == 0 {
			continue
		}
		u := &unstructured.Unstructured{Object: m}
		if u.GetKind() == "" || u.GetAPIVersion() == "" {
			return nil, fmt.Errorf("manifest without apiVersion/kind: %v", m)
		}
		if u.GetKind() == "List" {
			items, _, _ := unstructured.NestedSlice(m, "items")
			for _, it := range items {
				if im, ok := it.(map[string]any); ok {
					out = append(out, &unstructured.Unstructured{Object: im})
				}
			}
			continue
		}
		out = append(out, u)
	}
}

// applyOrder puts cluster-scoped prerequisites first so dependents resolve.
var applyOrder = map[string]int{
	"CustomResourceDefinition": 0, "Namespace": 1, "PriorityClass": 2, "StorageClass": 2,
	"ResourceQuota": 3, "LimitRange": 3, "ServiceAccount": 4, "Secret": 4, "ConfigMap": 4,
	"ClusterRole": 5, "ClusterRoleBinding": 5, "Role": 5, "RoleBinding": 5,
	"Node": 6, "Service": 7,
}

func orderOf(kind string) int {
	if v, ok := applyOrder[kind]; ok {
		return v
	}
	return 10
}

// Apply server-side-applies objects in dependency order, retrying briefly so CRDs
// and namespaces created earlier in the same batch become discoverable.
func (c *Clients) Apply(ctx context.Context, objs []*unstructured.Unstructured, fieldManager string) error {
	sorted := append([]*unstructured.Unstructured(nil), objs...)
	sort.SliceStable(sorted, func(i, j int) bool { return orderOf(sorted[i].GetKind()) < orderOf(sorted[j].GetKind()) })
	for _, o := range sorted {
		var err error
		for attempt := 0; attempt < 20; attempt++ {
			if err = c.applyOne(ctx, o, fieldManager); err == nil {
				break
			}
			if meta.IsNoMatchError(err) || apierrors.IsNotFound(err) {
				c.Mapper.Reset()
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(250 * time.Millisecond):
				}
				continue
			}
			break
		}
		if err != nil {
			return fmt.Errorf("apply %s %s/%s: %w", o.GetKind(), o.GetNamespace(), o.GetName(), err)
		}
	}
	return nil
}

func (c *Clients) resource(gvk schema.GroupVersionKind, ns string) (dynamic.ResourceInterface, bool, error) {
	m, err := c.Mapper.RESTMapping(gvk.GroupKind(), gvk.Version)
	if err != nil {
		return nil, false, err
	}
	if m.Scope.Name() == meta.RESTScopeNameNamespace {
		if ns == "" {
			ns = "default"
		}
		return c.Dynamic.Resource(m.Resource).Namespace(ns), true, nil
	}
	return c.Dynamic.Resource(m.Resource), false, nil
}

func (c *Clients) applyOne(ctx context.Context, o *unstructured.Unstructured, fieldManager string) error {
	ri, _, err := c.resource(o.GroupVersionKind(), o.GetNamespace())
	if err != nil {
		return err
	}
	body, err := o.MarshalJSON()
	if err != nil {
		return err
	}
	force := true
	applied, err := ri.Patch(ctx, o.GetName(), types.ApplyPatchType, body, metav1.PatchOptions{FieldManager: fieldManager, Force: &force})
	if err != nil {
		return err
	}
	// Nodes (and other objects) carry status the lab author set, e.g.
	// GPU capacity. Apply it through the status subresource as well.
	if st, ok := o.Object["status"]; ok && st != nil {
		statusObj := &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": o.GetAPIVersion(), "kind": o.GetKind(),
			"metadata": map[string]any{"name": o.GetName(), "namespace": o.GetNamespace()},
			"status":   st,
		}}
		sb, _ := statusObj.MarshalJSON()
		if _, err := ri.Patch(ctx, applied.GetName(), types.ApplyPatchType, sb, metav1.PatchOptions{FieldManager: fieldManager, Force: &force}, "status"); err != nil {
			return fmt.Errorf("status: %w", err)
		}
	}
	return nil
}

// DryRunApply asks the API server to validate and admit objects without persisting
// them (server-side apply with dryRun=All).
func (c *Clients) DryRunApply(ctx context.Context, objs []*unstructured.Unstructured, fieldManager string) error {
	force := true
	for _, o := range objs {
		ri, _, err := c.resource(o.GroupVersionKind(), o.GetNamespace())
		if err != nil {
			return err
		}
		body, err := o.MarshalJSON()
		if err != nil {
			return err
		}
		if _, err := ri.Patch(ctx, o.GetName(), types.ApplyPatchType, body, metav1.PatchOptions{
			FieldManager: fieldManager, Force: &force, DryRun: []string{metav1.DryRunAll}}); err != nil {
			return fmt.Errorf("%s %s: %w", o.GetKind(), o.GetName(), err)
		}
	}
	return nil
}

// ApplyFiles reads and applies manifest files in the order given.
func (c *Clients) ApplyFiles(ctx context.Context, paths []string, fieldManager string) error {
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		objs, err := DecodeManifests(bytes.NewReader(b))
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		if err := c.Apply(ctx, objs, fieldManager); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
	}
	return nil
}

// List returns objects of a kind, by name or label selector.
func (c *Clients) List(ctx context.Context, apiVersion, kind, ns, name, selector string) ([]unstructured.Unstructured, error) {
	gv, err := schema.ParseGroupVersion(apiVersion)
	if err != nil {
		return nil, err
	}
	ri, _, err := c.resource(gv.WithKind(kind), ns)
	if err != nil {
		return nil, err
	}
	if name != "" {
		o, err := ri.Get(ctx, name, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return []unstructured.Unstructured{*o}, nil
	}
	l, err := ri.List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return nil, err
	}
	return l.Items, nil
}

// WaitReady polls /readyz until the API server answers or ctx ends.
func (c *Clients) WaitReady(ctx context.Context) error {
	for {
		b, err := c.Kube.Discovery().RESTClient().Get().AbsPath("/readyz").DoRaw(ctx)
		if err == nil && strings.TrimSpace(string(b)) == "ok" {
			return nil
		}
		select {
		case <-ctx.Done():
			if err == nil {
				err = errors.New(string(b))
			}
			return fmt.Errorf("api server not ready: %w", err)
		case <-time.After(200 * time.Millisecond):
		}
	}
}
