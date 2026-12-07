-- Retention of read notifications (decision 2026-11-02; slice 29, chunk 29.4): the hourly job
-- deletes read notifications created more than 90 days ago, oldest first, a batch at a time.
-- The existing indexes start from the user; this one lets the job find old read rows without
-- reading the whole table.
CREATE INDEX notifications_read_created_idx ON notifications (created_at) WHERE read_at IS NOT NULL;
