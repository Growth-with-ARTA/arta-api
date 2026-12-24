-- What Tanya ARTA can search: the material that ships with ARTA (no owner), and
-- the notes and period summaries of users who agreed to AI. Rows of a user are
-- made again from their records and go when consent is withdrawn.
-- Finds names in spite of a typing error.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE rag_chunks (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id         uuid REFERENCES users (id) ON DELETE CASCADE,
    source_type     text NOT NULL CHECK (source_type IN ('knowledge', 'note', 'period_summary')),
    -- A transaction, the first day of a period, or a heading of the material.
    source_id       text NOT NULL,
    title           text NOT NULL,
    content         text NOT NULL,
    content_hash    text NOT NULL,
    -- What the vector was made from. A habit is the same text every time, so its
    -- records share one vector and show up in a search as one.
    meaning_hash    text NOT NULL,
    -- The days it is about; null for the material.
    first_day       date,
    last_day        date,
    embedding_model text NOT NULL,
    embedding       vector(1024) NOT NULL,
    tsv             tsvector GENERATED ALWAYS AS (to_tsvector('simple', title || ' ' || content)) STORED,
    CHECK ((source_type = 'knowledge') = (user_id IS NULL)),
    -- The client chooses transaction ids, so two users can have the same one.
    UNIQUE NULLS NOT DISTINCT (user_id, source_type, source_id, embedding_model)
);
CREATE INDEX rag_chunks_owner_idx ON rag_chunks (user_id, embedding_model);
CREATE INDEX rag_chunks_tsv_idx ON rag_chunks USING gin (tsv);

-- One row per user: what their rows in rag_chunks were last made from, and
-- when to try again after a failure.
CREATE TABLE embedding_jobs (
    user_id    uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    seen       text NOT NULL DEFAULT '',
    attempts   integer NOT NULL DEFAULT 0,
    run_after  timestamptz NOT NULL DEFAULT now(),
    last_error text NOT NULL DEFAULT ''
);

-- The sources that an answer cites, as they were then.
ALTER TABLE messages ADD COLUMN citations jsonb NOT NULL DEFAULT '[]';
