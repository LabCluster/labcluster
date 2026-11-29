// Package web is the LabCluster website and console: landing page, lab catalogue,
// playground, leaderboard, profiles, docs, the session workspace with its terminal
// proxy, and GitHub sign-in. Pages are rendered on the server from embedded
// templates, so a page is one HTML response plus one cached stylesheet.
package web

import (
	"compress/gzip"
	"context"
	"embed"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"

	"github.com/labcluster/labcluster/internal/kube"
	"github.com/labcluster/labcluster/internal/labspec"
	"github.com/labcluster/labcluster/internal/store"
)

//go:embed templates/*.html
var templateFS embed.FS

type Config struct {
	PublicURL      string // e.g. https://labcluster.dev; OAuth redirect, canonical URLs, sitemap
	RepoURL        string // e.g. https://github.com/<owner>/labcluster
	GitHubClientID string
	GitHubSecret   string
	DevLogin       bool // local development only: sign in without GitHub
	Limits         store.Limits
	GraceMinutes   int
	SecureCookies  bool
	MinAccountAge  time.Duration
}

type Server struct {
	Cfg     Config
	Store   *store.Store
	Host    *kube.Clients
	Catalog *labspec.Catalog
	Log     *slog.Logger

	tmpl   map[string]*template.Template
	oauth  *oauth2.Config
	assets assets
	docs   map[string]*docPage
	points store.LabPoints
	cache  ttlCache
	people contributors
}

type ctxKey int

const userKey ctxKey = 1

func (s *Server) Handler() (http.Handler, error) {
	if s.Log == nil {
		s.Log = slog.Default()
	}
	if s.Cfg.RepoURL == "" {
		s.Cfg.RepoURL = "https://github.com/labcluster/labcluster"
	}
	s.Cfg.PublicURL = strings.TrimRight(s.Cfg.PublicURL, "/")
	var err error
	if s.assets, err = loadAssets(); err != nil {
		return nil, err
	}
	if s.docs, err = loadDocs(); err != nil {
		return nil, err
	}
	if err := s.parseTemplates(); err != nil {
		return nil, err
	}
	s.points = store.LabPoints{}
	for _, l := range s.Catalog.Scored("") {
		s.points[l.ID] = l.Points()
	}
	if s.Cfg.GitHubClientID != "" {
		s.oauth = &oauth2.Config{
			ClientID: s.Cfg.GitHubClientID, ClientSecret: s.Cfg.GitHubSecret,
			Endpoint:    oauth2.Endpoint{AuthURL: "https://github.com/login/oauth/authorize", TokenURL: "https://github.com/login/oauth/access_token"},
			RedirectURL: s.Cfg.PublicURL + "/auth/github/callback",
			Scopes:      []string{"read:user", "user:email"},
		}
	}

	mux := http.NewServeMux()
	mux.Handle("GET /static/", s.assets)
	// Website
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /labs", s.labs)
	mux.HandleFunc("GET /labs/{id}", s.labPage)
	mux.HandleFunc("GET /playground", s.playground)
	mux.HandleFunc("GET /leaderboard", s.leaderboard)
	mux.HandleFunc("GET /u/{login}", s.profile)
	mux.HandleFunc("GET /contribute", s.contribute)
	mux.HandleFunc("GET /docs", s.doc)
	mux.HandleFunc("GET /docs/{slug}", s.doc)
	mux.HandleFunc("GET /resources", s.resources)
	mux.HandleFunc("GET /about", s.about)
	mux.HandleFunc("GET /authors/{login}", s.author)
	mux.HandleFunc("GET /sitemap.xml", s.sitemap)
	mux.HandleFunc("GET /robots.txt", s.robots)
	// Console
	mux.HandleFunc("GET /me", s.requireUser(s.me))
	mux.HandleFunc("POST /me/visibility", s.requireUser(s.setVisibility))
	mux.HandleFunc("POST /labs/{id}/start", s.requireUser(s.startLab))
	mux.HandleFunc("GET /s/{sid}", s.requireUser(s.workspace))
	mux.HandleFunc("/s/{sid}/term/", s.requireUser(s.terminalProxy))
	mux.HandleFunc("GET /api/sessions/{sid}", s.requireUser(s.sessionStatus))
	mux.HandleFunc("POST /api/sessions/{sid}/grade", s.requireUser(s.gradeSession))
	mux.HandleFunc("POST /api/sessions/{sid}/finish", s.requireUser(s.finishSession))
	// Sign-in
	mux.HandleFunc("GET /auth/github/login", s.githubLogin)
	mux.HandleFunc("GET /auth/github/callback", s.githubCallback)
	mux.HandleFunc("POST /auth/dev", s.devLogin)
	mux.HandleFunc("POST /auth/logout", s.logout)
	// Probes
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })
	mux.HandleFunc("GET /readyz", s.readyz)
	mux.HandleFunc("/", s.notFound)
	return s.withUser(s.sameOrigin(securityHeaders(compress(mux)))), nil
}

