package session

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/labcluster/labcluster/internal/kube"
	"github.com/labcluster/labcluster/internal/labspec"
)

// BasePath is the URL prefix the web app serves a session's terminal under.
func BasePath(session string) string { return "/s/" + session + "/term" }

// Banner is printed when the shell starts.
func Banner(lab *labspec.Lab) string {
	return fmt.Sprintf("LabCluster · %s\nThis cluster is yours for the session and is deleted when it ends. `k` is an alias for kubectl.\n",
		lab.Title)
}

// terminalTheme maps the ANSI palette onto the site's tokens: amber only for faults, green for passes.
const terminalTheme = `{"background":"#05030a","foreground":"#ece6ff","cursor":"#ff2fb9","selectionBackground":"#4a1e5c","black":"#05030a","red":"#ff7a7a","green":"#4dffc3","yellow":"#ffb547","blue":"#9fd0ff","magenta":"#ff2fb9","cyan":"#2ee6ff","white":"#e3e8ee","brightBlack":"#8d99a7","brightRed":"#ff9a9a","brightGreen":"#6be8b0","brightYellow":"#ffc875","brightBlue":"#bfe0ff","brightMagenta":"#cdbfff","brightCyan":"#bfe0ff","brightWhite":"#ffffff"}`

// LocalTerminal runs ttyd as a local process listening on a unix socket, so it is
// never reachable except through the web app's authenticated proxy. For local
// development and single-machine demos.
type LocalTerminal struct {
	TTYD     string
	StateDir string
	PathDirs []string // prepended to PATH in the shell (kubectl lives here)
	UID, GID int      // run the shell unprivileged; 0 means current user

	mu    sync.Mutex
	procs map[string]*exec.Cmd
}

