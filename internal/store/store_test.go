package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// Integration test against a real Postgres: TEST_DATABASE_URL=postgres://... go test ./internal/store
func open(t *testing.T) *Store {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	s, err := Open(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func newUser(t *testing.T, s *Store) *User {
	u, err := s.UpsertUser(context.Background(), User{GitHubID: time.Now().UnixNano(), Login: fmt.Sprint("t", time.Now().UnixNano())})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestQuotas(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lim := Limits{ConcurrentPerUser: 1, PerUserPerDay: 3, GlobalConcurrent: 1000}
	u := newUser(t, s)
	id := func() string { return fmt.Sprint("q", time.Now().UnixNano()) }
	var qe *QuotaError

	a := id()
	if err := s.ReserveSession(ctx, u, a, "lab", lim); err != nil {
		t.Fatal(err)
	}
	if err := s.ReserveSession(ctx, u, id(), "lab", lim); !errors.As(err, &qe) {
		t.Fatalf("second concurrent session: want QuotaError, got %v", err)
	}
	// Finish it, then two more are allowed (3 per day), the fourth is not.
	s.UpdateSession(ctx, a, SessionUpdate{Phase: "Finished"})
	for i := 0; i < 2; i++ {
		b := id()
		if err := s.ReserveSession(ctx, u, b, "lab", lim); err != nil {
			t.Fatalf("session %d: %v", i+2, err)
		}
		s.UpdateSession(ctx, b, SessionUpdate{Phase: "Finished"})
	}
	if err := s.ReserveSession(ctx, u, id(), "lab", lim); !errors.As(err, &qe) {
		t.Fatalf("fourth session in 24h: want QuotaError, got %v", err)
	}
	// Platform-side failures do not use up the learner's day.
	u2 := newUser(t, s)
	for i := 0; i < 5; i++ {
		c := id()
		if err := s.ReserveSession(ctx, u2, c, "lab", lim); err != nil {
			t.Fatalf("after %d failed sessions: %v", i, err)
		}
		s.UpdateSession(ctx, c, SessionUpdate{Phase: []string{"Failed", "Interrupted"}[i%2]})
	}
	// Banned accounts never start.
	u2.Banned = true
	if err := s.ReserveSession(ctx, u2, id(), "lab", lim); !errors.Is(err, ErrBanned) {
		t.Fatalf("banned: got %v", err)
	}
}

func TestGlobalCapUnderRace(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	var active int
	s.DB.QueryRow(`SELECT count(*) FROM lab_sessions WHERE phase IN ('Pending','Provisioning','Ready')`).Scan(&active)
	lim := Limits{ConcurrentPerUser: 1, PerUserPerDay: 3, GlobalConcurrent: active + 3}
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := 0; i < 12; i++ {
		u := newUser(t, s)
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := s.ReserveSession(ctx, u, fmt.Sprint("g", i, time.Now().UnixNano()), "lab", lim); err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	s.DB.Exec(`UPDATE lab_sessions SET phase='Finished' WHERE id LIKE 'g%'`)
	if ok != 3 {
		t.Fatalf("12 learners racing for 3 free slots: %d got in", ok)
	}
}

func TestLeaderboard(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	labs := LabPoints{"lb-easy": 100, "lb-hard": 300}
	score := func(u *User, lab string, got, max int) {
		id := fmt.Sprint("lb", time.Now().UnixNano())
		if _, err := s.DB.Exec(`INSERT INTO lab_sessions (id, user_id, lab, phase, score, max_score, ended_at) VALUES ($1,$2,$3,'Finished',$4,$5,now())`,
			id, u.ID, lab, got, max); err != nil {
			t.Fatal(err)
		}
	}
	// Isolate from other tests' data: only these labs carry points.
	s.DB.Exec(`DELETE FROM lab_sessions WHERE lab LIKE 'lb-%'`)
	a, b, c, hidden := newUser(t, s), newUser(t, s), newUser(t, s), newUser(t, s)
	score(a, "lb-easy", 100, 100) // 100
	score(a, "lb-hard", 50, 100)  // +150 = 250
	score(a, "lb-hard", 20, 100)  // a worse retry does not lower the best
	score(b, "lb-hard", 100, 100) // 300
	score(c, "lb-easy", 50, 100)  // 50
	score(hidden, "lb-hard", 100, 100)
	if err := s.SetPublic(ctx, hidden.ID, false); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Leaderboard(ctx, labs, time.Time{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("want 3 public learners, got %d: %+v", len(rows), rows)
	}
	want := []struct {
		id         int64
		pts, solve int
	}{{b.ID, 300, 1}, {a.ID, 250, 1}, {c.ID, 50, 0}}
	for i, w := range want {
		if rows[i].UserID != w.id || rows[i].Points != w.pts || rows[i].Completed != w.solve || rows[i].Rank != i+1 {
			t.Errorf("row %d: got %+v, want user %d with %d points, %d solved", i, rows[i], w.id, w.pts, w.solve)
		}
	}
	st, err := s.StandingOf(ctx, labs, a.ID)
	if err != nil || st == nil || st.Rank != 2 || st.Points != 250 {
		t.Fatalf("standing of a: %+v %v", st, err)
	}
	if st, _ := s.StandingOf(ctx, labs, hidden.ID); st != nil {
		t.Fatal("a private learner has a public standing")
	}
	got, err := s.UserByLogin(ctx, strings.ToUpper(a.Login))
	if err != nil || got == nil || got.ID != a.ID {
		t.Fatalf("login lookup is not case-insensitive: %v %v", got, err)
	}
}

func TestRecordProgress(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	u := newUser(t, s)
	for _, sc := range [][2]int{{40, 100}, {100, 100}, {60, 100}} {
		if err := s.RecordProgress(ctx, u.ID, "lab-x", sc[0], sc[1]); err != nil {
			t.Fatal(err)
		}
	}
	p, err := s.Progress(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := p["lab-x"]; got.Best != 100 || got.Attempts != 3 || !got.Completed {
		t.Fatalf("progress: %+v", got)
	}
}
