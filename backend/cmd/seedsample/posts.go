package main

import (
	"context"
	"fmt"
	"io"
	mrand "math/rand/v2"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Sample posts (slice 29, chunk 29.4): with -posts, each sample profile gets 0 to maxPostsPer
// posts in its main cluster's words, so the home feed and post search (AI-5.3) have something to
// read under load (make loadtest). They are ordinary posts of sample accounts: no marker table,
// and make sample-purge deletes them with their authors. A profile with any post already is
// left alone, so a second run tops up and never duplicates.
const maxPostsPer = 3

// postSpan is how far back sample posts are dated, so the feed has an order to page through.
const postSpan = 30 * 24 * time.Hour

// postStreamBase puts profile seq's post stream far from every profile and project stream.
const postStreamBase = 1 << 61

// samplePost is one generated sample post. age is how long before the run it was posted.
type samplePost struct {
	body string
	age  time.Duration
}

// The post shapes: a paper, a question to the network, a call for collaborators.
var postTemplates = []string{
	"New preprint: %s. %s",
	"Has anyone here tried %s? I am comparing it on %s and would like to hear what worked.",
	"We are looking for a collaborator who knows %s for work on %s. Message me if interested.",
}

// posts makes sample profile seq's posts from (seed, seq) and its label alone.
func (g *generator) posts(seq int) []samplePost {
	l := g.label(seq)
	c := &g.c.clusters[l.main]
	r := mrand.New(mrand.NewPCG(uint64(g.seed), postStreamBase+uint64(seq))) //nolint:gosec // seed and seq are not negative
	n := r.IntN(maxPostsPer + 1)
	out := make([]samplePost, 0, n)
	for range n {
		f := newFiller(r, c, pick(r, g.c.common.Roles), pick(r, g.c.common.BnRoles))
		var body string
		switch t := r.IntN(len(postTemplates)); t {
		case 0:
			body = fmt.Sprintf(postTemplates[t], f.fill(pick(r, c.Titles)), f.fill(pick(r, c.Abstracts)))
		case 1:
			body = fmt.Sprintf(postTemplates[t], f.slot("method"), f.slot("object"))
		default:
			body = fmt.Sprintf(postTemplates[t], f.slot("skill"), f.slot("interest"))
		}
		age := time.Duration(r.Int64N(int64(postSpan)))
		out = append(out, samplePost{body: cut(body, 5000), age: age})
	}
	return out
}

// sampleAuthorsWithPosts lists the sample profiles that have any post, deleted or not.
const sampleAuthorsWithPosts = `
SELECT DISTINCT s.seq FROM sample_profiles s JOIN posts p ON p.author_id = s.user_id`

const (
	insertSamplePosts = `
INSERT INTO posts (author_id, body, created_at, updated_at)
SELECT author, body, at, at FROM unnest($1::uuid[], $2::text[], $3::timestamptz[]) AS x(author, body, at)
RETURNING id::text`

	// Sample posts wait behind real users' changes, like sample profiles.
	lowerPostJobPriority = `
UPDATE embedding_jobs SET priority = 1
WHERE owner_type = 'post' AND owner_id = ANY($1::uuid[]) AND priority = 0`
)

// postPlan lists the sample profiles (by seq, ascending) that get posts: every one without any.
func postPlan(profiles map[int]string, withPosts map[int]bool) []int {
	var seqs []int
	for seq := range profiles {
		if !withPosts[seq] {
			seqs = append(seqs, seq)
		}
	}
	slices.Sort(seqs)
	return seqs
}

// runPosts tops up the sample posts: every sample profile without a post gets its own.
func runPosts(ctx context.Context, pool *pgxpool.Pool, g *generator, profiles map[int]string, now time.Time, out io.Writer) error {
	rows, err := pool.Query(ctx, sampleAuthorsWithPosts)
	if err != nil {
		return err
	}
	withPosts := map[int]bool{}
	for rows.Next() {
		var seq int
		if err := rows.Scan(&seq); err != nil {
			return err
		}
		withPosts[seq] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	seqs := postPlan(profiles, withPosts)
	fmt.Fprintf(out, "Sample posts: %d sample profiles have posts; adding posts for %d more (0 to %d each).\n",
		len(withPosts), len(seqs), maxPostsPer)
	started := time.Now()
	created := 0
	for start := 0; start < len(seqs); start += batchSize {
		batch := seqs[start:min(start+batchSize, len(seqs))]
		var (
			authors, bodies []string
			ats             []time.Time
		)
		for _, seq := range batch {
			for _, p := range g.posts(seq) {
				authors, bodies, ats = append(authors, profiles[seq]), append(bodies, p.body), append(ats, now.Add(-p.age))
			}
		}
		if len(authors) == 0 {
			continue
		}
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, insertSamplePosts, authors, bodies, ats)
			if err != nil {
				return fmt.Errorf("posts: %w", err)
			}
			ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				return fmt.Errorf("posts: %w", err)
			}
			if _, err := tx.Exec(ctx, lowerPostJobPriority, ids); err != nil {
				return fmt.Errorf("embedding priority: %w", err)
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("posts of profiles %d to %d: %w", batch[0], batch[len(batch)-1], err)
		}
		created += len(authors)
	}
	fmt.Fprintf(out, "Created %d sample posts in %s.\n", created, time.Since(started).Round(time.Millisecond))
	return nil
}
