package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// contributors tracks the people who built LabCluster: every lab author named in a lab.yaml
// plus the GitHub contributors of the repository. GitHub is refreshed in the background every
// six hours, so a page render never waits on it; until the first refresh lands (or if GitHub
// is unreachable) the list is the lab authors alone.
type contributors struct {
	mu      sync.Mutex
	github  map[string]ghContributor // lower-case login -> user
	fetched time.Time
	running bool
}

type ghContributor struct {
	Login         string
	Avatar        string
	Contributions int
}

// Person is one contributor as the site shows them.
type Person struct {
	Login   string
	Avatar  string // always on avatars.githubusercontent.com, which the CSP allows
	Labs    int    // labs and playgrounds that credit them
	Commits int    // contributions to the repository, from GitHub
	Profile bool   // they wrote labs/_authors/<login>.yaml
}

const contributorsTTL = 6 * time.Hour

func (c *contributors) snapshot(repoURL string) map[string]ghContributor {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.running && time.Since(c.fetched) > contributorsTTL {
		c.running = true
		go c.refresh(repoURL)
	}
	out := make(map[string]ghContributor, len(c.github))
	for k, v := range c.github {
		out[k] = v
	}
	return out
}

// count returns the number of distinct contributors, starting a refresh when due.
func (c *contributors) count(repoURL string, authors []string) int {
	all := map[string]bool{}
	for login := range c.snapshot(repoURL) {
		all[login] = true
	}
	for _, a := range authors {
		all[strings.ToLower(a)] = true
	}
	return len(all)
}

// list merges GitHub contributors and lab authors: lab authors first (most labs first), then
// everyone else by contributions, then by name.
func (c *contributors) list(repoURL string, authors []string, hasProfile func(string) bool) []Person {
	gh := c.snapshot(repoURL)
	byKey := map[string]*Person{}
	for k, u := range gh {
		byKey[k] = &Person{Login: u.Login, Avatar: u.Avatar, Commits: u.Contributions}
	}
	for _, a := range authors {
		k := strings.ToLower(a)
		p, ok := byKey[k]
		if !ok {
			p = &Person{Login: a, Avatar: "https://avatars.githubusercontent.com/" + url.PathEscape(a) + "?s=96"}
			byKey[k] = p
		}
		p.Labs++
	}
	out := make([]Person, 0, len(byKey))
	for _, p := range byKey {
		p.Profile = hasProfile(p.Login)
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Labs != out[j].Labs {
			return out[i].Labs > out[j].Labs
		}
		if out[i].Commits != out[j].Commits {
			return out[i].Commits > out[j].Commits
		}
		return strings.ToLower(out[i].Login) < strings.ToLower(out[j].Login)
	})
	return out
}

func (c *contributors) refresh(repoURL string) {
	users, err := fetchGitHubContributors(repoURL)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.running = false
	c.fetched = time.Now() // on failure too, so an unreachable GitHub is retried in six hours, not per request
	if err == nil {
		c.github = users
	}
}

// fetchGitHubContributors lists a public repository's contributors (bots excluded).
func fetchGitHubContributors(repoURL string) (map[string]ghContributor, error) {
	repo := strings.TrimSuffix(strings.TrimPrefix(repoURL, "https://github.com/"), "/")
	if repo == "" || strings.Count(repo, "/") != 1 {
		return nil, errBadRepo
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/"+repo+"/contributors?per_page=100", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errBadRepo
	}
	var list []struct {
		Login         string `json:"login"`
		Type          string `json:"type"`
		AvatarURL     string `json:"avatar_url"`
		Contributions int    `json:"contributions"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, err
	}
	out := map[string]ghContributor{}
	for _, u := range list {
		if u.Type != "User" || strings.HasSuffix(u.Login, "[bot]") {
			continue
		}
		avatar := "https://avatars.githubusercontent.com/" + url.PathEscape(u.Login) + "?s=96"
		if p, err := url.Parse(u.AvatarURL); err == nil && p.Scheme == "https" && p.Host == "avatars.githubusercontent.com" {
			q := p.Query()
			q.Set("s", "96")
			p.RawQuery = q.Encode()
			avatar = p.String()
		}
		out[strings.ToLower(u.Login)] = ghContributor{Login: u.Login, Avatar: avatar, Contributions: u.Contributions}
	}
	return out, nil
}

type repoError string

func (e repoError) Error() string { return string(e) }

const errBadRepo = repoError("contributors: not a public GitHub repository")
