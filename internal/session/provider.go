// Package session provisions the per-learner cluster and terminal.
package session

import (
	"context"

	"github.com/labcluster/labcluster/internal/labspec"
)

// ClusterProvider creates the learner's own Kubernetes cluster for a session: a real
// control plane (kube-apiserver, etcd, kube-scheduler, kube-controller-manager) whose
// nodes are KWOK nodes, so it starts in seconds and runs no containers.
//
//   - LocalProvider runs every session's control plane as processes on this machine.
//     For development and lab CI only.
//   - PodProvider runs each session's control plane in a pod in the session's own
//     namespace, isolated by NetworkPolicy. For production.
type ClusterProvider interface {
	Name() string
	// Create provisions the cluster and returns an admin kubeconfig for it.
	Create(ctx context.Context, sessionName string, lab *labspec.Lab) ([]byte, error)
	// Prepare runs after Create, before lab setup: install the node and container
	// behaviour, the lab's nodes and the logs `kubectl logs` should return.
	Prepare(ctx context.Context, sessionName string, lab *labspec.Lab, kubeconfig []byte) error
	Delete(ctx context.Context, sessionName string) error
}

// Terminal runs the learner's shell (ttyd) with a kubeconfig scoped to their cluster.
type Terminal interface {
	// Start launches the terminal and returns where the web app should proxy to,
	// e.g. "http://user:pass@127.0.0.1:port" or "http://terminal.<ns>.svc:7681".
	Start(ctx context.Context, sessionName string, lab *labspec.Lab, kubeconfig []byte) (string, error)
	Stop(ctx context.Context, sessionName string) error
}
