package session

import (
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// Guardrails are the limits every session namespace gets.
type Guardrails struct {
	CPU            string // ResourceQuota requests+limits, e.g. "2"
	Memory         string // e.g. "3Gi"
	Pods           string
	ControlPlaneNS string // ingress allowed from this namespace (web app terminal proxy, controller)
}

func DefaultGuardrails() Guardrails {
	return Guardrails{CPU: "2", Memory: "3Gi", Pods: "10", ControlPlaneNS: "labcluster-system"}
}

// NamespaceName is the host namespace for a session.
func NamespaceName(sessionName string) string { return "lab-" + sessionName }

// HostObjects returns the namespace and guardrail objects for a session namespace:
// Pod Security "restricted", quota with no LoadBalancers/NodePorts, default limits,
// and default-deny networking with narrow allowances.
func HostObjects(sessionName, owner, lab string, g Guardrails) []*unstructured.Unstructured {
	ns := NamespaceName(sessionName)
	labels := map[string]any{
		"app.kubernetes.io/managed-by":               "labcluster",
		"labcluster.dev/session":                     sessionName,
		"labcluster.dev/lab":                         lab,
		"pod-security.kubernetes.io/enforce":         "restricted",
		"pod-security.kubernetes.io/enforce-version": "latest",
		"pod-security.kubernetes.io/warn":            "restricted",
	}
	obj := func(m map[string]any) *unstructured.Unstructured { return &unstructured.Unstructured{Object: m} }
	md := func(name string) map[string]any {
		return map[string]any{"name": name, "namespace": ns, "labels": map[string]any{"app.kubernetes.io/managed-by": "labcluster"}}
	}
	egress := []any{
		// DNS
		map[string]any{
			"to": []any{map[string]any{"namespaceSelector": map[string]any{"matchLabels": map[string]any{"kubernetes.io/metadata.name": "kube-system"}}}},
			"ports": []any{
				map[string]any{"protocol": "UDP", "port": int64(53)},
				map[string]any{"protocol": "TCP", "port": int64(53)},
			},
		},
		// Within the session namespace: the terminal reaches the session's control plane.
		map[string]any{"to": []any{map[string]any{"podSelector": map[string]any{}}}},
	}
	return []*unstructured.Unstructured{
		obj(map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{
			"name": ns, "labels": labels,
			"annotations": map[string]any{"labcluster.dev/owner": owner},
		}}),
		obj(map[string]any{"apiVersion": "v1", "kind": "ResourceQuota", "metadata": md("session-quota"), "spec": map[string]any{
			"hard": map[string]any{
				"requests.cpu": g.CPU, "limits.cpu": g.CPU,
				"requests.memory": g.Memory, "limits.memory": g.Memory,
				"pods": g.Pods, "services.loadbalancers": "0", "services.nodeports": "0",
				"persistentvolumeclaims": "4", "requests.storage": "5Gi",
			},
		}}),
		obj(map[string]any{"apiVersion": "v1", "kind": "LimitRange", "metadata": md("session-defaults"), "spec": map[string]any{
			"limits": []any{map[string]any{
				"type":           "Container",
				"default":        map[string]any{"cpu": "250m", "memory": "256Mi"},
				"defaultRequest": map[string]any{"cpu": "50m", "memory": "64Mi"},
				"max":            map[string]any{"cpu": g.CPU, "memory": g.Memory},
			}},
		}}),
		obj(map[string]any{"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy", "metadata": md("default-deny"), "spec": map[string]any{
			"podSelector": map[string]any{}, "policyTypes": []any{"Ingress", "Egress"},
		}}),
		obj(map[string]any{"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy", "metadata": md("allow-egress"), "spec": map[string]any{
			"podSelector": map[string]any{}, "policyTypes": []any{"Egress"}, "egress": egress,
		}}),
		obj(map[string]any{"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy", "metadata": md("allow-ingress"), "spec": map[string]any{
			"podSelector": map[string]any{}, "policyTypes": []any{"Ingress"},
			"ingress": []any{
				map[string]any{"from": []any{map[string]any{"podSelector": map[string]any{}}}},
				map[string]any{"from": []any{map[string]any{"namespaceSelector": map[string]any{"matchLabels": map[string]any{"kubernetes.io/metadata.name": g.ControlPlaneNS}}}}},
			},
		}}),
	}
}
