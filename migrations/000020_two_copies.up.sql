-- What used to live in the memory of the one API process.

-- Attempts per window. The key is a keyed hash, so no address or email is here.
CREATE TABLE rate_limits (
    key      bytea PRIMARY KEY,
    count    integer NOT NULL,
    reset_at timestamptz NOT NULL
);

-- How often ARTA tried by itself to write an insight.
CREATE TABLE insight_attempts (
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind         text NOT NULL,
    period_start date NOT NULL,
    attempts     integer NOT NULL,
    PRIMARY KEY (user_id, kind, period_start)
);

-- NULL: it happened, and the admin has not been told yet.
ALTER TABLE alerts ALTER COLUMN sent_at DROP NOT NULL;
