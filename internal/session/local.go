package session

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/labcluster/labcluster/internal/labspec"
)

// LocalProvider runs each session's control plane as processes on this machine with
// kwokctl's binary runtime. Sessions are not isolated from each other or from local
// users, so it is for development and lab CI only (see docs/security.md).
type LocalProvider struct {
	Kwokctl  string // path to kwokctl
	BinDir   string // kube-apiserver, kube-scheduler, kube-controller-manager, etcd, kwok
	StateDir string // per-session files (served logs)

	mu sync.Mutex // kwokctl allocates ports; serialise creates
}

func (p *LocalProvider) Name() string { return "local" }

func clusterName(session string) string { return "lab-" + session }

func (p *LocalProvider) Create(ctx context.Context, session string, lab *labspec.Lab) ([]byte, error) {
	name := clusterName(session)
	p.mu.Lock()
	stages, err := stagesFile(p.StateDir)
	if err != nil {
		return nil, err
	}
	_, err = kwokctl(ctx, p.Kwokctl, nil, createArgs(name, p.BinDir, stages, 0)...)
	p.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return kwokctl(ctx, p.Kwokctl, nil, "get", "kubeconfig", "--name", name)
}

func (p *LocalProvider) Prepare(ctx context.Context, session string, lab *labspec.Lab, kubeconfig []byte) error {
	dir := filepath.Join(p.StateDir, session, "logs")
	if err := WriteLogs(lab, dir); err != nil {
		return err
	}
	return prepareCluster(ctx, kubeconfig, lab, dir)
}

func (p *LocalProvider) Delete(ctx context.Context, session string) error {
	_, err := kwokctl(ctx, p.Kwokctl, nil, "delete", "cluster", "--name", clusterName(session))
	os.RemoveAll(filepath.Join(p.StateDir, session))
	if err != nil && strings.Contains(err.Error(), "not exist") {
		return nil
	}
	return err
}
