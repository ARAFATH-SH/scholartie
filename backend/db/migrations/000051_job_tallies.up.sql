-- FR-15.4 (slice 29.4): how many compile jobs and embedding jobs succeeded and failed in the last
-- 24 hours. The job rows themselves cannot answer it: a project keeps only its newest 10 compile
-- records, and a finished embedding job is deleted. So each finish adds one to an hourly tally,
-- and the admin page sums the last 24 hours. Rows older than 30 days are pruned as new ones come.

-- compile_job_tallies: one row per hour with a finished compile. A trigger counts every way a job
-- ends (the worker's finish, a lost lease, an expired queue entry), so no code path is missed.
CREATE TABLE compile_job_tallies (
    hour      timestamptz PRIMARY KEY,
    succeeded integer NOT NULL DEFAULT 0 CHECK (succeeded >= 0),
    failed    integer NOT NULL DEFAULT 0 CHECK (failed >= 0),   -- failed and timed_out
    cancelled integer NOT NULL DEFAULT 0 CHECK (cancelled >= 0),
    CONSTRAINT compile_job_tallies_hour CHECK (hour = date_trunc('hour', hour, 'UTC'))
);

CREATE FUNCTION compile_jobs_tally() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO compile_job_tallies AS t (hour, succeeded, failed, cancelled)
    VALUES (date_trunc('hour', now(), 'UTC'),
            (NEW.status = 'succeeded')::int,
            (NEW.status IN ('failed', 'timed_out'))::int,
            (NEW.status = 'cancelled')::int)
    ON CONFLICT (hour) DO UPDATE
    SET succeeded = t.succeeded + EXCLUDED.succeeded,
        failed    = t.failed + EXCLUDED.failed,
        cancelled = t.cancelled + EXCLUDED.cancelled;
    DELETE FROM compile_job_tallies WHERE hour < now() - interval '30 days';
    RETURN NULL;
END;
$$;

CREATE TRIGGER compile_jobs_tally
AFTER UPDATE OF status ON compile_jobs
FOR EACH ROW
WHEN (OLD.status IN ('queued', 'running') AND NEW.status NOT IN ('queued', 'running'))
EXECUTE FUNCTION compile_jobs_tally();

-- embedding_job_tallies: one row per hour and owner type. The worker's own queries add to it
-- (FinishJob when a job is done, RetryJob when a job gives up after its last attempt), because
-- a job row is also deleted when its owner is, which is neither.
CREATE TABLE embedding_job_tallies (
    hour       timestamptz NOT NULL,
    owner_type text NOT NULL CHECK (owner_type IN ('profile', 'project', 'venue', 'post')),
    succeeded  integer NOT NULL DEFAULT 0 CHECK (succeeded >= 0),
    failed     integer NOT NULL DEFAULT 0 CHECK (failed >= 0),
    PRIMARY KEY (hour, owner_type),
    CONSTRAINT embedding_job_tallies_hour CHECK (hour = date_trunc('hour', hour, 'UTC'))
);