func (t *LocalTerminal) Start(ctx context.Context, session string, lab *labspec.Lab, kubeconfig []byte) (string, error) {
	dir := filepath.Join(t.StateDir, session, "home")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	kc := filepath.Join(dir, ".kubeconfig")
	if err := os.WriteFile(kc, kubeconfig, 0o600); err != nil {
		return "", err
	}
	rc := filepath.Join(dir, ".bashrc")
	bannerFile := filepath.Join(dir, ".banner")
	if err := os.WriteFile(bannerFile, []byte(Banner(lab)), 0o644); err != nil {
		return "", err
	}
	rcBody := fmt.Sprintf(`export KUBECONFIG=%q
export HOME=%q
export PATH=%q:$PATH
export PS1='\[\e[1;36m\]%s\[\e[0m\] \$ '
alias k=kubectl
source <(kubectl completion bash) 2>/dev/null; complete -o default -F __start_kubectl k
cd ~
printf '\e[1m'; fold -s -w 100 %q; printf '\e[0m\n'
`, kc, dir, strings.Join(t.PathDirs, ":"), lab.ID, bannerFile)
	if err := os.WriteFile(rc, []byte(rcBody), 0o644); err != nil {
		return "", err
	}
	if t.UID != 0 {
		for _, p := range []string{filepath.Join(t.StateDir, session), dir, kc, rc, bannerFile} {
			os.Chown(p, t.UID, t.GID)
		}
	}
	// ttyd listens on loopback with a per-session random credential that only the
	// web app's proxy knows, so other local processes cannot attach to the shell.
	port, err := freePort()
	if err != nil {
		return "", err
	}
	cred := randHex(16)
	args := []string{"-W", "-i", loopbackIface(), "-p", strconv.Itoa(port), "-c", "lc:" + cred, "-b", BasePath(session), "-O", "-m", "1",
		"-t", "titleFixed=" + lab.Title, "-t", "fontSize=15", "-t", "disableLeaveAlert=true",
		"-t", "theme=" + terminalTheme}
	args = append(args, "--", "bash", "--rcfile", rc, "-i") // "--": ttyd would parse bash's -i as its own --interface
	cmd := exec.Command(t.TTYD, args...)
	cmd.Dir = dir
	cmd.Env = []string{"TERM=xterm-256color", "LANG=C.UTF-8", "HOME=" + dir, "PATH=" + strings.Join(t.PathDirs, ":") + ":/usr/local/bin:/usr/bin:/bin"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if t.UID != 0 {
		// The whole terminal (ttyd and the learner's shell) runs unprivileged.
		cmd.SysProcAttr.Credential = &syscall.Credential{Uid: uint32(t.UID), Gid: uint32(t.GID)}
	}
	logf, _ := os.Create(filepath.Join(t.StateDir, session, "ttyd.log"))
	cmd.Stdout, cmd.Stderr = logf, logf
	if err := cmd.Start(); err != nil {
		return "", err
	}
	t.mu.Lock()
	if t.procs == nil {
		t.procs = map[string]*exec.Cmd{}
	}
	t.procs[session] = cmd
	t.mu.Unlock()
	// The pid file lets Stop find the terminal even after the web process restarts.
	os.WriteFile(filepath.Join(t.StateDir, session, "ttyd.pid"), []byte(strconv.Itoa(cmd.Process.Pid)), 0o644)
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	deadline := time.Now().Add(5 * time.Second)
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	for time.Now().Before(deadline) {
		select {
		case err := <-exited:
			b, _ := os.ReadFile(filepath.Join(t.StateDir, session, "ttyd.log"))
			return "", fmt.Errorf("ttyd exited (%v): %s", err, lastLines(string(b), 3))
		default:
		}
		if c, err := net.Dial("tcp", addr); err == nil {
			c.Close()
			return fmt.Sprintf("http://lc:%s@%s", cred, addr), nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	b, _ := os.ReadFile(filepath.Join(t.StateDir, session, "ttyd.log"))
	return "", fmt.Errorf("ttyd did not start: %s", lastLines(string(b), 3))
}

func (t *LocalTerminal) Stop(ctx context.Context, session string) error {
	t.mu.Lock()
	cmd := t.procs[session]
	delete(t.procs, session)
	t.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		return nil
	}
	if b, err := os.ReadFile(filepath.Join(t.StateDir, session, "ttyd.pid")); err == nil {
		if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && pid > 1 {
			// Only signal it if it is still our ttyd (pids get reused).
			if strings.Contains(processCmdline(pid), BasePath(session)) {
				syscall.Kill(-pid, syscall.SIGTERM)
			}
		}
	}
	return nil
}

// PodTerminal runs ttyd as a pod in the session's host namespace: non-root,
// read-only root filesystem, no service account token, kubeconfig from a Secret.
type PodTerminal struct {
	Host  *kube.Clients
	Image string
}

func (t *PodTerminal) Start(ctx context.Context, session string, lab *labspec.Lab, kubeconfig []byte) (string, error) {
	ns := NamespaceName(session)
	if err := t.Host.Apply(ctx, TerminalObjects(ns, session, t.Image, lab, kubeconfig), "labcluster-controller"); err != nil {
		return "", err
	}
	return fmt.Sprintf("http://terminal.%s.svc:7681", ns), nil
}

func (t *PodTerminal) Stop(ctx context.Context, session string) error { return nil } // namespace deletion removes it

// TerminalObjects renders the terminal Secret, Pod and Service.
func TerminalObjects(ns, session, image string, lab *labspec.Lab, kubeconfig []byte) []*unstructured.Unstructured {
	t := true
	labels := map[string]any{"app.kubernetes.io/name": "terminal", "labcluster.dev/session": session}
	return []*unstructured.Unstructured{
		{Object: map[string]any{"apiVersion": "v1", "kind": "Secret", "metadata": map[string]any{"name": "terminal-kubeconfig", "namespace": ns},
			"stringData": map[string]any{"config": string(kubeconfig), "banner": Banner(lab)}}},
		{Object: map[string]any{"apiVersion": "v1", "kind": "Pod", "metadata": map[string]any{"name": "terminal", "namespace": ns, "labels": labels},
			"spec": map[string]any{
				"automountServiceAccountToken": false,
				"enableServiceLinks":           false,
				"securityContext": map[string]any{"runAsNonRoot": t, "runAsUser": int64(1000), "runAsGroup": int64(1000), "fsGroup": int64(1000),
					"seccompProfile": map[string]any{"type": "RuntimeDefault"}},
				"containers": []any{map[string]any{
					"name": "ttyd", "image": image,
					"args": []any{"-W", "-p", "7681", "-b", BasePath(session), "-O", "-m", "1", "-t", "titleFixed=" + lab.Title, "-t", "theme=" + terminalTheme,
						"--", "bash", "--rcfile", "/etc/labcluster/bashrc", "-i"},
					"env": []any{
						map[string]any{"name": "KUBECONFIG", "value": "/var/run/labcluster/config"},
						map[string]any{"name": "LAB_ID", "value": lab.ID},
						map[string]any{"name": "HOME", "value": "/home/learner"},
					},
					"ports":     []any{map[string]any{"containerPort": int64(7681), "name": "http"}},
					"resources": map[string]any{"requests": map[string]any{"cpu": "50m", "memory": "64Mi"}, "limits": map[string]any{"cpu": "500m", "memory": "256Mi"}},
					"securityContext": map[string]any{"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": t,
						"capabilities": map[string]any{"drop": []any{"ALL"}}},
					"volumeMounts": []any{
						map[string]any{"name": "kubeconfig", "mountPath": "/var/run/labcluster", "readOnly": t},
						map[string]any{"name": "home", "mountPath": "/home/learner"},
						map[string]any{"name": "tmp", "mountPath": "/tmp"},
					},
				}},
				"volumes": []any{
					map[string]any{"name": "kubeconfig", "secret": map[string]any{"secretName": "terminal-kubeconfig"}},
					map[string]any{"name": "home", "emptyDir": map[string]any{"sizeLimit": "200Mi"}},
					map[string]any{"name": "tmp", "emptyDir": map[string]any{"sizeLimit": "50Mi"}},
				},
			}}},
		{Object: map[string]any{"apiVersion": "v1", "kind": "Service", "metadata": map[string]any{"name": "terminal", "namespace": ns},
			"spec": map[string]any{"selector": labels, "ports": []any{map[string]any{"name": "http", "port": int64(7681), "targetPort": "http"}}}}},
	}
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// loopbackIface is the loopback interface name ttyd binds to: "lo" on Linux, "lo0" on macOS.
func loopbackIface() string {
	if runtime.GOOS == "linux" {
		return "lo"
	}
	return "lo0"
}

// processCmdline returns a process's command line, or "" if it cannot be read.
func processCmdline(pid int) string {
	if runtime.GOOS == "linux" {
		b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
		return string(b)
	}
	out, _ := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "command=").Output()
	return string(out)
}
