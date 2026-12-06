-- 000015 trimmed E' \t\n\r\f\v', but PostgreSQL has no \v escape and reads it as the letter
-- v, so a message starting or ending with "v" ("v2 is ready", "see you in Nov") was refused.
-- \x0B is the real vertical tab. A deleted message's NULL body still passes.
ALTER TABLE messages
    DROP CONSTRAINT messages_body_trimmed,
    ADD CONSTRAINT messages_body_trimmed CHECK (body = btrim(body, E' \t\n\r\f\x0B'));
