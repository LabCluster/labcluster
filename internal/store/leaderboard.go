package store

import (
	"context"
	"time"

	"github.com/lib/pq"
)

// Standing is one learner's place on the leaderboard.
type Standing struct {
	Rank      int
	UserID    int64
	Login     string
	Name      string
	AvatarURL string
	Points    int // sum over labs of the lab's points × the learner's best score fraction
	Completed int // labs finished with a full score
	LastAt    time.Time
}

// LabPoints maps a lab id to what it is worth at full score.
type LabPoints map[string]int

func (lp LabPoints) arrays() ([]string, []int64) {
	ids, pts := make([]string, 0, len(lp)), make([]int64, 0, len(lp))
	for id, p := range lp {
		ids, pts = append(ids, id), append(pts, int64(p))
	}
	return ids, pts
}

// standingsSQL scores every public learner from their best graded attempt per lab
// since $3. Learners with equal points share a rank; earlier finishers list first.
const standingsSQL = `
WITH weights AS (SELECT * FROM unnest($1::text[], $2::bigint[]) AS w(lab, pts)),
best AS (
  SELECT s.user_id, s.lab, max(s.score::float8 / s.max_score) AS frac, max(COALESCE(s.ended_at, s.created_at)) AS at
  FROM lab_sessions s JOIN weights w ON w.lab = s.lab
  WHERE s.score IS NOT NULL AND s.max_score > 0 AND COALESCE(s.ended_at, s.created_at) >= $3
  GROUP BY s.user_id, s.lab
),
totals AS (
  SELECT b.user_id, sum(round(b.frac * w.pts))::int AS points,
         count(*) FILTER (WHERE b.frac >= 1)::int AS done, max(b.at) AS last_at
  FROM best b JOIN weights w ON w.lab = b.lab GROUP BY b.user_id
),
ranked AS (
  SELECT t.user_id, u.login, u.name, u.avatar_url, t.points, t.done, t.last_at,
         rank() OVER (ORDER BY t.points DESC, t.done DESC)::int AS rnk
  FROM totals t JOIN users u ON u.id = t.user_id
  WHERE u.public_profile AND NOT u.banned AND t.points > 0
)
SELECT rnk, user_id, login, name, avatar_url, points, done, last_at FROM ranked`

// Leaderboard returns the top learners since a time (zero time: all time).
func (s *Store) Leaderboard(ctx context.Context, labs LabPoints, since time.Time, limit int) ([]Standing, error) {
	ids, pts := labs.arrays()
	rows, err := s.DB.QueryContext(ctx, standingsSQL+` ORDER BY rnk, last_at LIMIT $4`, pq.Array(ids), pq.Array(pts), since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Standing
	for rows.Next() {
		var st Standing
		if err := rows.Scan(&st.Rank, &st.UserID, &st.Login, &st.Name, &st.AvatarURL, &st.Points, &st.Completed, &st.LastAt); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// StandingOf returns one learner's all-time standing, or nil if they have no points
// yet or their profile is private.
func (s *Store) StandingOf(ctx context.Context, labs LabPoints, userID int64) (*Standing, error) {
	ids, pts := labs.arrays()
	rows, err := s.DB.QueryContext(ctx, standingsSQL+` WHERE user_id = $4`, pq.Array(ids), pq.Array(pts), time.Time{}, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	var st Standing
	err = rows.Scan(&st.Rank, &st.UserID, &st.Login, &st.Name, &st.AvatarURL, &st.Points, &st.Completed, &st.LastAt)
	return &st, err
}

// CommunityStats are the public numbers on the landing page.
type CommunityStats struct {
	Learners, Sessions, Completions int
}

func (s *Store) CommunityStats(ctx context.Context) (CommunityStats, error) {
	var c CommunityStats
	err := s.DB.QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM users WHERE NOT banned),
 (SELECT count(*) FROM lab_sessions WHERE ready_at IS NOT NULL),
 (SELECT count(*) FROM progress WHERE completed_at IS NOT NULL)`).Scan(&c.Learners, &c.Sessions, &c.Completions)
	return c, err
}
