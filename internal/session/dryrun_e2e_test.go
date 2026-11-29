package session

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/labcluster/labcluster/internal/kube"
	"github.com/labcluster/labcluster/internal/labspec"
)

var deleteNow = metav1.DeleteOptions{}

func testLab() *labspec.Lab {
	return &labspec.Lab{ID: "gpu-pod-pending", Title: "Pod Pending on nvidia.com/gpu"}
}

// TestSessionObjectsAdmitted applies a session namespace, its guardrails, the
// control-plane pod and the terminal pod with a server-side dry run, so the API
// server's validation and Pod Security "restricted" admission judge them:
//
//	LABCLUSTER_E2E_HOST_KUBECONFIG=~/.kube/host.yaml go test ./internal/session -run TestSessionObjectsAdmitted
func TestSessionObjectsAdmitted(t *testing.T) {
	path := os.Getenv("LABCLUSTER_E2E_HOST_KUBECONFIG")
	if path == "" {
		t.Skip("LABCLUSTER_E2E_HOST_KUBECONFIG not set")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	host, err := kube.FromKubeconfig(b)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	sess := fmt.Sprintf("dry%d", time.Now().UnixNano()%1e6)
	name := NamespaceName(sess)
	ns := HostObjects(sess, "tester", "gpu-pod-pending", DefaultGuardrails())
	if err := host.Apply(ctx, ns[:1], "labcluster-test"); err != nil { // the namespace must exist for a namespaced dry run
		t.Fatal(err)
	}
	defer host.Kube.CoreV1().Namespaces().Delete(ctx, name, deleteNow)
	for i := 0; i < 100; i++ { // pods are admitted only once the namespace's default ServiceAccount exists
		if _, err := host.Kube.CoreV1().ServiceAccounts(name).Get(ctx, "default", metav1.GetOptions{}); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	objs := append(ns[1:], ControlPlaneObjects(name, "ghcr.io/example/labcluster:test", "gpu-pod-pending", "t")...)
	objs = append(objs, TerminalObjects(name, sess, "ghcr.io/example/terminal:test", testLab(), []byte("apiVersion: v1\nkind: Config\n"))...)
	if err := host.DryRunApply(ctx, objs, "labcluster-test"); err != nil {
		t.Fatal(err)
	}
}
