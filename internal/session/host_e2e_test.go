package session

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/labcluster/labcluster/internal/kube"
	"github.com/labcluster/labcluster/internal/labspec"
)

// TestSessionHost boots a session control plane exactly as its pod would, fetches the
// kubeconfig over the bootstrap endpoint the way PodProvider does, and prepares the
// lab's cluster through it. Needs the control-plane binaries:
//
//	LABCLUSTER_E2E_BIN_DIR=$PWD/bin go test ./internal/session -run TestSessionHost
func TestSessionHost(t *testing.T) {
	bin := os.Getenv("LABCLUSTER_E2E_BIN_DIR")
	if bin == "" {
		t.Skip("LABCLUSTER_E2E_BIN_DIR not set")
	}
	lab, err := labspec.Load(filepath.Join("..", "..", "labs", "crashloop-read-the-logs"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	work := t.TempDir()
	o := HostOptions{Lab: lab, Kwokctl: filepath.Join(bin, "kwokctl"), BinDir: bin, WorkDir: work,
		Server: fmt.Sprintf("https://127.0.0.1:%d", APIServerPort), Listen: "127.0.0.1:18081", Token: "test-token"}
	hctx, stop := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- RunHost(hctx, o) }()
	defer func() {
		stop()
		if err := <-done; err != nil {
			t.Errorf("session host: %v", err)
		}
	}()

	if _, err := fetchKubeconfig(ctx, "http://127.0.0.1:18081/kubeconfig", "wrong"); err == nil {
		t.Fatal("kubeconfig served without the bootstrap token")
	}
	p := &PodProvider{BootstrapURL: func(string) string { return "http://127.0.0.1:18081/kubeconfig" }}
	var kc []byte
	for kc == nil {
		if kc, err = fetchKubeconfig(ctx, p.BootstrapURL(""), o.Token); err != nil {
			kc = nil
			select {
			case <-ctx.Done():
				t.Fatalf("control plane did not start: %v", err)
			case <-time.After(300 * time.Millisecond):
			}
		}
	}
	// The kubeconfig names the in-cluster address and verifies the certificate as localhost.
	if err := prepareCluster(ctx, kc, lab, o.LogDir()); err != nil {
		t.Fatal(err)
	}
	cl, err := kube.FromKubeconfig(kc)
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := cl.Kube.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil || len(nodes.Items) != 2 {
		t.Fatalf("nodes: %v %v", len(nodes.Items), err)
	}
	if _, err := os.Stat(filepath.Join(o.LogDir(), "0.log")); err != nil {
		t.Fatalf("served log not written: %v", err)
	}
}
