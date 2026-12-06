package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ARAFATH-SH/researchsphere/backend/internal/platform/aiclient"
)

// preflightCounts is what make eval needs before it starts (slice 28): the sample data, its
// split labels, their embeddings and the AI service.
type preflightCounts struct {
	profilesTuning, profilesTest int
	embedded                     int // sample profiles with an embedding
	models                       int // models among the sample profiles' embeddings
	sampleModel                  string
	projectsTest                 int
	testWithAbstract             int // test sample projects with an abstract
	testAbstractVectors          int // ... and its title-and-abstract embedding
	aiErr                        error
	aiModel                      string
}

// preflightProblems lists what is missing, each with the command that makes it, in the order
// to fix them. Empty means make eval can run.
func preflightProblems(c preflightCounts) []string {
	var out []string
	switch {
	case c.profilesTuning == 0 || c.profilesTest == 0:
		out = append(out, "no sample profiles with their tuning/test split labels (sample_profiles): run make sample-data n=10000 wait=1 (with make api running)")
	case c.embedded < c.profilesTuning+c.profilesTest:
		out = append(out, fmt.Sprintf("%d of %d sample profiles have no embedding yet: run make api (needs the AI service) and make sample-data n=10000 wait=1",
			c.profilesTuning+c.profilesTest-c.embedded, c.profilesTuning+c.profilesTest))
	}
	if c.models > 1 {
		out = append(out, fmt.Sprintf("the sample profiles have embeddings of %d models: wait until the running API has re-embedded them all", c.models))
	}
	switch {
	case c.projectsTest == 0:
		out = append(out, "no sample projects with their split labels (sample_projects): run make sample-data n=10000 projects=1")
	case c.testWithAbstract == 0:
		out = append(out, "no test sample project has an abstract: run make sample-data n=10000 projects=1")
	case c.testAbstractVectors < c.testWithAbstract:
		out = append(out, fmt.Sprintf("%d of %d test sample projects with an abstract have no title-and-abstract embedding: run make embed-backfill with make api running",
			c.testWithAbstract-c.testAbstractVectors, c.testWithAbstract))
	}
	switch {
	case c.aiErr != nil:
		out = append(out, fmt.Sprintf("the AI service does not answer (%v): run make ai-up", c.aiErr))
	case c.sampleModel != "" && c.aiModel != "" && c.aiModel != c.sampleModel:
		out = append(out, fmt.Sprintf("the AI service runs %s but the sample embeddings are of %s: re-embed the sample data first (docs/evaluation.md, refit rule)", c.aiModel, c.sampleModel))
	}
	return out
}

// readPreflight counts what preflightProblems checks. It only reads.
func readPreflight(ctx context.Context, pool *pgxpool.Pool, ai aiclient.Embedder) (preflightCounts, error) {
	var c preflightCounts
	err := pool.QueryRow(ctx, `SELECT
			count(*) FILTER (WHERE sp.split = 'tuning'),
			count(*) FILTER (WHERE sp.split = 'test'),
			count(e.user_id),
			count(DISTINCT e.model),
			COALESCE(min(e.model), '')
		FROM sample_profiles sp
		LEFT JOIN profile_embeddings e ON e.user_id = sp.user_id`).
		Scan(&c.profilesTuning, &c.profilesTest, &c.embedded, &c.models, &c.sampleModel)
	if err != nil {
		return c, fmt.Errorf("count sample profiles: %w", err)
	}
	err = pool.QueryRow(ctx, `SELECT
			count(*),
			count(*) FILTER (WHERE btrim(COALESCE(p.abstract, '')) <> ''),
			count(a.project_id) FILTER (WHERE btrim(COALESCE(p.abstract, '')) <> '')
		FROM sample_projects sp
		JOIN projects p ON p.id = sp.project_id
		LEFT JOIN project_abstract_embeddings a ON a.project_id = sp.project_id
		WHERE sp.split = 'test'`).
		Scan(&c.projectsTest, &c.testWithAbstract, &c.testAbstractVectors)
	if err != nil {
		return c, fmt.Errorf("count sample projects: %w", err)
	}
	if ai == nil {
		c.aiErr = errors.New("AI_SERVICE_TOKEN is not set")
		return c, nil
	}
	c.aiModel, c.aiErr = ai.Model(ctx)
	return c, nil
}

// preflight prints what is ready and fails with every problem when something is missing.
func preflight(ctx context.Context, pool *pgxpool.Pool, ai aiclient.Embedder, out io.Writer) error {
	c, err := readPreflight(ctx, pool, ai)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Preflight: %d tuning and %d test sample profiles, %d embedded; %d test sample projects, %d with an abstract, %d of them embedded; AI service model %q.\n",
		c.profilesTuning, c.profilesTest, c.embedded, c.projectsTest, c.testWithAbstract, c.testAbstractVectors, c.aiModel)
	if problems := preflightProblems(c); len(problems) > 0 {
		return errors.New("make eval cannot run yet:\n  - " + strings.Join(problems, "\n  - "))
	}
	fmt.Fprintln(out, "Preflight: ready.")
	return nil
}
