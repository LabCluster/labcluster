package web

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/labcluster/labcluster/internal/labspec"
)

// TestPublicPagesRender renders every page that needs no database, so a broken
// template, a missing doc or an invalid lab fails in CI rather than in production.
func TestPublicPagesRender(t *testing.T) {
	labs, err := labspec.LoadAll(filepath.Join("..", "..", "labs"))
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Catalog: labspec.NewCatalog(labs), Cfg: Config{PublicURL: "https://labcluster.example"}}
	h, err := s.Handler()
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{"/labs", "/labs?track=2-gpu-scheduling", "/playground", "/contribute", "/docs", "/resources", "/about", "/sitemap.xml", "/robots.txt"}
	for _, sl := range docOrder {
		paths = append(paths, "/docs/"+sl)
	}
	for _, l := range labs {
		paths = append(paths, "/labs/"+l.ID)
	}
	for _, p := range paths {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s: %d %s", p, rec.Code, rec.Body.String())
			continue
		}
		if strings.HasSuffix(p, ".xml") || strings.HasSuffix(p, ".txt") {
			continue
		}
		if body := rec.Body.String(); !strings.Contains(body, "</html>") || strings.Contains(body, "style=") {
			t.Errorf("GET %s: incomplete page or an inline style (the CSP forbids them)", p)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/no-such-page", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown page: %d", rec.Code)
	}
}
