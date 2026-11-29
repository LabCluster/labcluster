// Package controller reconciles LabSession objects:
//
//	namespace + guardrails → session cluster → nodes and runtime → lab setup →
//	fault injection → terminal → (grade on request) → final grade → teardown.
package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic/dynamicinformer"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/util/workqueue"

	"github.com/labcluster/labcluster/api/v1alpha1"
	"github.com/labcluster/labcluster/internal/grader"
	"github.com/labcluster/labcluster/internal/kube"
	"github.com/labcluster/labcluster/internal/labspec"
	"github.com/labcluster/labcluster/internal/session"
)

// Catalog resolves lab IDs.
type Catalog interface {
	Get(id string) (*labspec.Lab, bool)
}

type Controller struct {
	Host       *kube.Clients
	Labs       Catalog
	Provider   session.ClusterProvider
	Terminal   session.Terminal
	Guardrails session.Guardrails
	Workers    int
	Log        *slog.Logger
	// Retention is how long ended LabSession objects stay on the host before they are
	// deleted (the database row is the permanent record). Default 1h.
	Retention time.Duration

	queue workqueue.TypedRateLimitingInterface[string]
	mu    sync.Mutex
	kcs   map[string][]byte // session → session-cluster kubeconfig (also stored in a host Secret)
}

const fieldManager = "labcluster-controller"

// Run starts the informer and workers and blocks until ctx is cancelled.
func (c *Controller) Run(ctx context.Context) error {
	if c.Workers == 0 {
		c.Workers = 4
	}
	if c.Log == nil {
		c.Log = slog.Default()
	}
	if c.Retention == 0 {
		c.Retention = time.Hour
	}
	c.kcs = map[string][]byte{}
	c.queue = workqueue.NewTypedRateLimitingQueue(workqueue.DefaultTypedControllerRateLimiter[string]())
	defer c.queue.ShutDown()

	f := dynamicinformer.NewDynamicSharedInformerFactory(c.Host.Dynamic, 10*time.Minute)
	inf := f.ForResource(v1alpha1.GVR).Informer()
	enqueue := func(obj any) {
		if u, ok := obj.(*unstructured.Unstructured); ok {
			c.queue.Add(u.GetName())
		}
	}
	inf.AddEventHandler(cache.ResourceEventHandlerFuncs{AddFunc: enqueue, UpdateFunc: func(_, n any) { enqueue(n) }})
	f.Start(ctx.Done())
	if !cache.WaitForCacheSync(ctx.Done(), inf.HasSynced) {
		return fmt.Errorf("informer did not sync")
	}
	c.Log.Info("controller started", "workers", c.Workers)
	var wg sync.WaitGroup
	for i := 0; i < c.Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for c.next(ctx) {
			}
		}()
	}
	<-ctx.Done()
	c.queue.ShutDown()
	wg.Wait()
	return nil
}

func (c *Controller) next(ctx context.Context) bool {
	name, quit := c.queue.Get()
	if quit {
		return false
	}
	defer c.queue.Done(name)
	requeue, err := c.reconcile(ctx, name)
	switch {
	case err != nil:
		c.Log.Error("reconcile failed", "session", name, "err", err)
		c.queue.AddRateLimited(name)
	case requeue > 0:
		c.queue.Forget(name)
		c.queue.AddAfter(name, requeue)
	default:
		c.queue.Forget(name)
	}
	return true
}

func (c *Controller) get(ctx context.Context, name string) (*v1alpha1.LabSession, error) {
	u, err := c.Host.Dynamic.Resource(v1alpha1.GVR).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	return v1alpha1.FromUnstructured(u)
}

func (c *Controller) patchStatus(ctx context.Context, name string, st *v1alpha1.LabSessionStatus) error {
	b, err := json.Marshal(map[string]any{"status": st})
	if err != nil {
		return err
	}
	_, err = c.Host.Dynamic.Resource(v1alpha1.GVR).Patch(ctx, name, types.MergePatchType, b, metav1.PatchOptions{FieldManager: fieldManager}, "status")
	return err
}

