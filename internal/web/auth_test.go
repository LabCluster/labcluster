package web

import (
	"testing"
	"time"
)

func TestEligible(t *testing.T) {
	now := time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC)
	month := 30 * 24 * time.Hour
	verified := []ghEmail{{Email: "a@b.c", Verified: true}}
	cases := []struct {
		name   string
		u      ghUser
		emails []ghEmail
		want   bool
	}{
		{"old account", ghUser{CreatedAt: now.Add(-40 * 24 * time.Hour)}, nil, true},
		{"new, verified, public repo", ghUser{CreatedAt: now.Add(-time.Hour), PublicRepos: 1}, verified, true},
		{"new, verified, no repo", ghUser{CreatedAt: now.Add(-time.Hour)}, verified, false},
		{"new, repo, unverified", ghUser{CreatedAt: now.Add(-time.Hour), PublicRepos: 3}, []ghEmail{{Verified: false}}, false},
		{"brand new, nothing", ghUser{CreatedAt: now}, nil, false},
	}
	for _, c := range cases {
		if got, _ := Eligible(c.u, c.emails, month, now); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestLocalPath(t *testing.T) {
	for in, want := range map[string]string{
		"/labs/x": "/labs/x", "": "/labs", "https://evil.example": "/labs", "//evil.example": "/labs",
		"/\\evil.example": "/labs", "/auth/github/login": "/labs", "/s/abc": "/s/abc",
	} {
		if got := localPath(in); got != want {
			t.Errorf("localPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestInlineCode(t *testing.T) {
	got := string(inlineCode("Run `kubectl get <pods>` & <b>"))
	want := "Run <code>kubectl get &lt;pods&gt;</code> &amp; &lt;b&gt;"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
