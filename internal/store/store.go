// Package store is the Postgres-backed record of users, sessions, grades and progress.
// The database outlives every session: "nothing persists beyond the DB row".
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	_ "github.com/lib/pq"
)

type Store struct{ DB *sql.DB }

func Open(ctx context.Context, dsn string) (*Store, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	// Close idle connections well inside a serverless Postgres's idle window (Neon suspends a
	// compute after 5 minutes without queries), so the database can scale to zero and the
	// pool never holds a connection the server has already dropped.
	db.SetConnMaxIdleTime(time.Minute)
	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("postgres: %w", err)
	}
	s := &Store{DB: db}
	return s, s.migrate(ctx)
}

const schema = `
CREATE TABLE IF NOT EXISTS users (
  id          BIGSERIAL PRIMARY KEY,
  github_id   BIGINT UNIQUE NOT NULL,
  login       TEXT NOT NULL,
  name        TEXT NOT NULL DEFAULT '',
  avatar_url  TEXT NOT NULL DEFAULT '',
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  banned      BOOLEAN NOT NULL DEFAULT false,
  ban_reason  TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS web_sessions (
  token       TEXT PRIMARY KEY,
  user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at  TIMESTAMPTZ NOT NULL
);
CREATE TABLE IF NOT EXISTS lab_sessions (
  id                TEXT PRIMARY KEY,
  user_id           BIGINT NOT NULL REFERENCES users(id),
  lab               TEXT NOT NULL,
  phase             TEXT NOT NULL,
  created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  ready_at          TIMESTAMPTZ,
  ended_at          TIMESTAMPTZ,
  provision_seconds REAL,
  score             INT,
  max_score         INT,
  grade             JSONB
);
CREATE INDEX IF NOT EXISTS lab_sessions_user_created ON lab_sessions (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS lab_sessions_active ON lab_sessions (phase) WHERE phase IN ('Pending','Provisioning','Ready');
CREATE INDEX IF NOT EXISTS lab_sessions_scored ON lab_sessions (user_id, lab) WHERE score IS NOT NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS public_profile BOOLEAN NOT NULL DEFAULT true;
CREATE UNIQUE INDEX IF NOT EXISTS users_login_lower ON users (lower(login));
CREATE TABLE IF NOT EXISTS progress (
  user_id      BIGINT NOT NULL REFERENCES users(id),
  lab          TEXT NOT NULL,
  best_score   INT NOT NULL,
  max_score    INT NOT NULL,
  attempts     INT NOT NULL DEFAULT 1,
  completed_at TIMESTAMPTZ,
  PRIMARY KEY (user_id, lab)
);
`

func (s *Store) migrate(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, schema)
	return err
}

type User struct {
	ID        int64
	GitHubID  int64
	Login     string
	Name      string
	AvatarURL string
	Banned    bool
	Public    bool // shown on the leaderboard and at /u/<login>
	CreatedAt time.Time
}

const userCols = `u.id, u.github_id, u.login, u.name, u.avatar_url, u.banned, u.public_profile, u.created_at`

func scanUser(row interface{ Scan(...any) error }) (*User, error) {
	var u User
	err := row.Scan(&u.ID, &u.GitHubID, &u.Login, &u.Name, &u.AvatarURL, &u.Banned, &u.Public, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// UpsertUser creates or refreshes a user from their GitHub profile. GitHub logins can
// be renamed and reused, so a login held by a different GitHub account is released first.
func (s *Store) UpsertUser(ctx context.Context, u User) (*User, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE users SET login = login || '~' || id WHERE lower(login) = lower($1) AND github_id <> $2`, u.Login, u.GitHubID); err != nil {
		return nil, err
	}
	out, err := scanUser(tx.QueryRowContext(ctx, `
INSERT INTO users AS u (github_id, login, name, avatar_url) VALUES ($1,$2,$3,$4)
ON CONFLICT (github_id) DO UPDATE SET login=EXCLUDED.login, name=EXCLUDED.name, avatar_url=EXCLUDED.avatar_url
RETURNING `+userCols, u.GitHubID, u.Login, u.Name, u.AvatarURL))
	if err != nil {
		return nil, err
	}
	return out, tx.Commit()
}

// UserByLogin finds a user by GitHub login, case-insensitively.
func (s *Store) UserByLogin(ctx context.Context, login string) (*User, error) {
	return scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users u WHERE lower(u.login) = lower($1)`, login))
}

