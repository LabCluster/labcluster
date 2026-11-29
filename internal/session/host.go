package session

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"sync/atomic"
	"time"

	"k8s.io/client-go/tools/clientcmd"

	"github.com/labcluster/labcluster/internal/labspec"
)

// Ports of a session control-plane pod (see PodProvider).
const (
	APIServerPort = 6443
	BootstrapPort = 8081
)

// HostOptions configures RunHost.
type HostOptions struct {
	Lab     *labspec.Lab
	Kwokctl string
	BinDir  string
	WorkDir string // writable; kwokctl state and served logs live here
	Server  string // API server URL clients use, e.g. https://control-plane.lab-x.svc:6443
	Listen  string // bootstrap endpoint address, e.g. :8081
	Token   string // bearer token the controller presents to fetch the kubeconfig
	Log     *slog.Logger
}

// LogDir is where a session host writes the lab's served logs.
func (o HostOptions) LogDir() string { return filepath.Join(o.WorkDir, "logs") }

// RunHost is the entrypoint of a session control-plane pod (`labcluster session-host`).
// It starts a control plane with kwokctl's binary runtime inside the pod, writes the
// lab's logs, and serves the admin kubeconfig to the controller on /kubeconfig behind
// a bearer token. It blocks until ctx is cancelled.
//
// Running one control plane per pod is what isolates sessions: a learner is admin of
// their own API server, and anything it can reach (its own etcd included) is theirs.
func RunHost(ctx context.Context, o HostOptions) error {
	if o.Token == "" || o.Server == "" || o.Lab == nil {
		return errors.New("session host needs a lab, a server URL and a bootstrap token")
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	var kubeconfig atomic.Pointer[[]byte]
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if kubeconfig.Load() == nil {
			http.Error(w, "starting", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /kubeconfig", func(w http.ResponseWriter, r *http.Request) {
		want := "Bearer " + o.Token
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte(want)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		kc := kubeconfig.Load()
		if kc == nil {
			http.Error(w, "starting", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/yaml")
		w.Write(*kc)
	})
	srv := &http.Server{Addr: o.Listen, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()

	start := time.Now()
	env := []string{"HOME=" + o.WorkDir}
	if err := WriteLogs(o.Lab, o.LogDir()); err != nil {
		return err
	}
	stages, err := stagesFile(o.WorkDir)
	if err != nil {
		return err
	}
	if _, err := kwokctl(ctx, o.Kwokctl, env, createArgs("session", o.BinDir, stages, APIServerPort)...); err != nil {
		return err
	}
	raw, err := kwokctl(ctx, o.Kwokctl, env, "get", "kubeconfig", "--name", "session")
	if err != nil {
		return err
	}
	kc, err := RewriteServer(raw, o.Server)
	if err != nil {
		return err
	}
	kubeconfig.Store(&kc)
	o.Log.Info("session control plane ready", "lab", o.Lab.ID, "seconds", fmt.Sprintf("%.1f", time.Since(start).Seconds()))

	select {
	case <-ctx.Done():
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Shutdown(sctx)
	kwokctl(sctx, o.Kwokctl, env, "delete", "cluster", "--name", "session")
	return nil
}

// RewriteServer points a kubeconfig at server. The API server's certificate is issued
// for localhost, so the client verifies it under that name (tls-server-name).
func RewriteServer(kubeconfig []byte, server string) ([]byte, error) {
	cfg, err := clientcmd.Load(kubeconfig)
	if err != nil {
		return nil, err
	}
	if len(cfg.Clusters) == 0 {
		return nil, errors.New("kubeconfig has no clusters")
	}
	for _, c := range cfg.Clusters {
		c.Server = server
		c.TLSServerName = "localhost"
	}
	return clientcmd.Write(*cfg)
}
