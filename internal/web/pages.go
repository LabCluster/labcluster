package web

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/labcluster/labcluster/internal/labspec"
	"github.com/labcluster/labcluster/internal/store"
)

type trackRow struct {
	labspec.Track
	Count int
}

func (s *Server) tracks() []trackRow {
	var rows []trackRow
	for _, t := range labspec.Tracks {
		rows = append(rows, trackRow{t, len(s.Catalog.Scored(t.ID))})
	}
	return rows
}

// testimonials are the two community quotes the project may show (PRODUCT.md, Evidence on Hand).
var testimonials = []string{
	"Learn Kubernetes by doing, not just watching. Having my own cluster makes every lesson hands-on.",
	"Real-world challenges, hands-on debugging and instant evaluation. Learning infrastructure has never felt this practical.",
}

// labAuthors lists every author named by a lab or playground in the catalogue.
func (s *Server) labAuthors() []string {
	var out []string
	for _, l := range append(s.Catalog.Scored(""), s.Catalog.Playgrounds()...) {
		out = append(out, l.Authors...)
	}
	return out
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	stats, _ := s.cache.get("stats", time.Minute, func() (any, error) { return s.Store.CommunityStats(r.Context()) })
	top, _ := s.cache.get("top5", 30*time.Second, func() (any, error) {
		return s.Store.Leaderboard(r.Context(), s.points, time.Time{}, 5)
	})
	scored := s.Catalog.Scored("")
	featured := scored
	if len(featured) > 3 {
		featured = featured[:3]
	}
	s.render(w, r, http.StatusOK, "home", page{
		Description: "Free, hands-on labs for Kubernetes and GPU infrastructure. Fix real failures in your own cluster, in the browser, graded automatically.",
		Data: map[string]any{
			"Labs": len(scored), "Playgrounds": len(s.Catalog.Playgrounds()), "Tracks": s.tracks(),
			"Featured": featured, "Stats": stats, "Top": top, "Contributors": s.people.count(s.Cfg.RepoURL, s.labAuthors()),
			"Testimonials": testimonials,
		},
	})
}

func (s *Server) labs(w http.ResponseWriter, r *http.Request) {
	track := r.URL.Query().Get("track")
	cur, ok := labspec.LookupTrack(track)
	if track != "" && !ok {
		s.notFound(w, r)
		return
	}
	var progress map[string]store.Progress
	if u := userFrom(r); u != nil {
		progress, _ = s.Store.Progress(r.Context(), u.ID)
	}
	title, desc := "Labs", "Break/fix scenarios and guided labs for Kubernetes and GPU infrastructure."
	if ok {
		title, desc = cur.Title+" labs", cur.Blurb
	}
	s.render(w, r, http.StatusOK, "labs", page{Title: title, Description: desc, Nav: "labs", Data: map[string]any{
		"Tracks": s.tracks(), "Track": track, "Current": cur, "Labs": s.Catalog.Scored(track),
		"All": len(s.Catalog.Scored("")), "Progress": progress,
	}})
}

func (s *Server) labPage(w http.ResponseWriter, r *http.Request) {
	lab, ok := s.Catalog.Get(r.PathValue("id"))
	if !ok {
		s.notFound(w, r)
		return
	}
	data := map[string]any{"Lab": lab, "Limits": s.Cfg.Limits, "Grace": s.Cfg.GraceMinutes}
	if u := userFrom(r); u != nil {
		if a, t, g, err := s.Store.Usage(r.Context(), u.ID); err == nil {
			data["Active"], data["Today"], data["Global"] = a, t, g
		}
		if act, _ := s.Store.ActiveSession(r.Context(), u.ID); act != nil {
			data["ActiveSession"] = act
		}
		if p, _ := s.Store.Progress(r.Context(), u.ID); p != nil {
			data["Progress"] = p[lab.ID]
		}
	}
	nav := "labs"
	if lab.IsPlayground() {
		nav = "playground"
	}
	s.render(w, r, http.StatusOK, "lab", page{Title: lab.Title, Description: lab.Summary, Nav: nav, Data: data})
}

