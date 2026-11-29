// Command labcluster runs the platform: web app, session controller, lab tooling.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/labcluster/labcluster/internal/controller"
	"github.com/labcluster/labcluster/internal/grader"
	"github.com/labcluster/labcluster/internal/kube"
	"github.com/labcluster/labcluster/internal/labspec"
	"github.com/labcluster/labcluster/internal/session"
	"github.com/labcluster/labcluster/internal/store"
	"github.com/labcluster/labcluster/internal/web"
)

const usage = `labcluster: hands-on Kubernetes and GPU labs

Usage:
  labcluster dev           run the website, console and controller on this machine (development)
  labcluster web           run the website and console (production)
  labcluster controller    run the session controller (production)
  labcluster session-host  run one session's control plane (the entrypoint of its pod)
  labcluster lab validate [labs-dir]
  labcluster lab test [--lab ID] [labs-dir]   lab CI: starts broken, reference solution scores 100
  labcluster grade --lab DIR --kubeconfig FILE [--scope all|visible]
  labcluster version

Run any command with -h for its flags.
`

// version is set at build time: -ldflags "-X main.version=v1.2.3".
var version = "dev"

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)
	if len(os.Args) < 2 {
		fmt.Print(usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch os.Args[1] {
	case "dev":
		err = runDev(ctx, os.Args[2:])
	case "web":
		err = runWeb(ctx, os.Args[2:])
	case "controller":
		err = runController(ctx, os.Args[2:])
	case "session-host":
		err = runSessionHost(ctx, os.Args[2:])
	case "lab":
		if len(os.Args) < 3 {
			err = errors.New("usage: labcluster lab validate|test")
		} else if os.Args[2] == "validate" {
			err = runValidate(os.Args[3:])
		} else if os.Args[2] == "test" {
			err = runLabTest(ctx, os.Args[3:])
		} else {
			err = fmt.Errorf("unknown lab command %q", os.Args[2])
		}
	case "grade":
		err = runGrade(ctx, os.Args[2:])
	case "version", "--version":
		fmt.Println(version)
	case "-h", "--help", "help":
		fmt.Print(usage)
	default:
		err = fmt.Errorf("unknown command %q\n\n%s", os.Args[1], usage)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envDuration(k string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(os.Getenv(k)); err == nil {
		return d
	}
	return def
}

func envInt(k string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil {
		return v
	}
	return def
}

type common struct {
	labs, binDir, stateDir, kwokctl string
}

func (c *common) register(fs *flag.FlagSet) {
	fs.StringVar(&c.labs, "labs", env("LABCLUSTER_LABS", "labs"), "directory of labs")
	fs.StringVar(&c.binDir, "bin-dir", env("LABCLUSTER_BIN_DIR", "bin"), "directory with kube-apiserver, kube-scheduler, kube-controller-manager, etcd, kwok, kubectl, ttyd")
	fs.StringVar(&c.stateDir, "state-dir", env("LABCLUSTER_STATE_DIR", filepath.Join(os.TempDir(), "labcluster")), "per-session working files")
	fs.StringVar(&c.kwokctl, "kwokctl", env("LABCLUSTER_KWOKCTL", ""), "path to kwokctl (default: <bin-dir>/kwokctl)")
}

func (c *common) kwokctlPath() string {
	if c.kwokctl != "" {
		return c.kwokctl
	}
	abs, _ := filepath.Abs(c.binDir)
	return filepath.Join(abs, "kwokctl")
}

func (c *common) local() *session.LocalProvider {
	abs, _ := filepath.Abs(c.binDir)
	return &session.LocalProvider{Kwokctl: c.kwokctlPath(), BinDir: abs, StateDir: c.stateDir}
}

func limits(defaultGlobal int) store.Limits {
	return store.Limits{ConcurrentPerUser: 1, PerUserPerDay: envInt("LABCLUSTER_PER_DAY", 3), GlobalConcurrent: envInt("LABCLUSTER_GLOBAL_CAP", defaultGlobal)}
}

func loadCatalog(dir string) (*labspec.Catalog, error) {
	labs, err := labspec.LoadAll(dir)
	if err != nil {
		return nil, err
	}
	if len(labs) == 0 {
		return nil, fmt.Errorf("no labs found in %s", dir)
	}
	c := labspec.NewCatalog(labs)
	if c.Authors, err = labspec.LoadAuthors(filepath.Join(dir, "_authors")); err != nil {
		return nil, err
	}
	return c, nil
}

func ensureCRD(ctx context.Context, host *kube.Clients, path string) error {
	if path == "" {
		return nil
	}
	if err := host.ApplyFiles(ctx, []string{path}, "labcluster-install"); err != nil {
		return fmt.Errorf("install CRD: %w", err)
	}
	// Wait until the API serves it.
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		host.Mapper.Reset()
		if _, err := host.List(ctx, "labcluster.dev/v1alpha1", "LabSession", "", "", ""); err == nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return errors.New("LabSession CRD did not become available")
}

// unprivileged returns a uid/gid to run learner shells under when running as root.
func unprivileged(name string) (int, int) {
	if os.Geteuid() != 0 {
		return 0, 0
	}
	u, err := user.Lookup(name)
	if err != nil {
		return 0, 0
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	return uid, gid
}

// ---------- dev ----------

func runDev(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("dev", flag.ExitOnError)
	var c common
	c.register(fs)
	addr := fs.String("addr", env("LABCLUSTER_ADDR", "127.0.0.1:8080"), "listen address")
	hostKC := fs.String("host-kubeconfig", env("LABCLUSTER_HOST_KUBECONFIG", ""), "kubeconfig of the host cluster that stores LabSessions")
	dsn := fs.String("db", env("DATABASE_URL", "postgres://labcluster@127.0.0.1:5432/postgres?sslmode=disable"), "Postgres DSN")
	crd := fs.String("crd", "deploy/base/labsession-crd.yaml", "CRD manifest to install on the host")
	shellUser := fs.String("shell-user", env("LABCLUSTER_SHELL_USER", "learner"), "local user that learner shells run as when started as root")
	fs.Parse(args)

	cat, err := loadCatalog(c.labs)
	if err != nil {
		return err
	}
	cfg, err := kube.LoadDefault(*hostKC)
	if err != nil {
		return fmt.Errorf("host kubeconfig: %w", err)
	}
	host, err := kube.FromConfig(cfg)
	if err != nil {
		return err
	}
	if err := ensureCRD(ctx, host, *crd); err != nil {
		return err
	}
	st, err := store.Open(ctx, *dsn)
	if err != nil {
		return err
	}
	uid, gid := unprivileged(*shellUser)
	binAbs, _ := filepath.Abs(c.binDir)
	os.MkdirAll(c.stateDir, 0o755)
	if uid != 0 {
		os.Chmod(c.stateDir, 0o755)
	}
	ctrl := &controller.Controller{
		Host: host, Labs: cat, Provider: c.local(),
		Terminal:   &session.LocalTerminal{TTYD: filepath.Join(binAbs, "ttyd"), StateDir: c.stateDir, PathDirs: []string{binAbs}, UID: uid, GID: gid},
		Guardrails: session.DefaultGuardrails(), Retention: envDuration("LABCLUSTER_SESSION_RETENTION", time.Hour),
	}
	srv := &web.Server{Store: st, Host: host, Catalog: cat, Cfg: web.Config{
		PublicURL: env("LABCLUSTER_PUBLIC_URL", "http://"+*addr), RepoURL: os.Getenv("LABCLUSTER_REPO_URL"), DevLogin: true,
		GitHubClientID: os.Getenv("GITHUB_CLIENT_ID"), GitHubSecret: os.Getenv("GITHUB_CLIENT_SECRET"),
		Limits: limits(10), GraceMinutes: 10, MinAccountAge: 30 * 24 * time.Hour,
	}}
	h, err := srv.Handler()
	if err != nil {
		return err
	}
	errc := make(chan error, 2)
	go func() { errc <- ctrl.Run(ctx) }()
	go srv.SyncLoop(ctx, 10*time.Second)
	hs := &http.Server{Addr: *addr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	go func() { errc <- hs.ListenAndServe() }()
	slog.Info("LabCluster dev server", "url", "http://"+*addr, "labs", len(cat.Labs), "shell-uid", uid)
	slog.Warn("dev mode: learner shells run on this machine next to every session's control plane. " +
		"Do not expose dev mode to untrusted users; production isolates each session in its own pods. See docs/security.md.")
	select {
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		hs.Shutdown(sctx)
		return nil
	case err := <-errc:
		return err
	}
}

// ---------- production ----------

func runWeb(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("web", flag.ExitOnError)
	labs := fs.String("labs", env("LABCLUSTER_LABS", "/labs"), "directory of labs")
	addr := fs.String("addr", env("LABCLUSTER_ADDR", ":8080"), "listen address")
	dsn := fs.String("db", os.Getenv("DATABASE_URL"), "Postgres DSN")
	fs.Parse(args)
	cat, err := loadCatalog(*labs)
	if err != nil {
		return err
	}
	cfg, err := kube.LoadDefault("")
	if err != nil {
		return err
	}
	host, err := kube.FromConfig(cfg)
	if err != nil {
		return err
	}
	st, err := store.Open(ctx, *dsn)
	if err != nil {
		return err
	}
	if os.Getenv("GITHUB_CLIENT_ID") == "" {
		return errors.New("GITHUB_CLIENT_ID and GITHUB_CLIENT_SECRET are required in production (GitHub is the only sign-in)")
	}
	if os.Getenv("LABCLUSTER_PUBLIC_URL") == "" {
		return errors.New("LABCLUSTER_PUBLIC_URL is required (e.g. https://labcluster.dev)")
	}
	srv := &web.Server{Store: st, Host: host, Catalog: cat, Cfg: web.Config{
		PublicURL: os.Getenv("LABCLUSTER_PUBLIC_URL"), RepoURL: os.Getenv("LABCLUSTER_REPO_URL"),
		GitHubClientID: os.Getenv("GITHUB_CLIENT_ID"), GitHubSecret: os.Getenv("GITHUB_CLIENT_SECRET"),
		SecureCookies: true, Limits: limits(40), GraceMinutes: 10, MinAccountAge: 30 * 24 * time.Hour,
	}}
	h, err := srv.Handler()
	if err != nil {
		return err
	}
	go srv.SyncLoop(ctx, 10*time.Second)
	hs := &http.Server{Addr: *addr, Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		hs.Shutdown(sctx)
	}()
	slog.Info("web listening", "addr", *addr)
	if err := hs.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func runController(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("controller", flag.ExitOnError)
	var c common
	c.register(fs)
	mode := fs.String("sessions", env("LABCLUSTER_SESSIONS", "pod"), "where session control planes run: pod (one pod per session, production) or local (processes in this container, development)")
	image := fs.String("image", os.Getenv("LABCLUSTER_IMAGE"), "platform image for session control-plane pods (this binary, the labs and the control-plane binaries)")
	termImage := fs.String("terminal-image", os.Getenv("LABCLUSTER_TERMINAL_IMAGE"), "terminal (ttyd + kubectl) image")
	fs.Parse(args)
	cat, err := loadCatalog(c.labs)
	if err != nil {
		return err
	}
	cfg, err := kube.LoadDefault("")
	if err != nil {
		return err
	}
	host, err := kube.FromConfig(cfg)
	if err != nil {
		return err
	}
	if *termImage == "" {
		return errors.New("--terminal-image (LABCLUSTER_TERMINAL_IMAGE) is required")
	}
	var prov session.ClusterProvider
	switch *mode {
	case "pod":
		if *image == "" {
			return errors.New("--image (LABCLUSTER_IMAGE) is required with --sessions=pod")
		}
		prov = &session.PodProvider{Host: host, Image: *image}
	case "local":
		prov = c.local()
	default:
		return fmt.Errorf("--sessions must be pod or local, not %q", *mode)
	}
	ctrl := &controller.Controller{Host: host, Labs: cat, Provider: prov,
		Terminal: &session.PodTerminal{Host: host, Image: *termImage}, Guardrails: session.DefaultGuardrails(),
		Retention: envDuration("LABCLUSTER_SESSION_RETENTION", time.Hour)}
	slog.Info("controller starting", "sessions", prov.Name(), "labs", len(cat.Labs))
	return ctrl.Run(ctx)
}

func runSessionHost(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("session-host", flag.ExitOnError)
	labDir := fs.String("lab-dir", "", "the lab's directory (in the image: /labs/<id>)")
	binDir := fs.String("bin-dir", env("LABCLUSTER_BIN_DIR", "/usr/local/lib/labcluster/bin"), "control-plane binaries and kwokctl")
	workDir := fs.String("work-dir", "/work", "writable state directory")
	server := fs.String("server", "", "API server URL clients will use, e.g. https://control-plane.<ns>.svc:6443")
	listen := fs.String("listen", ":8081", "bootstrap endpoint address")
	fs.Parse(args)
	lab, err := labspec.Load(*labDir)
	if err != nil {
		return err
	}
	return session.RunHost(ctx, session.HostOptions{
		Lab: lab, Kwokctl: filepath.Join(*binDir, "kwokctl"), BinDir: *binDir, WorkDir: *workDir,
		Server: *server, Listen: *listen, Token: os.Getenv("LABCLUSTER_BOOTSTRAP_TOKEN"),
	})
}

// ---------- lab tooling ----------

func runValidate(args []string) error {
	dir := "labs"
	if len(args) > 0 {
		dir = args[0]
	}
	labs, err := labspec.LoadAll(dir)
	for _, l := range labs {
		fmt.Printf("ok   %-36s %-14s %-12s %d checks\n", l.ID, l.Format, l.Difficulty, len(l.Checks))
	}
	authors, aerr := labspec.LoadAuthors(filepath.Join(dir, "_authors"))
	for _, a := range authors {
		fmt.Printf("ok   author %s\n", a.Login)
	}
	if err == nil {
		err = aerr
	} else if aerr != nil {
		err = fmt.Errorf("%v\n%v", err, aerr)
	}
	return err
}

func runGrade(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("grade", flag.ExitOnError)
	labDir := fs.String("lab", "", "lab directory")
	kc := fs.String("kubeconfig", os.Getenv("KUBECONFIG"), "kubeconfig of the session cluster")
	scope := fs.String("scope", "all", "all | visible")
	fs.Parse(args)
	lab, err := labspec.Load(*labDir)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(*kc)
	if err != nil {
		return err
	}
	cl, err := kube.FromKubeconfig(b)
	if err != nil {
		return err
	}
	res, err := grader.Grade(ctx, lab, cl, grader.Scope(*scope))
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

// runLabTest is lab CI: provision each lab in a throwaway cluster, assert
// it starts below full score, run the reference solution, assert a full score.
func runLabTest(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("lab test", flag.ExitOnError)
	var c common
	c.register(fs)
	only := fs.String("lab", "", "test only this lab id")
	keep := fs.Bool("keep", false, "keep the cluster after the test (prints its kubeconfig path)")
	fs.Parse(args)
	if fs.NArg() > 0 {
		c.labs = fs.Arg(0)
	}
	cat, err := loadCatalog(c.labs)
	if err != nil {
		return err
	}
	prov := c.local()
	binAbs, _ := filepath.Abs(c.binDir)
	failed := 0
	for _, lab := range cat.Labs {
		if *only != "" && lab.ID != *only {
			continue
		}
		if lab.IsPlayground() {
			if err := testPlayground(ctx, prov, lab); err != nil {
				failed++
				fmt.Printf("FAIL %s: %v\n", lab.ID, err)
			}
			continue
		}
		if err := testOne(ctx, prov, lab, binAbs, *keep); err != nil {
			failed++
			fmt.Printf("FAIL %s: %v\n", lab.ID, err)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d lab(s) failed", failed)
	}
	return nil
}

// testPlayground checks that a playground's cluster comes up with all its nodes Ready.
func testPlayground(ctx context.Context, prov *session.LocalProvider, lab *labspec.Lab) error {
	name := "ci" + strconv.FormatInt(time.Now().UnixNano()%1e8, 36)
	t0 := time.Now()
	fmt.Printf("TEST %s (playground)\n", lab.ID)
	kc, err := prov.Create(ctx, name, lab)
	if err != nil {
		return err
	}
	defer prov.Delete(context.Background(), name)
	if err := prov.Prepare(ctx, name, lab, kc); err != nil {
		return err
	}
	cl, err := kube.FromKubeconfig(kc)
	if err != nil {
		return err
	}
	paths := make([]string, len(lab.Setup))
	for i, f := range lab.Setup {
		paths[i] = lab.Path(f)
	}
	if err := cl.ApplyFiles(ctx, paths, "labcluster-setup"); err != nil {
		return err
	}
	fmt.Printf("PASS %s in %.1fs\n", lab.ID, time.Since(t0).Seconds())
	return nil
}

func testOne(ctx context.Context, prov *session.LocalProvider, lab *labspec.Lab, binDir string, keep bool) error {
	name := "ci" + strconv.FormatInt(time.Now().UnixNano()%1e8, 36)
	t0 := time.Now()
	step := func(what string) func() {
		s := time.Now()
		return func() { fmt.Printf("  %-34s %6.1fs\n", what, time.Since(s).Seconds()) }
	}
	fmt.Printf("TEST %s (%s, %s)\n", lab.ID, lab.Format, lab.Difficulty)
	done := step("create session cluster")
	kc, err := prov.Create(ctx, name, lab)
	if err != nil {
		return err
	}
	done()
	if !keep {
		defer prov.Delete(context.Background(), name)
	}
	done = step("nodes + container runtime")
	if err := prov.Prepare(ctx, name, lab, kc); err != nil {
		return err
	}
	done()
	cl, err := kube.FromKubeconfig(kc)
	if err != nil {
		return err
	}
	done = step("setup + faults")
	paths := func(fs []string) []string {
		out := make([]string, len(fs))
		for i, f := range fs {
			out[i] = lab.Path(f)
		}
		return out
	}
	if err := cl.ApplyFiles(ctx, paths(lab.Setup), "labcluster-setup"); err != nil {
		return err
	}
	if err := cl.ApplyFiles(ctx, paths(lab.Faults), "labcluster-faults"); err != nil {
		return err
	}
	done()
	fmt.Printf("  %-34s %6.1fs\n", "→ start-to-ready (no terminal)", time.Since(t0).Seconds())
	// Let pods settle into their broken state, then grade.
	time.Sleep(4 * time.Second)
	before, err := grader.Grade(ctx, lab, cl, grader.ScopeAll)
	if err != nil {
		return err
	}
	fmt.Printf("  initial grade                      %d / %d\n", before.Score, before.Max)
	if lab.Format != labspec.FormatFlow && before.Score >= before.Max {
		return fmt.Errorf("scenario does not start broken: initial score %d/%d", before.Score, before.Max)
	}
	kcFile := filepath.Join(os.TempDir(), "labcluster-"+name+".kubeconfig")
	os.WriteFile(kcFile, kc, 0o600)
	if keep {
		fmt.Printf("  kubeconfig: %s\n", kcFile)
	} else {
		defer os.Remove(kcFile)
	}
	done = step("reference solution")
	for _, s := range lab.Solution {
		cmd := exec.CommandContext(ctx, "sh", lab.Path(s))
		cmd.Dir = lab.Dir
		cmd.Env = append(os.Environ(), "KUBECONFIG="+kcFile, "PATH="+binDir+":"+os.Getenv("PATH"))
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("solution %s: %v\n%s", s, err, out)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if line != "" {
				fmt.Printf("    | %s\n", line)
			}
		}
	}
	done()
	deadline := time.Now().Add(60 * time.Second)
	var after *grader.Result
	for {
		after, err = grader.Grade(ctx, lab, cl, grader.ScopeAll)
		if err != nil {
			return err
		}
		if after.Score == after.Max || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Second)
	}
	for _, ch := range after.Checks {
		mark := "✓"
		if !ch.Passed {
			mark = "✗"
		}
		h := ""
		if ch.Hidden {
			h = " (hidden)"
		}
		fmt.Printf("    %s %s%s %d/%d %s\n", mark, ch.Title, h, ch.Points, ch.Max, ch.Message)
	}
	fmt.Printf("  final grade                        %d / %d\n", after.Score, after.Max)
	if after.Score != after.Max {
		return fmt.Errorf("reference solution scored %d/%d", after.Score, after.Max)
	}
	fmt.Printf("PASS %s in %.1fs\n", lab.ID, time.Since(t0).Seconds())
	return nil
}