func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.Store.DB.PingContext(ctx); err != nil {
		http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		return
	}
	io.WriteString(w, "ok")
}

// ---------- middleware ----------

func isTerminal(r *http.Request) bool { return strings.Contains(r.URL.Path, "/term/") }

// csp allows only this origin, GitHub avatars, and inline speculation rules (used to
// prefetch same-site links so navigation feels instant in browsers that support it).
const csp = "default-src 'self'; img-src 'self' data: https://avatars.githubusercontent.com; " +
	"script-src 'self' 'inline-speculation-rules'; style-src 'self'; connect-src 'self'; " +
	"frame-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"

func securityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Referrer-Policy", "same-origin")
		if isTerminal(r) {
			// The terminal is ttyd's own page, embedded by the workspace on this origin.
			hd.Set("X-Frame-Options", "SAMEORIGIN")
		} else {
			hd.Set("X-Frame-Options", "DENY")
			hd.Set("Content-Security-Policy", csp)
		}
		h.ServeHTTP(w, r)
	})
}

// sameOrigin rejects cross-site state-changing requests (CSRF) and cross-site
// WebSocket upgrades to the terminal.
func (s *Server) sameOrigin(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws := strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
		if r.Method != http.MethodGet && r.Method != http.MethodHead || ws {
			origin := r.Header.Get("Origin")
			if origin == "" {
				origin = r.Header.Get("Referer")
			}
			if u, err := url.Parse(origin); origin == "" || err != nil || u.Host != r.Host {
				http.Error(w, "cross-origin request refused", http.StatusForbidden)
				return
			}
		}
		h.ServeHTTP(w, r)
	})
}

// compress gzips pages and API responses. Static files carry their own precompressed
// form, and the terminal is a WebSocket stream, so both are left alone.
func compress(h http.Handler) http.Handler {
	pool := sync.Pool{New: func() any { w, _ := gzip.NewWriterLevel(io.Discard, gzip.DefaultCompression); return w }}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isTerminal(r) || strings.HasPrefix(r.URL.Path, "/static/") || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			h.ServeHTTP(w, r)
			return
		}
		zw := pool.Get().(*gzip.Writer)
		defer pool.Put(zw)
		gw := &gzipWriter{ResponseWriter: w, zw: zw}
		defer gw.close()
		h.ServeHTTP(gw, r)
	})
}

type gzipWriter struct {
	http.ResponseWriter
	zw      *gzip.Writer
	started bool
	on      bool
}

func (g *gzipWriter) WriteHeader(code int) {
	if !g.started {
		g.started = true
		hd := g.Header()
		if code != http.StatusNoContent && code != http.StatusNotModified && hd.Get("Content-Encoding") == "" {
			g.on = true
			hd.Set("Content-Encoding", "gzip")
			hd.Add("Vary", "Accept-Encoding")
			hd.Del("Content-Length")
			g.zw.Reset(g.ResponseWriter)
		}
	}
	g.ResponseWriter.WriteHeader(code)
}

func (g *gzipWriter) Write(b []byte) (int, error) {
	if !g.started {
		if g.Header().Get("Content-Type") == "" {
			g.Header().Set("Content-Type", http.DetectContentType(b))
		}
		g.WriteHeader(http.StatusOK)
	}
	if g.on {
		return g.zw.Write(b)
	}
	return g.ResponseWriter.Write(b)
}

func (g *gzipWriter) close() {
	if g.on {
		g.zw.Close()
	}
}

// ---------- users ----------

const cookieName = "lc_session"

func (s *Server) withUser(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(cookieName); err == nil && c.Value != "" {
			if u, err := s.Store.UserByWebSession(r.Context(), c.Value); err == nil && u != nil {
				r = r.WithContext(context.WithValue(r.Context(), userKey, u))
			}
		}
		h.ServeHTTP(w, r)
	})
}

func userFrom(r *http.Request) *store.User {
	u, _ := r.Context().Value(userKey).(*store.User)
	return u
}

func (s *Server) requireUser(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if userFrom(r) == nil {
			if strings.HasPrefix(r.URL.Path, "/api/") || r.Method != http.MethodGet {
				http.Error(w, "sign in first", http.StatusUnauthorized)
				return
			}
			http.Redirect(w, r, "/auth/github/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
			return
		}
		h(w, r)
	}
}

// ---------- templates ----------

