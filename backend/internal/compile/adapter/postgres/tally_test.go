//go:build integration

package postgres

import (
	"testing"
	"time"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/compile/domain"
	"github.com/ARAFATH-SH/researchsphere/backend/internal/platform/testenv"
)

// FR-15.4: the compile_jobs_tally trigger (000051) counts every way a compile ends (the worker's
// finish, a lost lease, an expired queue entry) once, even after the record itself is dropped,
// and Last24h sums the last 24 whole hours only.
func TestLast24h(t *testing.T) {
	pool := testenv.DB(t)
	ctx := t.Context()
	s := NewStore(pool)
	var owner, projectID string
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, password_hash) VALUES ($1, 'hash') RETURNING id::text`, testenv.Email(t)).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `WITH p AS (INSERT INTO projects (title, description) VALUES ('Paper', 'About') RETURNING id),
		m AS (INSERT INTO project_members (project_id, user_id, role) SELECT id, $1, 'owner' FROM p)
		SELECT id::text FROM p`, owner).Scan(&projectID); err != nil {
		t.Fatal(err)
	}
	queue := func() string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO compile_jobs (project_id, status, engine, main_file_path)
			VALUES ($1, 'queued', 'pdflatex', 'main.tex') RETURNING id::text`, projectID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	run := func(id string) {
		exec(`UPDATE compile_jobs SET status = 'running', started_at = now(), worker_id = 'w1', lease_until = now() + interval '1 minute' WHERE id = $1`, id)
	}
	end := func(id, status string) {
		exec(`UPDATE compile_jobs SET status = $2, finished_at = now(), lease_until = NULL,
			failure = CASE WHEN $2 = 'failed' THEN 'no_pdf' END WHERE id = $1`, id, status)
	}

	for _, status := range []string{"succeeded", "succeeded", "failed", "timed_out"} {
		id := queue()
		run(id)
		end(id, status)
	}
	// A lost worker: the lease sweep fails the job.
	lost := queue()
	run(lost)
	exec(`UPDATE compile_jobs SET lease_until = now() - interval '1 second' WHERE id = $1`, lost)
	if _, err := s.ExpireLeases(ctx); err != nil {
		t.Fatal(err)
	}
	// An expired queue entry is cancelled.
	queue()
	exec(`UPDATE compile_jobs SET queued_at = now() - interval '1 hour' WHERE status = 'queued'`)
	if _, err := s.ExpireQueued(ctx, time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	// Changing a finished record (Retain drops its log) and deleting records count nothing more.
	exec(`UPDATE compile_jobs SET log = NULL`)
	exec(`DELETE FROM compile_jobs`)
	// Counts older than 24 hours are left out.
	exec(`INSERT INTO compile_job_tallies (hour, succeeded, failed) VALUES (date_trunc('hour', now(), 'UTC') - interval '24 hours', 7, 7)`)

	got, err := s.Last24h(ctx)
	if want := (domain.Tally{Succeeded: 2, Failed: 3, Cancelled: 1}); err != nil || got != want {
		t.Errorf("Last24h = %+v, %v; want %+v", got, err, want)
	}
}
