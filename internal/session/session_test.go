package session

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/labcluster/labcluster/internal/kube"
	"github.com/labcluster/labcluster/internal/labspec"
	"github.com/labcluster/labcluster/internal/simruntime"
)

func TestNodeObjects(t *testing.T) {
	nodes := NodeObjects(labspec.Cluster{Nodes: []labspec.NodeGroup{
		{NamePrefix: "gpu-node", Count: 3, CPU: "8", Memory: "32Gi", GPUs: 2, GPUProduct: "NVIDIA-L4"},
		{NamePrefix: "cpu-node", Count: 1, CPU: "4", Memory: "16Gi"},
	}})
	if len(nodes) != 4 || nodes[0].GetName() != "gpu-node-a" || nodes[3].GetName() != "cpu-node" {
		t.Fatalf("unexpected names: %v %v", nodes[0].GetName(), nodes[3].GetName())
	}
	l := nodes[0].GetLabels()
	if l["nvidia.com/gpu.product"] != "NVIDIA-L4" || l["nvidia.com/gpu.present"] != "true" {
		t.Fatalf("missing GFD labels: %v", l)
	}
	alloc := nodes[0].Object["status"].(map[string]any)["allocatable"].(map[string]any)
	if alloc["nvidia.com/gpu"] != "2" {
		t.Fatalf("allocatable gpu = %v", alloc["nvidia.com/gpu"])
	}
	if _, has := nodes[3].Object["status"].(map[string]any)["allocatable"].(map[string]any)["nvidia.com/gpu"]; has {
		t.Fatal("cpu node advertises GPUs")
	}
	if nodes[0].GetAnnotations()["kwok.x-k8s.io/node"] != "fake" {
		t.Fatal("node not managed by kwok")
	}
}

func TestEmbeddedStages(t *testing.T) {
	objs, err := kube.DecodeManifests(bytes.NewReader(simruntime.Stages))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, o := range objs {
		if o.GetKind() != "Stage" {
			t.Fatalf("unexpected kind %s", o.GetKind())
		}
		names[o.GetName()] = true
	}
	for _, want := range []string{"node-initialize", "pod-ready", "pod-delete", "labcluster-pod-crash", "labcluster-pod-crash-restart"} {
		if !names[want] {
			t.Errorf("missing stage %s", want)
		}
	}
	if !strings.Contains(string(simruntime.Stages), "requires-env") {
		t.Error("pod-ready is not gated on the requires-env annotation")
	}
}

func TestGuardrails(t *testing.T) {
	objs := HostObjects("abc", "prianshu", "gpu-pod-pending", DefaultGuardrails())
	kinds := map[string]int{}
	for _, o := range objs {
		kinds[o.GetKind()]++
		if o.GetKind() != "Namespace" && o.GetNamespace() != "lab-abc" {
			t.Errorf("%s in wrong namespace %q", o.GetKind(), o.GetNamespace())
		}
	}
	if kinds["NetworkPolicy"] != 3 || kinds["ResourceQuota"] != 1 || kinds["LimitRange"] != 1 {
		t.Fatalf("guardrail objects: %v", kinds)
	}
	ns := objs[0]
	if ns.GetLabels()["pod-security.kubernetes.io/enforce"] != "restricted" {
		t.Fatal("namespace is not Pod Security restricted")
	}
	hard := objs[1].Object["spec"].(map[string]any)["hard"].(map[string]any)
	if hard["services.loadbalancers"] != "0" || hard["services.nodeports"] != "0" || hard["limits.cpu"] != "2" || hard["limits.memory"] != "3Gi" {
		t.Fatalf("quota: %v", hard)
	}
}

func TestCRILog(t *testing.T) {
	out := string(toCRILog([]byte("a\n\nb\n"), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)))
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "2026-01-01T00:00:00Z stderr F a") {
		t.Fatalf("got %q", out)
	}
}

func TestRewriteServer(t *testing.T) {
	in := []byte(`apiVersion: v1
kind: Config
clusters:
- name: kwok-session
  cluster: {server: "https://127.0.0.1:6443", certificate-authority: /work/ca.crt}
contexts:
- name: kwok-session
  context: {cluster: kwok-session, user: admin}
current-context: kwok-session
users:
- name: admin
  user: {token: x}
`)
	out, err := RewriteServer(in, "https://control-plane.lab-x.svc:6443")
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.Contains(s, "server: https://control-plane.lab-x.svc:6443") || !strings.Contains(s, "tls-server-name: localhost") {
		t.Fatalf("rewritten kubeconfig:\n%s", s)
	}
}

func TestControlPlaneObjects(t *testing.T) {
	objs := ControlPlaneObjects("lab-x", "ghcr.io/example/labcluster:1", "gpu-pod-pending", "secret-token")
	if len(objs) != 3 || objs[0].GetKind() != "Secret" || objs[1].GetKind() != "Pod" || objs[2].GetKind() != "Service" {
		t.Fatalf("objects: %v", objs)
	}
	pod := objs[1].Object["spec"].(map[string]any)
	if pod["automountServiceAccountToken"] != false {
		t.Fatal("control plane must not get a host service account token")
	}
	c := pod["containers"].([]any)[0].(map[string]any)
	for _, a := range c["args"].([]any) {
		if strings.Contains(a.(string), "secret-token") {
			t.Fatal("bootstrap token must come from the Secret, not the pod spec")
		}
	}
}
