package web

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"regexp"
	"strings"

	"github.com/russross/blackfriday/v2"

	"github.com/labcluster/labcluster/docs"
)

// docPage is one rendered Markdown file from docs/.
type docPage struct {
	Slug, Title, Summary string
	HTML                 template.HTML
	TOC                  []tocEntry
	File                 string // path in the repository, for "edit this page"
}

type tocEntry struct{ ID, Title string }

// docOrder is the documentation's reading order and navigation.
var docOrder = []string{"getting-started", "how-it-works", "writing-labs", "contributing", "self-hosting", "security"}

var (
	mdLink  = regexp.MustCompile(`href="(?:\./)?([a-z0-9-]+)\.md(#[^"]*)?"`)
	h2Re    = regexp.MustCompile(`<h2 id="([^"]+)">(.*?)</h2>`)
	tagRe   = regexp.MustCompile(`<[^>]+>`)
	firstH1 = regexp.MustCompile(`(?m)^# (.+)$`)
)

// loadDocs renders every docs/*.md once at start-up. README.md is the /docs index;
// resources.md is the /resources page.
func loadDocs() (map[string]*docPage, error) {
	out := map[string]*docPage{}
	files, err := fs.Glob(docs.FS, "*.md")
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		src, err := docs.FS.ReadFile(f)
		if err != nil {
			return nil, err
		}
		slug := strings.TrimSuffix(f, ".md")
		if slug == "README" {
			slug = ""
		}
		p, err := renderDoc(slug, src)
		if err != nil {
			return nil, fmt.Errorf("docs/%s: %w", f, err)
		}
		p.File = "docs/" + f
		out[slug] = p
	}
	for _, s := range append([]string{"", "resources"}, docOrder...) {
		if out[s] == nil {
			return nil, fmt.Errorf("docs/%s.md is missing", map[bool]string{true: "README", false: s}[s == ""])
		}
	}
	return out, nil
}

func renderDoc(slug string, src []byte) (*docPage, error) {
	m := firstH1.FindSubmatch(src)
	if m == nil {
		return nil, fmt.Errorf("needs a '# Title' line")
	}
	p := &docPage{Slug: slug, Title: string(m[1])}
	body := bytes.Replace(src, m[0], nil, 1) // the page header shows the title
	// The first paragraph doubles as the page's meta description.
	for _, para := range strings.Split(strings.TrimSpace(string(body)), "\n\n") {
		if para = strings.TrimSpace(para); para != "" && !strings.HasPrefix(para, "#") && !strings.HasPrefix(para, "|") {
			p.Summary = tagRe.ReplaceAllString(string(blackfriday.Run([]byte(para))), "")
			p.Summary = strings.TrimSpace(strings.Join(strings.Fields(p.Summary), " "))
			break
		}
	}
	html := blackfriday.Run(body, blackfriday.WithExtensions(
		blackfriday.CommonExtensions|blackfriday.AutoHeadingIDs|blackfriday.Footnotes))
	html = mdLink.ReplaceAllFunc(html, func(b []byte) []byte {
		sm := mdLink.FindSubmatch(b)
		target := "/docs/" + string(sm[1])
		switch string(sm[1]) {
		case "README":
			target = "/docs"
		case "resources":
			target = "/resources"
		}
		return []byte(`href="` + target + string(sm[2]) + `"`)
	})
	for _, h := range h2Re.FindAllSubmatch(html, -1) {
		p.TOC = append(p.TOC, tocEntry{ID: string(h[1]), Title: tagRe.ReplaceAllString(string(h[2]), "")})
	}
	p.HTML = template.HTML(html)
	return p, nil
}