func (s *Server) playground(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "playground", page{Title: "Playground", Nav: "playground",
		Description: "A cluster of your own with GPU and CPU nodes, no goals and no grading. Try anything.",
		Data:        map[string]any{"Playgrounds": s.Catalog.Playgrounds()}})
}

func (s *Server) leaderboard(w http.ResponseWriter, r *http.Request) {
	period := r.URL.Query().Get("period")
	since := time.Time{}
	if period == "30d" {
		since = time.Now().Add(-30 * 24 * time.Hour)
	} else {
		period = "all"
	}
	rows, err := s.cache.get("lb-"+period, 30*time.Second, func() (any, error) {
		return s.Store.Leaderboard(r.Context(), s.points, since, 100)
	})
	if err != nil {
		s.Log.Error("leaderboard", "err", err)
	}
	data := map[string]any{"Rows": rows, "Period": period}
	if u := userFrom(r); u != nil {
		data["Mine"], _ = s.Store.StandingOf(r.Context(), s.points, u.ID)
	}
	s.render(w, r, http.StatusOK, "leaderboard", page{Title: "Leaderboard", Nav: "leaderboard",
		Description: "Learners ranked by the labs they have solved. Harder labs are worth more.", Data: data})
}

type profileLab struct {
	Lab      *labspec.Lab
	Progress store.Progress
	Earned   int
}

func (s *Server) profile(w http.ResponseWriter, r *http.Request) {
	u, err := s.Store.UserByLogin(r.Context(), r.PathValue("login"))
	me := userFrom(r)
	self := u != nil && me != nil && me.ID == u.ID
	if err != nil || u == nil || u.Banned || (!u.Public && !self) {
		s.notFound(w, r)
		return
	}
	progress, _ := s.Store.Progress(r.Context(), u.ID)
	var done, tried []profileLab
	for _, l := range s.Catalog.Scored("") {
		p, ok := progress[l.ID]
		if !ok || p.Max == 0 {
			continue
		}
		pl := profileLab{Lab: l, Progress: p, Earned: l.Points() * p.Best / p.Max}
		if p.Completed {
			done = append(done, pl)
		} else {
			tried = append(tried, pl)
		}
	}
	sort.Slice(done, func(i, j int) bool { return done[i].Earned > done[j].Earned })
	standing, _ := s.Store.StandingOf(r.Context(), s.points, u.ID)
	data := map[string]any{"Profile": u, "Self": self, "Done": done, "Tried": tried, "Standing": standing}
	if self {
		data["Active"], _ = s.Store.ActiveSession(r.Context(), u.ID)
	}
	name := u.Login
	if u.Name != "" {
		name = u.Name
	}
	s.render(w, r, http.StatusOK, "profile", page{Title: name + " (@" + u.Login + ")",
		Description: fmt.Sprintf("%s's labs on LabCluster.", name), Data: data})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/u/"+userFrom(r).Login, http.StatusSeeOther)
}

func (s *Server) setVisibility(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	if err := s.Store.SetPublic(r.Context(), u.ID, r.FormValue("public") == "true"); err != nil {
		http.Error(w, "could not save", http.StatusInternalServerError)
		return
	}
	s.cache.clear() // the leaderboard changes with it
	http.Redirect(w, r, "/u/"+u.Login, http.StatusSeeOther)
}

func (s *Server) contribute(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "contribute", page{Title: "Contribute", Nav: "contribute",
		Description: "Write a lab in YAML, test it locally, open a pull request. Every lab is credited to its authors.",
		Data:        map[string]any{"Tracks": s.tracks()}})
}

