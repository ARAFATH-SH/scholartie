-- Puts back the definition of 000015. NOT VALID, because messages that start or end with "v"
-- may exist by now and must not stop the rollback; new rows are checked as before.
ALTER TABLE messages
    DROP CONSTRAINT messages_body_trimmed,
    ADD CONSTRAINT messages_body_trimmed CHECK (body = btrim(body, E' \t\n\r\f\v')) NOT VALID;
