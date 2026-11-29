package session

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/labcluster/labcluster/internal/kube"
	"github.com/labcluster/labcluster/internal/labspec"
	"github.com/labcluster/labcluster/internal/simruntime"
)

// kwokctl runs kwokctl with extra environment and returns stdout.
func kwokctl(ctx context.Context, bin string, env []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), env...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("kwokctl %s: %v: %s", args[0], err, lastLines(errb.String(), 3))
	}
	return out.Bytes(), nil
}

// stagesFile writes the simulated runtime's KWOK stages into dir and returns the path.
func stagesFile(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	f := filepath.Join(dir, "kwok-stages.yaml")
	if b, err := os.ReadFile(f); err == nil && bytes.Equal(b, simruntime.Stages) {
		return f, nil
	}
	tmp := f + ".tmp"
	if err := os.WriteFile(tmp, simruntime.Stages, 0o644); err != nil {
		return "", err
	}
	return f, os.Rename(tmp, f)
}

// createArgs creates a cluster with kwokctl's binary runtime from the pinned binaries
// in binDir. port 0 lets kwokctl pick the API server port. The stages go to the kwok
// controller at start-up (kwokctl --config) rather than as Stage objects applied
// afterwards: applied later, the controller can start its pod stage controller before
// it has seen every Stage, and then no pod in the session ever becomes Ready.
func createArgs(name, binDir, stages string, port int) []string {
	b := func(n string) string { return filepath.Join(binDir, n) }
	args := []string{"--config", stages, "create", "cluster", "--name", name, "--runtime", "binary",
		"--enable-crds", "ClusterLogs",
		"--kube-apiserver-binary", b("kube-apiserver"),
		"--kube-scheduler-binary", b("kube-scheduler"),
		"--kube-controller-manager-binary", b("kube-controller-manager"),
		"--etcd-binary", b("etcd"),
		"--kwok-controller-binary", b("kwok"),
		"--kubeconfig", "", // never touch ~/.kube/config
		"--wait", "60s"}
	if port > 0 {
		args = append(args, "--kube-apiserver-port", strconv.Itoa(port))
	}
	return args
}

// prepareCluster installs the node and container behaviour (KWOK stages), the lab's
// nodes and the logs `kubectl logs` returns. Log files must already be in logDir
// (see WriteLogs) on the machine that runs the session's kwok controller.
func prepareCluster(ctx context.Context, kubeconfig []byte, lab *labspec.Lab, logDir string) error {
	c, err := kube.FromKubeconfig(kubeconfig)
	if err != nil {
		return err
	}
	rctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := c.WaitReady(rctx); err != nil {
		return err
	}
	nodes := NodeObjects(lab.Cluster)
	if err := c.Apply(ctx, nodes, "labcluster"); err != nil {
		return err
	}
	// Apply faults only once nodes are Ready and the node lifecycle controller has
	// lifted the not-ready taint, so the first events a learner sees are the lab's.
	if err := waitNodesReady(ctx, c, len(nodes)); err != nil {
		return err
	}
	if len(nodes) > 0 {
		if err := ensurePodsBecomeReady(ctx, c, nodes[0].GetName()); err != nil {
			return err
		}
	}
	return c.Apply(ctx, logObjects(lab.Cluster, logDir), "labcluster")
}

// NodeObjects renders the lab's node groups as KWOK-managed Node objects. GPU nodes
// carry the labels NVIDIA GPU Feature Discovery sets on real hardware.
func NodeObjects(cl labspec.Cluster) []*unstructured.Unstructured {
	var out []*unstructured.Unstructured
	for _, g := range cl.Nodes {
		for i := 0; i < g.Count; i++ {
			name := g.NamePrefix
			if g.Count > 26 {
				name = fmt.Sprintf("%s-%03d", g.NamePrefix, i+1)
			} else if g.Count > 1 {
				name = fmt.Sprintf("%s-%c", g.NamePrefix, 'a'+rune(i))
			}
			labels := map[string]any{"kubernetes.io/hostname": name, "kubernetes.io/os": "linux", "kubernetes.io/arch": "amd64"}
			res := map[string]any{"cpu": g.CPU, "memory": g.Memory, "pods": "110"}
			if g.GPUs > 0 {
				res["nvidia.com/gpu"] = strconv.Itoa(g.GPUs)
				labels["nvidia.com/gpu.present"] = "true"
				labels["nvidia.com/gpu.count"] = strconv.Itoa(g.GPUs)
				if g.GPUProduct != "" {
					labels["nvidia.com/gpu.product"] = g.GPUProduct
				}
			}
			for k, v := range g.Labels {
				labels[k] = v
			}
			spec := map[string]any{}
			if len(g.Taints) > 0 {
				var taints []any
				for _, t := range g.Taints {
					taints = append(taints, map[string]any{"key": t.Key, "value": t.Value, "effect": t.Effect})
				}
				spec["taints"] = taints
			}
			out = append(out, &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": "v1", "kind": "Node",
				"metadata": map[string]any{
					"name": name, "labels": labels,
					"annotations": map[string]any{"kwok.x-k8s.io/node": "fake"}, // managed by the kwok controller
				},
				"spec":   spec,
				"status": map[string]any{"capacity": res, "allocatable": res},
			}})
		}
	}
	return out
}