func (s *Server) doc(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	d, ok := s.docs[slug]
	if !ok || slug == "resources" {
		s.notFound(w, r)
		return
	}
	var nav []*docPage
	for _, sl := range docOrder {
		nav = append(nav, s.docs[sl])
	}
	title := d.Title
	if slug == "" {
		title = "Documentation"
	}
	s.render(w, r, http.StatusOK, "docs", page{Title: title, Description: d.Summary, Nav: "docs",
		Data: map[string]any{"Doc": d, "Docs": nav, "Index": s.docs[""]}})
}

func (s *Server) resources(w http.ResponseWriter, r *http.Request) {
	d := s.docs["resources"]
	s.render(w, r, http.StatusOK, "resources", page{Title: d.Title, Description: d.Summary, Nav: "resources", Data: d})
}

func (s *Server) about(w http.ResponseWriter, r *http.Request) {
	people := s.people.list(s.Cfg.RepoURL, s.labAuthors(), func(login string) bool { _, ok := s.Catalog.Author(login); return ok })
	s.render(w, r, http.StatusOK, "about", page{Title: "About", Nav: "about",
		Description: "LabCluster is built in the open by the engineers who use it. Meet the people behind the labs.",
		Data:        map[string]any{"People": people}})
}

// author shows a contributor's page: their profile from labs/_authors/<login>.yaml when they
// wrote one, and every lab that credits them. Anyone credited or contributing has a page.
func (s *Server) author(w http.ResponseWriter, r *http.Request) {
	login := r.PathValue("login")
	labs := s.Catalog.LabsBy(login)
	profile, hasProfile := s.Catalog.Author(login)
	var person *Person
	for _, p := range s.people.list(s.Cfg.RepoURL, s.labAuthors(), func(string) bool { return false }) {
		if strings.EqualFold(p.Login, login) {
			p := p
			person = &p
			break
		}
	}
	if person == nil && !hasProfile {
		s.notFound(w, r)
		return
	}
	if person == nil {
		person = &Person{Login: profile.Login, Avatar: "https://avatars.githubusercontent.com/" + url.PathEscape(profile.Login) + "?s=192"}
	}
	name := person.Login
	if hasProfile {
		name = profile.Name
	}
	s.render(w, r, http.StatusOK, "author", page{Title: name, Nav: "about",
		Description: name + " on LabCluster: the labs they wrote.",
		Data:        map[string]any{"Person": person, "Profile": profile, "HasProfile": hasProfile, "Labs": labs}})
}

func (s *Server) robots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintf(w, "User-agent: *\nDisallow: /s/\nDisallow: /api/\nDisallow: /auth/\nDisallow: /me\nSitemap: %s/sitemap.xml\n", s.Cfg.PublicURL)
}

func (s *Server) sitemap(w http.ResponseWriter, r *http.Request) {
	type loc struct {
		Loc string `xml:"loc"`
	}
	paths := []string{"/", "/labs", "/playground", "/leaderboard", "/contribute", "/docs", "/resources", "/about"}
	for _, a := range s.Catalog.Authors {
		paths = append(paths, "/authors/"+a.Login)
	}
	for _, t := range labspec.Tracks {
		paths = append(paths, "/labs?track="+t.ID)
	}
	for _, l := range s.Catalog.Labs {
		paths = append(paths, "/labs/"+l.ID)
	}
	for _, sl := range docOrder {
		paths = append(paths, "/docs/"+sl)
	}
	var urls []loc
	for _, p := range paths {
		urls = append(urls, loc{s.Cfg.PublicURL + p})
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Write([]byte(xml.Header))
	enc := xml.NewEncoder(w)
	enc.Encode(struct {
		XMLName xml.Name `xml:"urlset"`
		NS      string   `xml:"xmlns,attr"`
		URLs    []loc    `xml:"url"`
	}{NS: "http://www.sitemaps.org/schemas/sitemap/0.9", URLs: urls})
}

// edit links a docs page to its source on GitHub.
func (s *Server) editURL(file string) string {
	return strings.TrimRight(s.Cfg.RepoURL, "/") + "/edit/main/" + file
}
