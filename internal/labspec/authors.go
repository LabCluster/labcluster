package labspec

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"sigs.k8s.io/yaml"
)

// Author is a lab author's public profile: labs/_authors/<github-login>.yaml, written by the
// author in the same pull request as their first lab. It is optional; an author without one
// still gets a page with their GitHub avatar and their labs.
type Author struct {
	Login    string       `json:"-"`
	Name     string       `json:"name"`
	Bio      string       `json:"bio"`
	Location string       `json:"location,omitempty"`
	Links    []AuthorLink `json:"links,omitempty"`
}

// AuthorLink is one link on an author page, such as a blog, LinkedIn or Mastodon.
type AuthorLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// Validate reports every problem with the profile.
func (a *Author) Validate() []string {
	var errs []string
	add := func(f string, v ...any) { errs = append(errs, fmt.Sprintf(f, v...)) }
	if !githubRe.MatchString(a.Login) {
		add("the file name must be a GitHub username: %q", a.Login)
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(a.Name)); n == 0 || n > 80 {
		add("name is required and at most 80 characters")
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(a.Bio)); n == 0 || n > 600 {
		add("bio is required and at most 600 characters")
	}
	if utf8.RuneCountInString(a.Location) > 60 {
		add("location is at most 60 characters")
	}
	if len(a.Links) > 5 {
		add("at most 5 links")
	}
	for i, l := range a.Links {
		u, err := url.Parse(l.URL)
		if n := utf8.RuneCountInString(strings.TrimSpace(l.Label)); n == 0 || n > 30 || err != nil || u.Scheme != "https" || u.Host == "" {
			add("links[%d] needs a label (at most 30 characters) and an https URL", i)
		}
	}
	return errs
}

// LoadAuthors reads every <login>.yaml in dir. A missing directory means no profiles yet.
// Keys are lower-case logins, since GitHub usernames are case-insensitive.
func LoadAuthors(dir string) (map[string]*Author, error) {
	out := map[string]*Author{}
	ents, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, e := range ents {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".yaml") || strings.HasPrefix(name, "_") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		var a Author
		if err := yaml.UnmarshalStrict(b, &a); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		a.Login = strings.TrimSuffix(name, ".yaml")
		if errs := a.Validate(); len(errs) > 0 {
			problems = append(problems, fmt.Sprintf("%s is invalid:\n  - %s", name, strings.Join(errs, "\n  - ")))
			continue
		}
		out[strings.ToLower(a.Login)] = &a
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return out, fmt.Errorf("author profiles in %s:\n%s", dir, strings.Join(problems, "\n"))
	}
	return out, nil
}
