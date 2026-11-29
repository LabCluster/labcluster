package labspec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadAuthors(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Ada-L.yaml", "name: Ada\nbio: Fixes schedulers.\nlinks:\n  - label: Blog\n    url: https://ada.example\n")
	write("_template.yaml", "name: ignored\n")
	got, err := LoadAuthors(dir)
	if err != nil {
		t.Fatal(err)
	}
	if a, ok := got["ada-l"]; !ok || a.Login != "Ada-L" || a.Name != "Ada" {
		t.Fatalf("got %+v", got)
	}

	write("bad name.yaml", "name: X\nbio: y\n")
	write("nobio.yaml", "name: X\n")
	write("http.yaml", "name: X\nbio: y\nlinks:\n  - label: Site\n    url: http://insecure.example\n")
	write("extra.yaml", "name: X\nbio: y\nemail: x@example.com\n")
	_, err = LoadAuthors(dir)
	for _, want := range []string{"bad name.yaml", "nobio.yaml", "http.yaml", "extra.yaml"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want an error naming %s, got %v", want, err)
		}
	}

	if m, err := LoadAuthors(filepath.Join(dir, "missing")); err != nil || len(m) != 0 {
		t.Fatalf("missing dir: %v %v", m, err)
	}
}

func TestLabsByAndAuthor(t *testing.T) {
	c := NewCatalog([]*Lab{{ID: "a", Authors: []string{"Ada-L"}}, {ID: "b", Authors: []string{"bob"}}, {ID: "c", Authors: []string{"ada-l", "bob"}}})
	c.Authors["ada-l"] = &Author{Login: "Ada-L", Name: "Ada"}
	if got := c.LabsBy("ADA-L"); len(got) != 2 || got[0].ID != "a" || got[1].ID != "c" {
		t.Fatalf("LabsBy: %v", got)
	}
	if _, ok := c.Author("Ada-l"); !ok {
		t.Fatal("Author lookup should be case-insensitive")
	}
}
