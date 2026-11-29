package web

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/labcluster/labcluster/internal/store"
)

const sessionTTL = 14 * 24 * time.Hour

func randState() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// localPath accepts only same-site paths as a post-sign-in destination.
func localPath(p string) string {
	if p == "" || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "/\\") || strings.HasPrefix(p, "/auth/") {
		return "/labs"
	}
	return p
}

func (s *Server) setCookie(w http.ResponseWriter, name, value, path string, maxAge time.Duration) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: path, HttpOnly: true, Secure: s.Cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode, MaxAge: int(maxAge.Seconds())})
}

func (s *Server) signIn(w http.ResponseWriter, r *http.Request, u *store.User, next string) {
	tok, err := s.Store.NewWebSession(r.Context(), u.ID, sessionTTL)
	if err != nil {
		http.Error(w, "could not start a session", http.StatusInternalServerError)
		return
	}
	s.setCookie(w, cookieName, tok, "/", sessionTTL)
	http.Redirect(w, r, localPath(next), http.StatusSeeOther)
}

func (s *Server) githubLogin(w http.ResponseWriter, r *http.Request) {
	next := localPath(r.URL.Query().Get("next"))
	if s.oauth == nil {
		if s.Cfg.DevLogin {
			http.Redirect(w, r, "/?msg="+url.QueryEscape("Use the dev sign-in at the top of the page."), http.StatusSeeOther)
			return
		}
		http.Error(w, "GitHub sign-in is not configured on this instance", http.StatusServiceUnavailable)
		return
	}
	state := randState()
	s.setCookie(w, "lc_oauth", state, "/auth/github", 10*time.Minute)
	s.setCookie(w, "lc_next", url.QueryEscape(next), "/auth/github", 10*time.Minute)
	http.Redirect(w, r, s.oauth.AuthCodeURL(state), http.StatusFound)
}

type ghUser struct {
	ID          int64     `json:"id"`
	Login       string    `json:"login"`
	Name        string    `json:"name"`
	AvatarURL   string    `json:"avatar_url"`
	CreatedAt   time.Time `json:"created_at"`
	PublicRepos int       `json:"public_repos"`
}

type ghEmail struct {
	Email    string `json:"email"`
	Verified bool   `json:"verified"`
	Primary  bool   `json:"primary"`
}

func (s *Server) githubCallback(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie("lc_oauth")
	if s.oauth == nil || err != nil || c.Value == "" || c.Value != r.URL.Query().Get("state") {
		http.Error(w, "sign-in state mismatch; please try again", http.StatusBadRequest)
		return
	}
	next := "/labs"
	if nc, err := r.Cookie("lc_next"); err == nil {
		if v, err := url.QueryUnescape(nc.Value); err == nil {
			next = v
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	tok, err := s.oauth.Exchange(ctx, r.URL.Query().Get("code"))
	if err != nil {
		http.Error(w, "GitHub sign-in failed", http.StatusBadGateway)
		return
	}
	hc := s.oauth.Client(ctx, tok)
	var gu ghUser
	if err := getJSON(hc, "https://api.github.com/user", &gu); err != nil {
		http.Error(w, "could not read your GitHub profile", http.StatusBadGateway)
		return
	}
	var emails []ghEmail
	_ = getJSON(hc, "https://api.github.com/user/emails", &emails)
	if ok, why := Eligible(gu, emails, s.Cfg.MinAccountAge, time.Now()); !ok {
		http.Redirect(w, r, "/?msg="+url.QueryEscape(why), http.StatusSeeOther)
		return
	}
	u, err := s.Store.UpsertUser(ctx, store.User{GitHubID: gu.ID, Login: gu.Login, Name: gu.Name, AvatarURL: gu.AvatarURL})
	if err != nil {
		s.Log.Error("save user", "err", err)
		http.Error(w, "could not save your account", http.StatusInternalServerError)
		return
	}
	s.signIn(w, r, u, next)
}

// Eligible keeps the labs free by limiting throwaway accounts: a GitHub account older
// than minAge, or a verified email plus at least one public repository.
func Eligible(u ghUser, emails []ghEmail, minAge time.Duration, now time.Time) (bool, string) {
	if now.Sub(u.CreatedAt) >= minAge {
		return true, ""
	}
	for _, e := range emails {
		if e.Verified && u.PublicRepos >= 1 {
			return true, ""
		}
	}
	return false, "To keep the labs free, new GitHub accounts need a verified email and at least one public repository, or to be 30 days old."
}

func getJSON(hc *http.Client, u string, v any) error {
	req, _ := http.NewRequest(http.MethodGet, u, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", u, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

// devLogin signs in a local user without GitHub. Only enabled by `labcluster dev`.
func (s *Server) devLogin(w http.ResponseWriter, r *http.Request) {
	if !s.Cfg.DevLogin {
		http.NotFound(w, r)
		return
	}
	login := strings.TrimSpace(r.FormValue("login"))
	if login == "" || len(login) > 39 {
		login = "dev"
	}
	var id int64 = 1_000_000_000
	for _, c := range login {
		id = id*31 + int64(c)
	}
	if id < 0 {
		id = -id
	}
	u, err := s.Store.UpsertUser(r.Context(), store.User{GitHubID: id, Login: login, Name: login})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.signIn(w, r, u, r.FormValue("next"))
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.Store.DeleteWebSession(r.Context(), c.Value)
	}
	s.setCookie(w, cookieName, "", "/", -time.Second)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
