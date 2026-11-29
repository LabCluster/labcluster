package session

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/labcluster/labcluster/internal/kube"
	"github.com/labcluster/labcluster/internal/labspec"
)

// PodLogDir is where the session host in a control-plane pod writes served logs.
const PodLogDir = "/work/logs"

// PodProvider runs each session's control plane in a pod in the session's own
// namespace (`labcluster session-host`), so sessions share nothing but the host
// cluster. The session namespace's NetworkPolicies let the learner's terminal and the
// platform's controller reach it, and nothing else.
type PodProvider struct {
	Host  *kube.Clients
	Image string // platform image: carries the labs, kwokctl and the control-plane binaries
	// BootstrapURL overrides where the kubeconfig is fetched from (tests only).
	BootstrapURL func(namespace string) string
}

func (p *PodProvider) Name() string { return "pod" }

func (p *PodProvider) Create(ctx context.Context, session string, lab *labspec.Lab) ([]byte, error) {
	ns := NamespaceName(session)
	token := randHex(24)
	if err := p.Host.Apply(ctx, ControlPlaneObjects(ns, p.Image, lab.ID, token), "labcluster-controller"); err != nil {
		return nil, err
	}
	url := fmt.Sprintf("http://control-plane.%s.svc:%d/kubeconfig", ns, BootstrapPort)
	if p.BootstrapURL != nil {
		url = p.BootstrapURL(ns)
	}
	ctx, cancel := context.WithTimeout(ctx, 150*time.Second) // includes the first image pull on a node
	defer cancel()
	var last error
	for {
		kc, err := fetchKubeconfig(ctx, url, token)
		if err == nil {
			return kc, nil
		}
		last = err
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("control plane did not start: %v", last)
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func fetchKubeconfig(ctx context.Context, url, token string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", resp.Status, b)
	}
	return b, nil
}

func (p *PodProvider) Prepare(ctx context.Context, session string, lab *labspec.Lab, kubeconfig []byte) error {
	return prepareCluster(ctx, kubeconfig, lab, PodLogDir)
}

// Delete is a no-op: deleting the session namespace removes the pod.
func (p *PodProvider) Delete(ctx context.Context, session string) error { return nil }

// ControlPlaneObjects renders the bootstrap Secret, control-plane Pod and Service.
// The pod passes Pod Security "restricted": non-root, read-only root filesystem, no
// capabilities, no service account token.
func ControlPlaneObjects(ns, image, labID, token string) []*unstructured.Unstructured {
	t := true
	labels := map[string]any{"app.kubernetes.io/name": "control-plane", "app.kubernetes.io/managed-by": "labcluster"}
	server := fmt.Sprintf("https://control-plane.%s.svc:%d", ns, APIServerPort)
	return []*unstructured.Unstructured{
		{Object: map[string]any{"apiVersion": "v1", "kind": "Secret",
			"metadata":   map[string]any{"name": "control-plane-bootstrap", "namespace": ns},
			"stringData": map[string]any{"token": token}}},
		{Object: map[string]any{"apiVersion": "v1", "kind": "Pod",
			"metadata": map[string]any{"name": "control-plane", "namespace": ns, "labels": labels},
			"spec": map[string]any{
				"automountServiceAccountToken": false,
				"enableServiceLinks":           false,
				"securityContext": map[string]any{"runAsNonRoot": t, "runAsUser": int64(10001), "runAsGroup": int64(10001), "fsGroup": int64(10001),
					"seccompProfile": map[string]any{"type": "RuntimeDefault"}},
				"containers": []any{map[string]any{
					"name": "control-plane", "image": image,
					"args": []any{"session-host", "--lab-dir", "/labs/" + labID, "--work-dir", "/work",
						"--server", server, "--listen", fmt.Sprintf(":%d", BootstrapPort)},
					"env": []any{
						map[string]any{"name": "HOME", "value": "/work"},
						map[string]any{"name": "LABCLUSTER_BOOTSTRAP_TOKEN", "valueFrom": map[string]any{
							"secretKeyRef": map[string]any{"name": "control-plane-bootstrap", "key": "token"}}},
					},
					"ports": []any{
						map[string]any{"containerPort": int64(APIServerPort), "name": "https"},
						map[string]any{"containerPort": int64(BootstrapPort), "name": "bootstrap"},
					},
					"readinessProbe": map[string]any{"httpGet": map[string]any{"path": "/healthz", "port": "bootstrap"}, "periodSeconds": int64(1)},
					"resources": map[string]any{
						"requests": map[string]any{"cpu": "250m", "memory": "384Mi"},
						"limits":   map[string]any{"cpu": "1", "memory": "1Gi"},
					},
					"securityContext": map[string]any{"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": t,
						"capabilities": map[string]any{"drop": []any{"ALL"}}},
					"volumeMounts": []any{
						map[string]any{"name": "work", "mountPath": "/work"},
						map[string]any{"name": "tmp", "mountPath": "/tmp"},
					},
				}},
				"volumes": []any{
					map[string]any{"name": "work", "emptyDir": map[string]any{"sizeLimit": "1Gi"}},
					map[string]any{"name": "tmp", "emptyDir": map[string]any{"sizeLimit": "100Mi"}},
				},
			}}},
		{Object: map[string]any{"apiVersion": "v1", "kind": "Service",
			"metadata": map[string]any{"name": "control-plane", "namespace": ns},
			"spec": map[string]any{"selector": labels, "ports": []any{
				map[string]any{"name": "https", "port": int64(APIServerPort), "targetPort": "https"},
				map[string]any{"name": "bootstrap", "port": int64(BootstrapPort), "targetPort": "bootstrap"},
			}}}},
	}
}
