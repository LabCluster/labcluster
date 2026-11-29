package web

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/labcluster/labcluster/api/v1alpha1"
	"github.com/labcluster/labcluster/internal/store"
)

const idAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

// newSessionID returns a DNS-label-safe id: the namespace is lab-<id>.
func newSessionID() string {
	b := make([]byte, 10)
	rand.Read(b)
	for i := range b {
		b[i] = idAlphabet[int(b[i])%len(idAlphabet)]
	}
	b[0] = idAlphabet[int(b[0])%26] // start with a letter
	return string(b)
}

func (s *Server) startLab(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	lab, ok := s.Catalog.Get(r.PathValue("id"))
	if !ok {
		s.notFound(w, r)
		return
	}
	if act, _ := s.Store.ActiveSession(r.Context(), u.ID); act != nil {
		http.Redirect(w, r, "/s/"+act.ID, http.StatusSeeOther)
		return
	}
	id := newSessionID()
	if err := s.Store.ReserveSession(r.Context(), u, id, lab.ID, s.Cfg.Limits); err != nil {
		var qe *store.QuotaError
		if errors.As(err, &qe) || errors.Is(err, store.ErrBanned) {
			http.Redirect(w, r, "/labs/"+lab.ID+"?msg="+url.QueryEscape(err.Error()), http.StatusSeeOther)
			return
		}
		s.Log.Error("reserve session", "err", err)
		http.Error(w, "could not start the session", 500)
		return
	}
	ls := &v1alpha1.LabSession{
		ObjectMeta: metav1.ObjectMeta{Name: id, Labels: map[string]string{"labcluster.dev/lab": lab.ID, "labcluster.dev/user-id": strconv.FormatInt(u.ID, 10)}},
		Spec: v1alpha1.LabSessionSpec{Lab: lab.ID, User: u.Login, UserID: strconv.FormatInt(u.ID, 10),
			TimeLimitMinutes: lab.TimeLimitMinutes, GraceMinutes: s.Cfg.GraceMinutes},
	}
	obj, _ := v1alpha1.ToUnstructured(ls)
	if _, err := s.Host.Dynamic.Resource(v1alpha1.GVR).Create(r.Context(), obj, metav1.CreateOptions{}); err != nil {
		s.Log.Error("create LabSession", "err", err)
		s.Store.UpdateSession(r.Context(), id, store.SessionUpdate{Phase: "Failed"})
		http.Error(w, "could not start the session", 500)
		return
	}
	s.Log.Info("session started", "session", id, "lab", lab.ID, "user", u.Login)
	http.Redirect(w, r, "/s/"+id, http.StatusSeeOther)
}

var errNotOwner = errors.New("not your session")

// ownSession loads the DB row and checks ownership.
func (s *Server) ownSession(r *http.Request) (*store.SessionRow, error) {
	row, err := s.Store.Session(r.Context(), r.PathValue("sid"))
	if err != nil {
		return nil, err
	}
	if row == nil || row.UserID != userFrom(r).ID {
		return nil, errNotOwner
	}
	return row, nil
}

func (s *Server) workspace(w http.ResponseWriter, r *http.Request) {
	row, err := s.ownSession(r)
	if err != nil {
		s.notFound(w, r)
		return
	}
	lab, ok := s.Catalog.Get(row.Lab)
	if !ok {
		s.notFound(w, r)
		return
	}
	hints, _ := json.Marshal(lab.Hints)
	nav := "labs"
	if lab.IsPlayground() {
		nav = "playground"
	}
	s.render(w, r, http.StatusOK, "workspace", page{Title: lab.Title, Nav: nav,
		Data: map[string]any{"Lab": lab, "Session": row, "HintsJSON": string(hints)}})
}

type stepView struct {
	Name    string  `json:"name"`
	State   string  `json:"state"`
	Seconds float64 `json:"seconds"`
	Message string  `json:"message,omitempty"`
}

type statusView struct {
	ID               string     `json:"id"`
	Lab              string     `json:"lab"`
	Phase            string     `json:"phase"`
	Message          string     `json:"message,omitempty"`
	Steps            []stepView `json:"steps"`
	ProvisionSeconds string     `json:"provisionSeconds,omitempty"`
	Elapsed          float64    `json:"elapsed"`
	ExpiresAt        *time.Time `json:"expiresAt,omitempty"`
	Now              time.Time  `json:"now"`
	GraceMinutes     int        `json:"graceMinutes"`
	GradePending     bool       `json:"gradePending"`
	Grade            any        `json:"grade,omitempty"`
	TerminalURL      string     `json:"terminalURL,omitempty"`
}