// WriteLogs converts each of the lab's log files to the CRI format kubelets serve
// and writes them to dir as 0.log, 1.log, ...
func WriteLogs(lab *labspec.Lab, dir string) error {
	if len(lab.Cluster.Logs) == 0 {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for i, lg := range lab.Cluster.Logs {
		src, err := os.ReadFile(lab.Path(lg.File))
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, fmt.Sprintf("%d.log", i))
		if err := os.WriteFile(dst, toCRILog(src, time.Now().Add(-90*time.Second)), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// logObjects declares a ClusterLogs object per log file so `kubectl logs` returns it.
func logObjects(cl labspec.Cluster, dir string) []*unstructured.Unstructured {
	var out []*unstructured.Unstructured
	for i, lg := range cl.Logs {
		containers := make([]any, len(lg.Containers))
		for j, c := range lg.Containers {
			containers[j] = c
		}
		out = append(out, &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "kwok.x-k8s.io/v1alpha1", "kind": "ClusterLogs",
			"metadata": map[string]any{"name": fmt.Sprintf("lab-log-%d", i)},
			"spec": map[string]any{
				"selector": map[string]any{"matchNamespaces": []any{lg.Namespace}},
				"logs":     []any{map[string]any{"containers": containers, "logsFile": filepath.Join(dir, fmt.Sprintf("%d.log", i))}},
			},
		}})
	}
	return out
}

// toCRILog prefixes plain lines with "<RFC3339Nano> stderr F ".
func toCRILog(src []byte, t time.Time) []byte {
	var b bytes.Buffer
	sc := bufio.NewScanner(bytes.NewReader(src))
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		fmt.Fprintf(&b, "%s stderr F %s\n", t.UTC().Format(time.RFC3339Nano), line)
		t = t.Add(13 * time.Millisecond)
	}
	return b.Bytes()
}

// ensurePodsBecomeReady runs a canary pod through the simulated runtime before the lab
// starts, so a session whose simulated kubelet cannot start pods fails at provisioning
// instead of leaving the learner with pods stuck in ContainerCreating.
func ensurePodsBecomeReady(ctx context.Context, c *kube.Clients, node string) error {
	pods := c.Kube.CoreV1().Pods("default")
	zero := int64(0)
	canary := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "labcluster-canary"},
		Spec: corev1.PodSpec{
			NodeName:    node,
			Tolerations: []corev1.Toleration{{Operator: corev1.TolerationOpExists}},
			Containers:  []corev1.Container{{Name: "canary", Image: "registry.k8s.io/pause:3.10"}},
		},
	}
	defer pods.Delete(context.Background(), canary.Name, metav1.DeleteOptions{GracePeriodSeconds: &zero})
	if _, err := pods.Create(ctx, canary, metav1.CreateOptions{}); err != nil {
		return fmt.Errorf("canary pod: %w", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if p, err := pods.Get(ctx, canary.Name, metav1.GetOptions{}); err == nil {
			for _, cond := range p.Status.Conditions {
				if cond.Type == corev1.PodReady && cond.Status == corev1.ConditionTrue {
					return nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return fmt.Errorf("simulated runtime is not starting pods (canary never became Ready)")
}

func waitNodesReady(ctx context.Context, c *kube.Clients, want int) error {
	// Usually under a second; generous for a control-plane pod under a CPU limit.
	deadline := time.Now().Add(60 * time.Second)
	for {
		list, err := c.Kube.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
		ready := 0
		if err == nil {
			for _, n := range list.Items {
				if nodeReady(&n) {
					ready++
				}
			}
		}
		if ready >= want {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("nodes not ready: %d of %d", ready, want)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func nodeReady(n *corev1.Node) bool {
	for _, t := range n.Spec.Taints {
		if t.Key == "node.kubernetes.io/not-ready" || t.Key == "node.kubernetes.io/unreachable" {
			return false
		}
	}
	for _, c := range n.Status.Conditions {
		if c.Type == corev1.NodeReady {
			return c.Status == corev1.ConditionTrue
		}
	}
	return false
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " | ")
}