func (s *Server) funcs() template.FuncMap {
	return template.FuncMap{
		"asset":      s.assets.URL,
		"trackArt":   func(id string) template.HTML { return trackArt[id] },
		"trackTitle": func(id string) string { t, _ := labspec.LookupTrack(id); return t.Title },
		"trackNum": func(id string) string {
			if i := strings.Index(id, "-"); i > 0 {
				return id[:i]
			}
			return id
		},
		"formatName": func(f labspec.Format) string {
			return map[labspec.Format]string{"flow": "Guided", "scenario": "Break/fix", "timed-scenario": "Timed break/fix",
				"capstone": "Capstone", "playground": "Playground"}[f]
		},
		"title": func(s string) string {
			if s == "" {
				return s
			}
			return strings.ToUpper(s[:1]) + s[1:]
		},
		"visibleChecks": func(l *labspec.Lab) []labspec.Check {
			var out []labspec.Check
			for _, c := range l.Checks {
				if !c.Hidden {
					out = append(out, c)
				}
			}
			return out
		},
		"hiddenCount": func(l *labspec.Lab) int {
			n := 0
			for _, c := range l.Checks {
				if c.Hidden {
					n++
				}
			}
			return n
		},
		"seq":   func(n int) []int { return make([]int, n) },
		"date":  func(t time.Time) string { return t.Format("2 Jan 2006") },
		"lower": strings.ToLower,
		"code":  inlineCode,
		"edit":  s.editURL,
		// card bundles a lab with the viewer's progress for the "labcard" template.
		"card": func(l *labspec.Lab, progress map[string]store.Progress) map[string]any {
			return map[string]any{"Lab": l, "Progress": progress[l.ID]}
		},
		"avatarURL": func(u string) string {
			if strings.Contains(u, "?") {
				return u + "&s=64"
			}
			return u + "?s=64"
		},
	}
}

func (s *Server) parseTemplates() error {
	s.tmpl = map[string]*template.Template{}
	pages, err := fs.Glob(templateFS, "templates/*.html")
	if err != nil {
		return err
	}
	for _, p := range pages {
		name := strings.TrimSuffix(strings.TrimPrefix(p, "templates/"), ".html")
		if name == "layout" {
			continue
		}
		t, err := template.New("layout.html").Funcs(s.funcs()).ParseFS(templateFS, "templates/layout.html", p)
		if err != nil {
			return fmt.Errorf("template %s: %w", name, err)
		}
		s.tmpl[name] = t
	}
	return nil
}

// page is what every template receives.
type page struct {
	Title       string
	Description string
	Path        string // canonical path
	Nav         string
	User        *store.User
	DevMode     bool
	GitHub      bool
	RepoURL     string
	PublicURL   string
	Flash       string
	Data        any
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, name string, p page) {
	t, ok := s.tmpl[name]
	if !ok {
		http.Error(w, "no template "+name, http.StatusInternalServerError)
		return
	}
	p.User, p.DevMode, p.GitHub = userFrom(r), s.Cfg.DevLogin, s.oauth != nil
	p.RepoURL, p.PublicURL, p.Flash = s.Cfg.RepoURL, s.Cfg.PublicURL, r.URL.Query().Get("msg")
	if p.Path == "" {
		p.Path = r.URL.Path
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// Pages show who is signed in, so shared caches must not keep them.
	w.Header().Set("Cache-Control", "private, no-cache")
	w.WriteHeader(status)
	if err := t.Execute(w, p); err != nil {
		s.Log.Error("render", "template", name, "err", err)
	}
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusNotFound, "notfound", page{Title: "Page not found"})
}

var codeSpan = regexp.MustCompile("`([^`]+)`")

// inlineCode escapes s and renders `backtick` spans as <code>, for hints and goals.
func inlineCode(s string) template.HTML {
	return template.HTML(codeSpan.ReplaceAllString(template.HTMLEscapeString(s), "<code>$1</code>"))
}

// ---------- small cache for public, expensive queries ----------

type ttlCache struct {
	mu sync.Mutex
	m  map[string]cached
}

type cached struct {
	v   any
	exp time.Time
}

func (c *ttlCache) clear() {
	c.mu.Lock()
	c.m = nil
	c.mu.Unlock()
}

func (c *ttlCache) get(key string, ttl time.Duration, load func() (any, error)) (any, error) {
	c.mu.Lock()
	if e, ok := c.m[key]; ok && time.Now().Before(e.exp) {
		c.mu.Unlock()
		return e.v, nil
	}
	c.mu.Unlock()
	v, err := load()
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.m == nil {
		c.m = map[string]cached{}
	}
	c.m[key] = cached{v, time.Now().Add(ttl)}
	c.mu.Unlock()
	return v, nil
}
