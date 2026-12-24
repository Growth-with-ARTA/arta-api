-- What the language model wrote about a period that ended. The figures it got
-- are kept in data: when the records say something else now, it is outdated.
CREATE TABLE insights (
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    id           uuid NOT NULL DEFAULT gen_random_uuid(),
    period_start date NOT NULL,
    period_end   date NOT NULL,
    data         jsonb NOT NULL,
    content      jsonb NOT NULL,
    model        text NOT NULL,
    provider     text NOT NULL,
    tokens_in    bigint NOT NULL,
    tokens_out   bigint NOT NULL,
    cost_usd     numeric(14, 9) NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, id),
    UNIQUE (user_id, period_start, period_end)
);

-- The insights that a user asked for on a day, next to their questions.
ALTER TABLE ai_usage ADD COLUMN insights integer NOT NULL DEFAULT 0;