func (c *Controller) reconcile(ctx context.Context, name string) (time.Duration, error) {
	ls, err := c.get(ctx, name)
	if apierrors.IsNotFound(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if ls.DeletionTimestamp != nil {
		if err := c.teardown(ctx, ls); err != nil {
			return 0, err
		}
		return 0, c.setFinalizer(ctx, ls, false)
	}
	if !hasFinalizer(ls) {
		if err := c.setFinalizer(ctx, ls, true); err != nil {
			return 0, err
		}
	}
	switch ls.Status.Phase {
	case "", v1alpha1.PhasePending:
		return c.provision(ctx, ls)
	case v1alpha1.PhaseProvisioning:
		// The controller restarted mid-provision. Clean up and let the learner restart.
		c.teardown(ctx, ls)
		ls.Status.Phase = v1alpha1.PhaseInterrupted
		ls.Status.Message = "Provisioning was interrupted. Start the lab again; nothing was lost."
		ls.Status.TornDown = true
		now := metav1.Now()
		ls.Status.EndedAt = &now
		return 0, c.patchStatus(ctx, ls.Name, &ls.Status)
	case v1alpha1.PhaseReady:
		return c.active(ctx, ls)
	default:
		if !ls.Status.TornDown {
			if err := c.teardown(ctx, ls); err != nil {
				return 0, err
			}
			ls.Status.TornDown = true
			return c.Retention, c.patchStatus(ctx, ls.Name, &ls.Status)
		}
		ended := ls.CreationTimestamp.Time
		if ls.Status.EndedAt != nil {
			ended = ls.Status.EndedAt.Time
		}
		if wait := time.Until(ended.Add(c.Retention)); wait > 0 {
			return wait, nil
		}
		err := c.Host.Dynamic.Resource(v1alpha1.GVR).Delete(ctx, ls.Name, metav1.DeleteOptions{})
		if apierrors.IsNotFound(err) {
			return 0, nil
		}
		return 0, err
	}
}

func hasFinalizer(ls *v1alpha1.LabSession) bool {
	for _, f := range ls.Finalizers {
		if f == v1alpha1.Finalizer {
			return true
		}
	}
	return false
}

func (c *Controller) setFinalizer(ctx context.Context, ls *v1alpha1.LabSession, on bool) error {
	var fs []string
	for _, f := range ls.Finalizers {
		if f != v1alpha1.Finalizer {
			fs = append(fs, f)
		}
	}
	if on {
		fs = append(fs, v1alpha1.Finalizer)
	}
	b, _ := json.Marshal(map[string]any{"metadata": map[string]any{"finalizers": fs, "resourceVersion": ls.ResourceVersion}})
	_, err := c.Host.Dynamic.Resource(v1alpha1.GVR).Patch(ctx, ls.Name, types.MergePatchType, b, metav1.PatchOptions{FieldManager: fieldManager})
	if apierrors.IsNotFound(err) {
		return nil
	}
	return err
}

var stepNames = []string{
	"Namespace, ResourceQuota, LimitRange, NetworkPolicy",
	"Session cluster",
	"Nodes and container runtime",
	"Lab setup manifests",
	"Fault injection",
	"Terminal",
}

func (c *Controller) provision(ctx context.Context, ls *v1alpha1.LabSession) (time.Duration, error) {
	start := time.Now()
	lab, ok := c.Labs.Get(ls.Spec.Lab)
	if !ok {
		return 0, c.fail(ctx, ls, fmt.Sprintf("unknown lab %q", ls.Spec.Lab))
	}
	prov := c.Provider
	st := &ls.Status
	st.Phase = v1alpha1.PhaseProvisioning
	st.Namespace = session.NamespaceName(ls.Name)
	st.Provider = prov.Name()
	st.Steps = nil
	for _, n := range stepNames {
		st.Steps = append(st.Steps, v1alpha1.Step{Name: n, State: "pending"})
	}
	if err := c.patchStatus(ctx, ls.Name, st); err != nil {
		return 0, err
	}
	pctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()

	var kubeconfig []byte
	steps := []func() error{
		func() error {
			return c.Host.Apply(pctx, session.HostObjects(ls.Name, ls.Spec.User, lab.ID, c.Guardrails), fieldManager)
		},
		func() error {
			kc, err := prov.Create(pctx, ls.Name, lab)
			if err != nil {
				return err
			}
			kubeconfig = kc
			return c.storeKubeconfig(pctx, ls.Name, kc)
		},
		func() error { return prov.Prepare(pctx, ls.Name, lab, kubeconfig) },
		func() error { return c.applyLabFiles(pctx, kubeconfig, lab, lab.Setup, "labcluster-setup") },
		func() error { return c.applyLabFiles(pctx, kubeconfig, lab, lab.Faults, "labcluster-faults") },
		func() error {
			up, err := c.Terminal.Start(pctx, ls.Name, lab, kubeconfig)
			st.Terminal = up
			return err
		},
	}
	for i, step := range steps {
		now := metav1.Now()
		st.Steps[i].State, st.Steps[i].StartedAt = "running", &now
		_ = c.patchStatus(ctx, ls.Name, st)
		err := step()
		done := metav1.Now()
		st.Steps[i].FinishedAt = &done
		if err != nil {
			st.Steps[i].State, st.Steps[i].Message = "failed", err.Error()
			c.Log.Error("provision step failed", "session", ls.Name, "step", stepNames[i], "err", err)
			c.teardown(ctx, ls)
			st.TornDown = true
			return 0, c.fail(ctx, ls, "Provisioning failed at: "+stepNames[i])
		}
		st.Steps[i].State = "done"
	}
	now := metav1.Now()
	exp := metav1.NewTime(now.Add(time.Duration(ls.Spec.TimeLimitMinutes) * time.Minute))
	st.Phase, st.ReadyAt, st.ExpiresAt = v1alpha1.PhaseReady, &now, &exp
	st.ProvisionSeconds = fmt.Sprintf("%.1f", time.Since(start).Seconds())
	st.Message = ""
	c.Log.Info("session ready", "session", ls.Name, "lab", lab.ID, "provider", prov.Name(), "seconds", st.ProvisionSeconds)
	if err := c.patchStatus(ctx, ls.Name, st); err != nil {
		return 0, err
	}
	return time.Until(exp.Time), nil
}

func (c *Controller) applyLabFiles(ctx context.Context, kubeconfig []byte, lab *labspec.Lab, files []string, manager string) error {
	if len(files) == 0 {
		return nil
	}
	cl, err := kube.FromKubeconfig(kubeconfig)
	if err != nil {
		return err
	}
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = lab.Path(f)
	}
	return cl.ApplyFiles(ctx, paths, manager)
}

