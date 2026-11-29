package grader

import (
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/labcluster/labcluster/internal/labspec"
)

func deploy() *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"spec": map[string]any{"replicas": int64(1), "template": map[string]any{"spec": map[string]any{"containers": []any{
			map[string]any{"name": "vllm", "image": "vllm/vllm-openai:v0.11.0",
				"resources": map[string]any{"limits": map[string]any{"nvidia.com/gpu": "2", "memory": "16Gi"}},
				"env": []any{
					map[string]any{"name": "LOG_LEVEL", "value": "info"},
					map[string]any{"name": "DATABASE_URL", "valueFrom": map[string]any{"secretKeyRef": map[string]any{"name": "orders-db", "key": "url"}}},
				}},
		}}}},
		"status": map[string]any{"availableReplicas": int64(2)},
	}}
}

func TestEvalPath(t *testing.T) {
	gpu := `{.spec.template.spec.containers[0].resources.limits.nvidia\.com/gpu}`
	env := `{.spec.template.spec.containers[0].env[?(@.name=="DATABASE_URL")]`
	cases := []struct {
		name string
		k    labspec.KubeCheck
		want bool
	}{
		{"equals int", labspec.KubeCheck{JSONPath: "{.spec.replicas}", Op: "equals", Value: "1"}, true},
		{"equals without braces", labspec.KubeCheck{JSONPath: ".status.availableReplicas", Op: "equals", Value: "2"}, true},
		{"equals wrong", labspec.KubeCheck{JSONPath: "{.spec.replicas}", Op: "equals", Value: "3"}, false},
		{"literal text between expressions", labspec.KubeCheck{JSONPath: env + `.valueFrom.secretKeyRef.name}/` + env + `.valueFrom.secretKeyRef.key}`, Op: "equals", Value: "orders-db/url"}, true},
		{"notExists plaintext value", labspec.KubeCheck{JSONPath: env + `.value}`, Op: "notExists"}, true},
		{"exists", labspec.KubeCheck{JSONPath: env + `.valueFrom}`, Op: "exists"}, true},
		{"lte quantity", labspec.KubeCheck{JSONPath: gpu, Op: "lte", Value: "2"}, true},
		{"lte too low", labspec.KubeCheck{JSONPath: gpu, Op: "lte", Value: "1"}, false},
		{"gte memory units", labspec.KubeCheck{JSONPath: `{.spec.template.spec.containers[0].resources.limits.memory}`, Op: "gte", Value: "8Gi"}, true},
		{"contains element", labspec.KubeCheck{JSONPath: `{.spec.template.spec.containers[0].env[*].name}`, Op: "contains", Value: "DATABASE_URL"}, true},
		{"contains is not prefix match", labspec.KubeCheck{JSONPath: `{.spec.template.spec.containers[0].env[*].name}`, Op: "contains", Value: "DATABASE"}, false},
		{"missing key is notExists", labspec.KubeCheck{JSONPath: `{.spec.strategy.type}`, Op: "notExists"}, true},
		{"missing key is not equal", labspec.KubeCheck{JSONPath: `{.spec.strategy.type}`, Op: "equals", Value: "Recreate"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, msg := evalPath(deploy(), &c.k)
			if got != c.want {
				t.Fatalf("got %v (%s), want %v", got, msg, c.want)
			}
		})
	}
}