// SetPublic shows or hides a user on the leaderboard and their public profile page.
func (s *Store) SetPublic(ctx context.Context, userID int64, public bool) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE users SET public_profile=$2 WHERE id=$1`, userID, public)
	return err
}

func randToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Store) NewWebSession(ctx context.Context, userID int64, ttl time.Duration) (string, error) {
	tok := randToken()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO web_sessions (token, user_id, expires_at) VALUES ($1,$2,$3)`, tok, userID, time.Now().Add(ttl))
	return tok, err
}

func (s *Store) UserByWebSession(ctx context.Context, tok string) (*User, error) {
	return scanUser(s.DB.QueryRowContext(ctx, `
SELECT `+userCols+` FROM web_sessions w JOIN users u ON u.id=w.user_id
WHERE w.token=$1 AND w.expires_at > now()`, tok))
}

// PurgeExpiredWebSessions deletes sign-ins that have expired.
func (s *Store) PurgeExpiredWebSessions(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM web_sessions WHERE expires_at < now()`)
	return err
}

func (s *Store) DeleteWebSession(ctx context.Context, tok string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM web_sessions WHERE token=$1`, tok)
	return err
}

// Limits keep the platform free: per-learner and platform-wide session caps.
type Limits struct {
	ConcurrentPerUser int // 1
	PerUserPerDay     int // 3
	GlobalConcurrent  int // 40 at v1.0
}

var ErrBanned = errors.New("this account is not allowed to start sessions")

// QuotaError explains which limit was hit, in words a learner can act on.
type QuotaError struct{ Reason string }

func (e *QuotaError) Error() string { return e.Reason }

var activePhases = `('Pending','Provisioning','Ready')`

// ReserveSession checks every quota and records the new session atomically.
func (s *Store) ReserveSession(ctx context.Context, u *User, id, lab string, lim Limits) error {
	if u.Banned {
		return ErrBanned
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Serialise reservations so the global cap cannot be overshot by a race.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(4242)`); err != nil {
		return err
	}
	var active, today, global int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM lab_sessions WHERE user_id=$1 AND phase IN `+activePhases, u.ID).Scan(&active); err != nil {
		return err
	}
	if active >= lim.ConcurrentPerUser {
		return &QuotaError{"You already have a session running. Finish it before starting another."}
	}
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM lab_sessions WHERE user_id=$1 AND created_at > now() - interval '24 hours' AND phase NOT IN ('Failed','Interrupted')`, u.ID).Scan(&today); err != nil {
		return err
	}
	if today >= lim.PerUserPerDay {
		return &QuotaError{fmt.Sprintf("You have used your %d sessions for the last 24 hours. The platform is free because it is capped; try again tomorrow.", lim.PerUserPerDay)}
	}
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM lab_sessions WHERE phase IN `+activePhases).Scan(&global); err != nil {
		return err
	}
	if global >= lim.GlobalConcurrent {
		return &QuotaError{fmt.Sprintf("All %d session slots are in use right now. Please try again in a few minutes.", lim.GlobalConcurrent)}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO lab_sessions (id, user_id, lab, phase) VALUES ($1,$2,$3,'Pending')`, id, u.ID, lab); err != nil {
		return err
	}
	return tx.Commit()
}

type SessionRow struct {
	ID        string
	UserID    int64
	Lab       string
	Phase     string
	CreatedAt time.Time
	EndedAt   sql.NullTime
	Score     sql.NullInt64
	MaxScore  sql.NullInt64
}

func (s *Store) Session(ctx context.Context, id string) (*SessionRow, error) {
	var r SessionRow
	err := s.DB.QueryRowContext(ctx, `SELECT id, user_id, lab, phase, created_at, ended_at, score, max_score FROM lab_sessions WHERE id=$1`, id).
		Scan(&r.ID, &r.UserID, &r.Lab, &r.Phase, &r.CreatedAt, &r.EndedAt, &r.Score, &r.MaxScore)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &r, err
}

func (s *Store) ActiveSession(ctx context.Context, userID int64) (*SessionRow, error) {
	var r SessionRow
	err := s.DB.QueryRowContext(ctx, `SELECT id, user_id, lab, phase, created_at, ended_at, score, max_score FROM lab_sessions
WHERE user_id=$1 AND phase IN `+activePhases+` ORDER BY created_at DESC LIMIT 1`, userID).
		Scan(&r.ID, &r.UserID, &r.Lab, &r.Phase, &r.CreatedAt, &r.EndedAt, &r.Score, &r.MaxScore)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &r, err
}

// SessionUpdate mirrors the LabSession status into the database.
type SessionUpdate struct {
	Phase            string
	ReadyAt, EndedAt *time.Time
	ProvisionSeconds *float64
	Score, Max       *int
	Grade            any
}

func (s *Store) UpdateSession(ctx context.Context, id string, u SessionUpdate) error {
	var gradeJSON []byte
	if u.Grade != nil {
		gradeJSON, _ = json.Marshal(u.Grade)
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE lab_sessions SET phase=$2,
 ready_at=COALESCE($3, ready_at), ended_at=COALESCE($4, ended_at), provision_seconds=COALESCE($5, provision_seconds),
 score=COALESCE($6, score), max_score=COALESCE($7, max_score), grade=COALESCE($8::jsonb, grade) WHERE id=$1`,
		id, u.Phase, u.ReadyAt, u.EndedAt, u.ProvisionSeconds, u.Score, u.Max, nullJSON(gradeJSON))
	return err
}