func (c *Controller) fail(ctx context.Context, ls *v1alpha1.LabSession, msg string) error {
	ls.Status.Phase = v1alpha1.PhaseFailed
	ls.Status.Message = msg
	now := metav1.Now()
	ls.Status.EndedAt = &now
	return c.patchStatus(ctx, ls.Name, &ls.Status)
}

// active handles a ready session: grade requests, finish and expiry.
func (c *Controller) active(ctx context.Context, ls *v1alpha1.LabSession) (time.Duration, error) {
	st := &ls.Status
	lab, ok := c.Labs.Get(ls.Spec.Lab)
	if !ok {
		return 0, c.fail(ctx, ls, "lab no longer in catalogue")
	}
	hardEnd := st.ExpiresAt.Add(time.Duration(ls.Spec.GraceMinutes) * time.Minute)
	expired := time.Now().After(hardEnd)
	if ls.Spec.GradeRequests > st.ObservedGradeRequests || ls.Spec.Finish || expired {
		res, err := c.grade(ctx, ls.Name, lab)
		if err != nil {
			c.Log.Warn("grade failed", "session", ls.Name, "err", err)
			st.Message = "Grading failed: " + err.Error()
		} else {
			st.Grade, st.Message = res, ""
		}
		st.ObservedGradeRequests = ls.Spec.GradeRequests
	}
	if ls.Spec.Finish || expired {
		now := metav1.Now()
		st.EndedAt = &now
		st.Phase = v1alpha1.PhaseFinished
		if expired && !ls.Spec.Finish {
			st.Phase = v1alpha1.PhaseExpired
		}
		if err := c.patchStatus(ctx, ls.Name, st); err != nil {
			return 0, err
		}
		if err := c.teardown(ctx, ls); err != nil {
			return 5 * time.Second, err
		}
		st.TornDown = true
		return 0, c.patchStatus(ctx, ls.Name, st)
	}
	if err := c.patchStatus(ctx, ls.Name, st); err != nil {
		return 0, err
	}
	return time.Until(hardEnd) + time.Second, nil
}

func (c *Controller) grade(ctx context.Context, name string, lab *labspec.Lab) (*grader.Result, error) {
	kc, err := c.kubeconfig(ctx, name)
	if err != nil {
		return nil, err
	}
	cl, err := kube.FromKubeconfig(kc)
	if err != nil {
		return nil, err
	}
	gctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	return grader.Grade(gctx, lab, cl, grader.ScopeAll)
}

func (c *Controller) teardown(ctx context.Context, ls *v1alpha1.LabSession) error {
	if c.Terminal != nil {
		c.Terminal.Stop(ctx, ls.Name)
	}
	if err := c.Provider.Delete(ctx, ls.Name); err != nil {
		c.Log.Warn("session cluster delete failed", "session", ls.Name, "err", err)
	}
	c.mu.Lock()
	delete(c.kcs, ls.Name)
	c.mu.Unlock()
	err := c.Host.Kube.CoreV1().Namespaces().Delete(ctx, session.NamespaceName(ls.Name), metav1.DeleteOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	c.Log.Info("session torn down", "session", ls.Name)
	return nil
}

func (c *Controller) storeKubeconfig(ctx context.Context, name string, kc []byte) error {
	c.mu.Lock()
	c.kcs[name] = kc
	c.mu.Unlock()
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "session-kubeconfig", Namespace: session.NamespaceName(name)},
		Data:       map[string][]byte{"config": kc},
	}
	_, err := c.Host.Kube.CoreV1().Secrets(sec.Namespace).Create(ctx, sec, metav1.CreateOptions{FieldManager: fieldManager})
	if apierrors.IsAlreadyExists(err) {
		_, err = c.Host.Kube.CoreV1().Secrets(sec.Namespace).Update(ctx, sec, metav1.UpdateOptions{FieldManager: fieldManager})
	}
	return err
}

func (c *Controller) kubeconfig(ctx context.Context, name string) ([]byte, error) {
	c.mu.Lock()
	kc, ok := c.kcs[name]
	c.mu.Unlock()
	if ok {
		return kc, nil
	}
	sec, err := c.Host.Kube.CoreV1().Secrets(session.NamespaceName(name)).Get(ctx, "session-kubeconfig", metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("session kubeconfig: %w", err)
	}
	c.mu.Lock()
	c.kcs[name] = sec.Data["config"]
	c.mu.Unlock()
	return sec.Data["config"], nil
}