func (s *Server) sessionStatus(w http.ResponseWriter, r *http.Request) {
	row, err := s.ownSession(r)
	if err != nil {
		http.Error(w, "not found", 404)
		return
	}
	v := statusView{ID: row.ID, Lab: row.Lab, Phase: row.Phase, Now: time.Now().UTC()}
	u, err := s.Host.Dynamic.Resource(v1alpha1.GVR).Get(r.Context(), row.ID, metav1.GetOptions{})
	if err == nil {
		ls, err := v1alpha1.FromUnstructured(u)
		if err == nil {
			s.syncRow(r.Context(), row, ls)
			st := ls.Status
			v.Phase, v.Message, v.ProvisionSeconds, v.GraceMinutes = string(st.Phase), st.Message, st.ProvisionSeconds, ls.Spec.GraceMinutes
			if v.Phase == "" {
				v.Phase = string(v1alpha1.PhasePending)
			}
			v.Elapsed = time.Since(ls.CreationTimestamp.Time).Seconds()
			for _, sp := range st.Steps {
				sv := stepView{Name: sp.Name, State: sp.State, Message: ""}
				if sp.StartedAt != nil && sp.FinishedAt != nil {
					sv.Seconds = sp.FinishedAt.Sub(sp.StartedAt.Time).Seconds()
				}
				v.Steps = append(v.Steps, sv)
			}
			if st.ExpiresAt != nil {
				t := st.ExpiresAt.Time.UTC()
				v.ExpiresAt = &t
			}
			v.GradePending = ls.Spec.GradeRequests > st.ObservedGradeRequests && !v1alpha1.Phase(v.Phase).Terminal()
			if st.Grade != nil {
				v.Grade = st.Grade
			}
			if st.Phase == v1alpha1.PhaseReady && st.Terminal != "" {
				v.TerminalURL = "/s/" + row.ID + "/term/"
			}
		}
	} else if !apierrors.IsNotFound(err) {
		s.Log.Warn("get LabSession", "err", err)
	}
	if v.Grade == nil && row.Score.Valid {
		// Session object already garbage-collected: serve the stored result.
		var g any
		s.Store.DB.QueryRowContext(r.Context(), `SELECT grade FROM lab_sessions WHERE id=$1`, row.ID).Scan(jsonScanner{&g})
		v.Grade = g
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

type jsonScanner struct{ v *any }

func (j jsonScanner) Scan(src any) error {
	switch b := src.(type) {
	case []byte:
		return json.Unmarshal(b, j.v)
	case string:
		return json.Unmarshal([]byte(b), j.v)
	}
	return nil
}

// syncRow mirrors status into Postgres and records progress when a session ends.
func (s *Server) syncRow(ctx context.Context, row *store.SessionRow, ls *v1alpha1.LabSession) {
	st := ls.Status
	if st.Phase == "" {
		return
	}
	up := store.SessionUpdate{Phase: string(st.Phase)}
	if st.ReadyAt != nil {
		t := st.ReadyAt.Time
		up.ReadyAt = &t
	}
	if st.EndedAt != nil {
		t := st.EndedAt.Time
		up.EndedAt = &t
	}
	if f, err := strconv.ParseFloat(st.ProvisionSeconds, 64); err == nil {
		up.ProvisionSeconds = &f
	}
	if st.Grade != nil {
		sc, mx := st.Grade.Score, st.Grade.Max
		up.Score, up.Max, up.Grade = &sc, &mx, st.Grade
	}
	changed := string(st.Phase) != row.Phase || (st.Grade != nil && (!row.Score.Valid || int(row.Score.Int64) != st.Grade.Score))
	if !changed {
		return
	}
	if err := s.Store.UpdateSession(ctx, row.ID, up); err != nil {
		s.Log.Warn("sync session", "err", err)
		return
	}
	ended := st.Phase == v1alpha1.PhaseFinished || st.Phase == v1alpha1.PhaseExpired
	if st.Grade != nil && st.Grade.Max > 0 && ended && row.Phase != string(st.Phase) {
		if err := s.Store.RecordProgress(ctx, row.UserID, row.Lab, st.Grade.Score, st.Grade.Max); err != nil {
			s.Log.Error("record progress", "session", row.ID, "err", err)
		}
		s.cache.clear() // scores changed: refresh the leaderboard
	}
}

func (s *Server) patchSpec(ctx context.Context, id string, patch map[string]any) error {
	b, _ := json.Marshal(map[string]any{"spec": patch})
	_, err := s.Host.Dynamic.Resource(v1alpha1.GVR).Patch(ctx, id, types.MergePatchType, b, metav1.PatchOptions{})
	return err
}

func (s *Server) gradeSession(w http.ResponseWriter, r *http.Request) {
	row, err := s.ownSession(r)
	if err != nil {
		http.Error(w, "not found", 404)
		return
	}
	u, err := s.Host.Dynamic.Resource(v1alpha1.GVR).Get(r.Context(), row.ID, metav1.GetOptions{})
	if err != nil {
		http.Error(w, "session is not running", 409)
		return
	}
	ls, _ := v1alpha1.FromUnstructured(u)
	if ls.Status.Phase != v1alpha1.PhaseReady {
		http.Error(w, "session is not running", 409)
		return
	}
	if err := s.patchSpec(r.Context(), row.ID, map[string]any{"gradeRequests": ls.Spec.GradeRequests + 1}); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) finishSession(w http.ResponseWriter, r *http.Request) {
	row, err := s.ownSession(r)
	if err != nil {
		http.Error(w, "not found", 404)
		return
	}
	if err := s.patchSpec(r.Context(), row.ID, map[string]any{"finish": true}); err != nil && !apierrors.IsNotFound(err) {
		http.Error(w, err.Error(), 500)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// ---------- terminal proxy ----------

var proxies sync.Map // upstream → *httputil.ReverseProxy

func proxyFor(upstream string) (*httputil.ReverseProxy, error) {
	if p, ok := proxies.Load(upstream); ok {
		return p.(*httputil.ReverseProxy), nil
	}
	var target *url.URL
	tr := &http.Transport{ResponseHeaderTimeout: 30 * time.Second}
	if strings.HasPrefix(upstream, "unix://") {
		sock := strings.TrimPrefix(upstream, "unix://")
		target = &url.URL{Scheme: "http", Host: "ttyd"}
		tr.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		}
	} else {
		u, err := url.Parse(upstream)
		if err != nil {
			return nil, err
		}
		target = u
	}
	var user, pass string
	if target.User != nil {
		user = target.User.Username()
		pass, _ = target.User.Password()
		t := *target
		t.User = nil
		target = &t
	}
	p := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.URL.Path = pr.In.URL.Path // ttyd serves under the same base path
			pr.Out.URL.RawPath = pr.In.URL.RawPath
			pr.Out.Host = pr.In.Host // ttyd -O compares Origin with Host
			pr.Out.Header.Del("Cookie")
			pr.Out.Header.Del("Authorization")
			if user != "" {
				pr.Out.SetBasicAuth(user, pass)
			}
		},
		Transport:     tr,
		FlushInterval: -1,
	}
	proxies.Store(upstream, p)
	return p, nil
}

func (s *Server) terminalProxy(w http.ResponseWriter, r *http.Request) {
	row, err := s.ownSession(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	u, err := s.Host.Dynamic.Resource(v1alpha1.GVR).Get(r.Context(), row.ID, metav1.GetOptions{})
	if err != nil {
		http.Error(w, "session is not running", http.StatusConflict)
		return
	}
	ls, _ := v1alpha1.FromUnstructured(u)
	if ls.Status.Phase != v1alpha1.PhaseReady || ls.Status.Terminal == "" {
		http.Error(w, "session is not running", http.StatusConflict)
		return
	}
	p, err := proxyFor(ls.Status.Terminal)
	if err != nil {
		http.Error(w, "bad terminal upstream", 500)
		return
	}
	p.ServeHTTP(w, r)
}

// SyncLoop keeps the database in step with LabSession objects even when nobody has
// the workspace open, so a closed tab never leaves a learner locked out of quota.
func (s *Server) SyncLoop(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		s.syncAll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Server) syncAll(ctx context.Context) {
	rows, err := s.Store.ActiveSessions(ctx)
	if err != nil {
		s.Log.Warn("sync: list sessions", "err", err)
		return
	}
	for i := range rows {
		row := &rows[i]
		u, err := s.Host.Dynamic.Resource(v1alpha1.GVR).Get(ctx, row.ID, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			if time.Since(row.CreatedAt) > time.Minute {
				now := time.Now()
				s.Store.UpdateSession(ctx, row.ID, store.SessionUpdate{Phase: "Interrupted", EndedAt: &now})
				s.Log.Warn("sync: session object missing, marked interrupted", "session", row.ID)
			}
			continue
		}
		if err != nil {
			continue
		}
		if ls, err := v1alpha1.FromUnstructured(u); err == nil {
			s.syncRow(ctx, row, ls)
		}
	}
}