func nullJSON(b []byte) any {
	if b == nil {
		return nil
	}
	return string(b)
}

// RecordProgress keeps the best score per lab.
func (s *Store) RecordProgress(ctx context.Context, userID int64, lab string, score, max int) error {
	_, err := s.DB.ExecContext(ctx, `
INSERT INTO progress (user_id, lab, best_score, max_score, completed_at)
VALUES ($1, $2, $3::int, $4::int, CASE WHEN $3::int = $4::int THEN now() END)
ON CONFLICT (user_id, lab) DO UPDATE SET attempts = progress.attempts + 1,
  best_score = GREATEST(progress.best_score, EXCLUDED.best_score), max_score = EXCLUDED.max_score,
  completed_at = COALESCE(progress.completed_at, EXCLUDED.completed_at)`, userID, lab, score, max)
	return err
}

type Progress struct {
	Lab       string
	Best, Max int
	Attempts  int
	Completed bool
}

func (s *Store) Progress(ctx context.Context, userID int64) (map[string]Progress, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT lab, best_score, max_score, attempts, completed_at IS NOT NULL FROM progress WHERE user_id=$1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Progress{}
	for rows.Next() {
		var p Progress
		if err := rows.Scan(&p.Lab, &p.Best, &p.Max, &p.Attempts, &p.Completed); err != nil {
			return nil, err
		}
		out[p.Lab] = p
	}
	return out, rows.Err()
}

// Usage feeds quota displays on the lab page.
func (s *Store) Usage(ctx context.Context, userID int64) (active, today, global int, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM lab_sessions WHERE user_id=$1 AND phase IN `+activePhases+`),
 (SELECT count(*) FROM lab_sessions WHERE user_id=$1 AND created_at > now() - interval '24 hours' AND phase NOT IN ('Failed','Interrupted')),
 (SELECT count(*) FROM lab_sessions WHERE phase IN `+activePhases+`)`, userID).Scan(&active, &today, &global)
	return
}

// ActiveSessions lists every session the database still considers running.
func (s *Store) ActiveSessions(ctx context.Context) ([]SessionRow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, user_id, lab, phase, created_at, ended_at, score, max_score FROM lab_sessions WHERE phase IN `+activePhases)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SessionRow
	for rows.Next() {
		var r SessionRow
		if err := rows.Scan(&r.ID, &r.UserID, &r.Lab, &r.Phase, &r.CreatedAt, &r.EndedAt, &r.Score, &r.MaxScore); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
